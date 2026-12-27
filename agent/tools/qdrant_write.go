package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
)

// 本文件是知识库「索引写入侧」通用工具集（与 qdrant.go 的检索侧 KBSearch/EmbedTexts 配对）：
// 集合创建与 payload 索引补齐、批量 upsert（含失败重试）、embedding 退避重试、按过滤条件计数/删除、
// 滚动遍历、批量改写 payload。业务侧只需准备切片文本与 payload 结构。

// QdrantIndexSpec 集合结构规格
type QdrantIndexSpec struct {
	// Collection 集合名（必填）
	Collection string
	// VectorName 稠密向量名（空则取 qdrant.vectorName / dense）
	VectorName string
	// TextField 全文检索所在的 payload 字段名（空则取 qdrant.textField / text）
	TextField string
	// Dim 向量维度（必填，须与 embedding 模型输出一致）
	Dim int
	// IntegerFields 需建 integer 索引（lookup + range）的 payload 字段
	IntegerFields []string
	// KeywordFields 需建 keyword 索引的 payload 字段
	KeywordFields []string
}

type qdrantCollectionInfo struct {
	Result struct {
		PointsCount int `json:"points_count"`
		Config      struct {
			Params struct {
				Vectors json.RawMessage `json:"vectors"`
			} `json:"params"`
		} `json:"config"`
		PayloadSchema map[string]json.RawMessage `json:"payload_schema"`
	} `json:"result"`
}

// EnsureQdrantCollection 确保集合存在且向量维度一致，并补齐 payload 索引：
//   - TextField 建 multilingual 分词 + BM25 scoring 的全文索引（缺 bm25 scoring 的旧索引会删除重建）；
//   - IntegerFields 建 integer（lookup+range）索引；KeywordFields 建 keyword 索引。
func EnsureQdrantCollection(ctx context.Context, spec QdrantIndexSpec) error {
	collection := strings.TrimSpace(spec.Collection)
	if collection == "" {
		return exception.New("collection 不能为空")
	}
	if spec.Dim <= 0 {
		return exception.New("向量维度 dim 必须大于 0")
	}
	vectorName := strings.TrimSpace(spec.VectorName)
	if vectorName == "" {
		vectorName = configStringOr(QdrantVectorName, "dense")
	}
	textField := strings.TrimSpace(spec.TextField)
	if textField == "" {
		textField = configStringOr(QdrantTextField, "text")
	}
	info, exists, err := getQdrantCollectionInfo(ctx, collection)
	if err != nil {
		return err
	}
	if exists {
		size, err := info.vectorDim(vectorName)
		if err != nil {
			return fmt.Errorf("集合 %s 已存在但向量配置不匹配: %w", collection, err)
		}
		if size != spec.Dim {
			return fmt.Errorf("集合 %s 的向量维度为 %d，与 embedding 维度 %d 不一致（请更换集合名或清空旧集合）", collection, size, spec.Dim)
		}
		return ensureQdrantIndexes(ctx, collection, textField, spec, info.Result.PayloadSchema)
	}
	body := map[string]any{
		"vectors": map[string]any{
			vectorName: map[string]any{"size": spec.Dim, "distance": "Cosine"},
		},
	}
	if _, err := DoQdrant(ctx, http.MethodPut, "/collections/"+url.PathEscape(collection), body); err != nil {
		return fmt.Errorf("创建集合 %s 失败: %w", collection, err)
	}
	info, _, err = getQdrantCollectionInfo(ctx, collection)
	if err != nil {
		return err
	}
	var schema map[string]json.RawMessage
	if info != nil {
		schema = info.Result.PayloadSchema
	}
	return ensureQdrantIndexes(ctx, collection, textField, spec, schema)
}

func configStringOr(key, def string) string {
	if v := strings.TrimSpace(configkit.GetString(key)); v != "" {
		return v
	}
	return def
}

// getQdrantCollectionInfo 取集合信息；集合不存在返回 (nil,false,nil)
func getQdrantCollectionInfo(ctx context.Context, collection string) (*qdrantCollectionInfo, bool, error) {
	raw, err := DoQdrant(ctx, http.MethodGet, "/collections/"+url.PathEscape(collection), nil)
	if err != nil {
		if strings.Contains(err.Error(), "状态 404") {
			return nil, false, nil
		}
		return nil, false, err
	}
	var info qdrantCollectionInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, false, fmt.Errorf("解析 Qdrant 集合信息失败: %w", err)
	}
	return &info, true, nil
}

// vectorDim 从集合 config.params.vectors 取命名向量维度（兼容单向量 unnamed 配置）
func (ci *qdrantCollectionInfo) vectorDim(vectorName string) (int, error) {
	raw := ci.Result.Config.Params.Vectors
	if len(raw) == 0 {
		return 0, fmt.Errorf("集合未返回 vectors 配置")
	}
	var named map[string]struct {
		Size int `json:"size"`
	}
	if err := json.Unmarshal(raw, &named); err == nil {
		if v, ok := named[vectorName]; ok {
			return v.Size, nil
		}
	}
	var single struct {
		Size int `json:"size"`
	}
	if err := json.Unmarshal(raw, &single); err == nil && single.Size > 0 {
		return single.Size, nil
	}
	return 0, fmt.Errorf("集合中不存在向量 %q", vectorName)
}

func ensureQdrantIndexes(ctx context.Context, collection, textField string, spec QdrantIndexSpec, schema map[string]json.RawMessage) error {
	type indexDef struct {
		field  string
		schema map[string]any
	}
	defs := []indexDef{{
		field: textField,
		schema: map[string]any{
			"type":          "text",
			"tokenizer":     "multilingual",
			"lowercase":     true,
			"min_token_len": 1,
			"max_token_len": 64,
			// scoring.type=bm25 是 Qdrant 1.20+ 用 text 查询打分（混合检索关键词路）的前提
			"scoring": map[string]any{"type": "bm25"},
		},
	}}
	for _, f := range spec.IntegerFields {
		if f = strings.TrimSpace(f); f != "" {
			defs = append(defs, indexDef{field: f, schema: map[string]any{"type": "integer", "lookup": true, "range": true}})
		}
	}
	for _, f := range spec.KeywordFields {
		if f = strings.TrimSpace(f); f != "" {
			defs = append(defs, indexDef{field: f, schema: map[string]any{"type": "keyword"}})
		}
	}
	for _, d := range defs {
		if schema != nil {
			if raw, ok := schema[d.field]; ok {
				if d.field != textField || rawHasBM25Scoring(raw) {
					continue
				}
				// 旧全文索引未启用 bm25 scoring：删除后重建
				if _, err := DoQdrant(ctx, http.MethodDelete,
					"/collections/"+url.PathEscape(collection)+"/index/"+url.PathEscape(d.field)+"?wait=true", nil); err != nil {
					return fmt.Errorf("删除旧全文索引 %s 失败: %w", d.field, err)
				}
			}
		}
		body := map[string]any{"field_name": d.field, "field_schema": d.schema}
		if _, err := DoQdrant(ctx, http.MethodPut,
			"/collections/"+url.PathEscape(collection)+"/index?wait=true", body); err != nil {
			return fmt.Errorf("创建 payload 索引 %s 失败: %w", d.field, err)
		}
	}
	return nil
}

func rawHasBM25Scoring(raw json.RawMessage) bool {
	var info struct {
		Params struct {
			Scoring struct {
				Type string `json:"type"`
			} `json:"scoring"`
		} `json:"params"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return false
	}
	return strings.EqualFold(info.Params.Scoring.Type, "bm25")
}

// QdrantListCollections 获取 Qdrant 版本与集合名列表（连通性自检用）
func QdrantListCollections(ctx context.Context) (version string, names []string, err error) {
	verRaw, err := DoQdrant(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return "", nil, err
	}
	var ver struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(verRaw, &ver)

	raw, err := DoQdrant(ctx, http.MethodGet, "/collections", nil)
	if err != nil {
		return ver.Version, nil, err
	}
	var resp struct {
		Result struct {
			Collections []struct {
				Name string `json:"name"`
			} `json:"collections"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return ver.Version, nil, fmt.Errorf("解析 Qdrant collections 响应失败: %w", err)
	}
	names = make([]string, 0, len(resp.Result.Collections))
	for _, c := range resp.Result.Collections {
		names = append(names, c.Name)
	}
	return ver.Version, names, nil
}

// QdrantCountPoints 统计集合内点数；filter 为空时统计全集合（非精确计数），非空时精确计数。
func QdrantCountPoints(ctx context.Context, collection string, filter map[string]any) (int, error) {
	body := map[string]any{"exact": filter != nil}
	if filter != nil {
		body["filter"] = filter
	}
	raw, err := DoQdrant(ctx, http.MethodPost,
		"/collections/"+url.PathEscape(collection)+"/points/count?consistency=majority", body)
	if err != nil {
		return 0, err
	}
	var resp struct {
		Result struct {
			Count int `json:"count"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return 0, fmt.Errorf("解析 Qdrant count 响应失败: %w", err)
	}
	return resp.Result.Count, nil
}

// QdrantDeletePointsByFilter 按过滤条件删除点（wait=true 同步等待）。
// filter 为空直接报错，防止误删全集合。
func QdrantDeletePointsByFilter(ctx context.Context, collection string, filter map[string]any) error {
	if len(filter) == 0 {
		return exception.New("filter 不能为空（防止误删整个集合）")
	}
	_, err := DoQdrant(ctx, http.MethodPost,
		"/collections/"+url.PathEscape(collection)+"/points/delete?wait=true",
		map[string]any{"filter": filter})
	return err
}

// QdrantUpsertPoints 批量写入切片点（id/vector/payload）；网络抖动/5xx 指数退避重试。
// wait=false 时请求只等 WAL 落盘即返回，不等 segment 建索引（写入吞吐更高，数据异步可见）。
func QdrantUpsertPoints(ctx context.Context, collection string, points []map[string]any, wait bool) error {
	if len(points) == 0 {
		return nil
	}
	path := "/collections/" + url.PathEscape(collection) + "/points?wait=false"
	if wait {
		path = "/collections/" + url.PathEscape(collection) + "/points?wait=true"
	}
	body := map[string]any{"points": points}
	const maxAttempts = 3
	delay := time.Second
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if _, err := DoQdrant(ctx, http.MethodPut, path, body); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if ctx.Err() != nil || attempt == maxAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
	return fmt.Errorf("Qdrant 写入失败（已重试 %d 次）: %w", maxAttempts, lastErr)
}

// QdrantScrollPoints 滚动遍历集合内全部点（不取向量），每批回调 fn(id, payload)。
// withPayload 为空表示不带 payload；limit<=0 默认 500。fn 返回 error 立即终止遍历。
func QdrantScrollPoints(ctx context.Context, collection string, withPayload []string, limit int, fn func(id any, payload map[string]any) error) error {
	if limit <= 0 {
		limit = 500
	}
	var offset any
	for {
		body := map[string]any{
			"limit":        limit,
			"with_payload": withPayload,
			"with_vector":  false,
		}
		if offset != nil {
			body["offset"] = offset
		}
		raw, err := DoQdrant(ctx, http.MethodPost,
			"/collections/"+url.PathEscape(collection)+"/points/scroll", body)
		if err != nil {
			return fmt.Errorf("滚动读取集合 %s 失败: %w", collection, err)
		}
		var resp struct {
			Result struct {
				Points []struct {
					ID      any            `json:"id"`
					Payload map[string]any `json:"payload"`
				} `json:"points"`
				NextPageOffset any `json:"next_page_offset"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return fmt.Errorf("解析 scroll 响应失败: %w", err)
		}
		for _, p := range resp.Result.Points {
			if err := fn(p.ID, p.Payload); err != nil {
				return err
			}
		}
		if resp.Result.NextPageOffset == nil {
			return nil
		}
		offset = resp.Result.NextPageOffset
	}
}

// QdrantSetPayloadGroup 一组写入相同 payload 的点
type QdrantSetPayloadGroup struct {
	Payload map[string]any
	Points  []any
}

// QdrantBatchSetPayload 批量改写 payload（/points/batch 的 set_payload 操作，每批 200 组）。
func QdrantBatchSetPayload(ctx context.Context, collection string, groups []QdrantSetPayloadGroup) error {
	if len(groups) == 0 {
		return nil
	}
	path := "/collections/" + url.PathEscape(collection) + "/points/batch?wait=true"
	for start := 0; start < len(groups); start += 200 {
		end := start + 200
		if end > len(groups) {
			end = len(groups)
		}
		ops := make([]any, 0, end-start)
		for _, g := range groups[start:end] {
			ops = append(ops, map[string]any{"set_payload": map[string]any{
				"payload": g.Payload,
				"points":  g.Points,
			}})
		}
		if _, err := DoQdrant(ctx, http.MethodPost, path, map[string]any{"operations": ops}); err != nil {
			return fmt.Errorf("批量更新 payload 失败（第 %d 组起）: %w", start, err)
		}
	}
	return nil
}

// EmbedTextsWithRetry 批量向量化并按指数退避重试（8 次尝试，1s 起、上限 60s）。
// 429/限流（如 TPM 额度按分钟滚动）至少等 5s 起，足够跨过额度窗口；其他错误 1s 起。
func EmbedTextsWithRetry(ctx context.Context, texts []string) ([][]float32, error) {
	const maxAttempts = 8
	delay := time.Second
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		vecs, err := EmbedTexts(ctx, texts)
		if err == nil {
			return vecs, nil
		}
		lastErr = err
		if ctx.Err() != nil || attempt == maxAttempts {
			break
		}
		wait := delay
		if isEmbedRateLimitErr(err) && wait < 5*time.Second {
			wait = 5 * time.Second
		}
		logkit.Info("[embed] 第 %d/%d 次失败，稍后重试", "attempt", attempt, "max", maxAttempts, "wait", wait.String(), "err", err.Error())
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		delay *= 2
		if delay > 60*time.Second {
			delay = 60 * time.Second
		}
	}
	return nil, fmt.Errorf("embedding 失败（已重试 %d 次）: %w", maxAttempts, lastErr)
}

func isEmbedRateLimitErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "429") || strings.Contains(strings.ToLower(msg), "rate limit") ||
		strings.Contains(strings.ToLower(msg), "tpm")
}
