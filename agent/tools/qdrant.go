package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
)

// kbSearchToolName 知识库检索工具名
const kbSearchToolName = "kb_search"

// kbSearchInput kb_search 工具入参（由模型生成的 JSON 反序列化而来）
type kbSearchInput struct {
	Question string `json:"question" jsonschema:"description=The question or keywords to search in the knowledge base. A complete natural-language question works best."`
	TopK     int    `json:"top_k,omitempty" jsonschema:"description=Optional number of chunks to return. Omit to use the configured default."`
	DocType  string `json:"doc_type,omitempty" jsonschema:"description=Optional document type filter, e.g. law, book, plain. Omit to search all types."`
	Source   string `json:"source,omitempty" jsonschema:"description=Optional exact source path filter (the document directory path relative to the index root). Omit to search all sources."`
}

// kbSearchOutput kb_search 工具出参：整理后的检索结果文本
type kbSearchOutput struct {
	Result string `json:"result"`
}

// KBHit 单条知识库命中（KBSearch 的输出，工具层与 CLI 共用）
type KBHit struct {
	ID        string
	Score     float64
	Text      string
	Source    string
	DocType   string
	Title     string
	Section   string
	ArticleNo string
	IsTable   bool

	// 以下为定位字段：书目类文档（doc_type=book，由 kb-update 写入 payload）带章节与
	// 段落锚点，业务侧可据此把回答引用回链到原文位置；其他类型文档为零值。
	BookID       int64
	BookName     string
	Author       string
	Chapter      int
	ChapterTitle string
	ChapterFile  string
	ChapterURL   string
	BookURL      string
	BlockStart   int
	BlockEnd     int
	ChunkIndex   int
}

// KBSearchRequest 知识库检索请求
type KBSearchRequest struct {
	// Question 检索问题或关键词
	Question string
	// TopK 返回条数，<=0 时取配置 qdrant.topK
	TopK int
	// DocType 限定文档类型（如 law/book/plain），空=不限
	DocType string
	// Source 限定来源路径（精确匹配 payload.source），空=不限
	Source string
	// Collection 指定集合名，空=用配置 qdrant.collection
	Collection string
}

// qdrantQueryResp Qdrant POST /collections/{name}/points/query 响应（只解析用到的字段）
type qdrantQueryResp struct {
	Status string `json:"status"`
	Result struct {
		Points []struct {
			ID      any            `json:"id"`
			Score   float64        `json:"score"`
			Payload map[string]any `json:"payload"`
		} `json:"points"`
	} `json:"result"`
}

// NewKBSearchTool 创建知识库检索工具（Qdrant 后端）。
// qdrant.baseUrl / qdrant.collection / embedding.baseUrl / embedding.model
// 任一未配置时返回 (nil, nil)，表示不启用该工具。
func NewKBSearchTool() (tool.InvokableTool, error) {
	if configkit.GetString(QdrantBaseUrl) == "" ||
		configkit.GetString(QdrantCollection, "kb") == "" ||
		configkit.GetString(EmbeddingBaseUrl) == "" ||
		configkit.GetString(EmbeddingModel) == "" {
		return nil, nil
	}
	t, err := toolutils.InferTool(kbSearchToolName,
		"Search the knowledge base (books, regulations, forms/tables, internal docs) "+
			"indexed in Qdrant. Use it when the user's question likely needs knowledge-base "+
			"content that neither your own knowledge nor the local workspace files can answer. "+
			"Returns the most relevant chunks with source, document type, section/article and score.",
		kbSearch)
	if err != nil {
		return nil, exception.New("创建 kb_search 工具失败: " + err.Error())
	}
	return t, nil
}

// kbSearch 执行检索并整理为模型可读文本
func kbSearch(ctx context.Context, in kbSearchInput) (kbSearchOutput, error) {
	hits, err := KBSearch(ctx, KBSearchRequest{
		Question: in.Question,
		TopK:     in.TopK,
		DocType:  strings.TrimSpace(in.DocType),
		Source:   strings.TrimSpace(in.Source),
	})
	if err != nil {
		return kbSearchOutput{}, err
	}
	logkit.Info("[kb_search]", "question", in.Question, "hits", len(hits))
	return kbSearchOutput{Result: FormatKBHits(hits)}, nil
}

// KBSearch 对知识库执行检索：先调 embedding 服务把问题向量化，再查 Qdrant。
// 默认混合检索（稠密向量 + 全文 BM25，两路预取后 RRF 融合）；混合检索失败
// （如集合未建 BM25 全文索引）时自动降级为纯向量检索。
func KBSearch(ctx context.Context, req KBSearchRequest) ([]KBHit, error) {
	question := strings.TrimSpace(req.Question)
	if question == "" {
		return nil, exception.New("question 不能为空")
	}
	vec, err := EmbedText(ctx, question)
	if err != nil {
		return nil, err
	}
	topK := req.TopK
	if topK <= 0 {
		topK = configkit.GetInt(QdrantTopK, 5)
	}
	if topK <= 0 {
		topK = 5
	}
	candidates := configkit.GetInt(QdrantCandidates, 20)
	if candidates < topK {
		candidates = topK
	}
	filter := buildKBFilter(req.DocType, req.Source)
	collection := strings.TrimSpace(req.Collection)
	if collection == "" {
		collection = configkit.GetString(QdrantCollection, "kb")
	}
	if configkit.GetBool(QdrantHybrid, true) {
		hits, err := queryQdrant(ctx, collection, vec, question, topK, candidates, filter, true)
		if err == nil {
			return hits, nil
		}
		logkit.Info("[kb_search] 混合检索失败，降级为纯向量检索", "error", err.Error())
	}
	return queryQdrant(ctx, collection, vec, question, topK, candidates, filter, false)
}

// EmbedText 调 OpenAI 兼容 embedding 接口把单条文本向量化（点查与 kb index 入库共用）
func EmbedText(ctx context.Context, text string) ([]float32, error) {
	vecs, err := EmbedTexts(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 {
		return nil, exception.New("Embedding 服务返回空结果")
	}
	return vecs[0], nil
}

// EmbedTexts 批量向量化：POST <embedding.baseUrl>/embeddings，按 data[].index 还原顺序返回
func EmbedTexts(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	base := strings.TrimSuffix(configkit.GetString(EmbeddingBaseUrl), "/")
	model := configkit.GetString(EmbeddingModel)
	if base == "" || model == "" {
		return nil, exception.New("embedding.baseUrl 或 embedding.model 未配置")
	}
	body, err := json.Marshal(map[string]any{"model": model, "input": texts})
	if err != nil {
		return nil, exception.New("构造 embedding 请求失败: " + err.Error())
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, exception.New("构造 embedding 请求失败: " + err.Error())
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if key := configkit.GetString(EmbeddingApiKey); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}
	timeout := time.Duration(configkit.GetInt(EmbeddingTimeoutSeconds, 30)) * time.Second
	httpResp, err := (&http.Client{Timeout: timeout}).Do(httpReq)
	if err != nil {
		return nil, exception.New("请求 Embedding 服务失败: " + err.Error())
	}
	defer httpResp.Body.Close()
	if httpResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(httpResp.Body, 4096))
		return nil, exception.New(fmt.Sprintf("Embedding 服务返回状态 %d: %s", httpResp.StatusCode, string(raw)))
	}
	var resp struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, exception.New("解析 embedding 响应失败: " + err.Error())
	}
	if len(resp.Data) != len(texts) {
		return nil, exception.New(fmt.Sprintf("Embedding 服务返回条数不符: 期望 %d 实际 %d", len(texts), len(resp.Data)))
	}
	vecs := make([][]float32, len(texts))
	for i, d := range resp.Data {
		idx := d.Index
		if idx < 0 || idx >= len(texts) {
			idx = i
		}
		vecs[idx] = d.Embedding
	}
	for i, v := range vecs {
		if len(v) == 0 {
			return nil, exception.New(fmt.Sprintf("Embedding 服务第 %d 条返回空向量", i))
		}
	}
	return vecs, nil
}

// buildKBFilter 由 doc_type / source 构造 Qdrant 过滤条件；都不限时返回 nil
func buildKBFilter(docType, source string) map[string]any {
	must := make([]any, 0, 2)
	if docType != "" {
		must = append(must, map[string]any{"key": "doc_type", "match": map[string]any{"value": docType}})
	}
	if source != "" {
		must = append(must, map[string]any{"key": "source", "match": map[string]any{"value": source}})
	}
	if len(must) == 0 {
		return nil
	}
	return map[string]any{"must": must}
}

// queryQdrant 向 Qdrant Query API 发一次检索；hybrid=true 时走 dense+BM25 两路预取 + RRF 融合
func queryQdrant(ctx context.Context, collection string, vec []float32, question string, topK, candidates int, filter map[string]any, hybrid bool) ([]KBHit, error) {
	vectorName := configkit.GetString(QdrantVectorName, "dense")
	if vectorName == "" {
		vectorName = "dense"
	}
	textField := configkit.GetString(QdrantTextField, "text")
	if textField == "" {
		textField = "text"
	}
	body := map[string]any{
		"limit":        topK,
		"with_payload": true,
	}
	if hybrid {
		denseLeg := map[string]any{"query": vec, "using": vectorName, "limit": candidates}
		textLeg := map[string]any{"query": map[string]any{"text": question}, "using": textField, "limit": candidates}
		if filter != nil {
			denseLeg["filter"] = filter
			textLeg["filter"] = filter
		}
		// 融合查询的过滤条件必须下推到各 prefetch 子查询；顶层 filter 只对单查询生效
		body["prefetch"] = []any{denseLeg, textLeg}
		body["query"] = map[string]any{"fusion": "rrf"}
	} else {
		body["query"] = vec
		body["using"] = vectorName
		if th := configFloat(QdrantScoreThreshold, 0); th > 0 {
			body["score_threshold"] = th
		}
		if filter != nil {
			body["filter"] = filter
		}
	}
	raw, err := doQdrant(ctx, http.MethodPost, "/collections/"+url.PathEscape(collection)+"/points/query", body)
	if err != nil {
		return nil, err
	}
	var resp qdrantQueryResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, exception.New("解析 Qdrant 响应失败: " + err.Error())
	}
	hits := make([]KBHit, 0, len(resp.Result.Points))
	for _, p := range resp.Result.Points {
		hits = append(hits, KBHit{
			ID:           fmt.Sprint(p.ID),
			Score:        p.Score,
			Text:         payloadString(p.Payload, "text"),
			Source:       payloadString(p.Payload, "source"),
			DocType:      payloadString(p.Payload, "doc_type"),
			Title:        payloadString(p.Payload, "title"),
			Section:      payloadString(p.Payload, "section"),
			ArticleNo:    payloadString(p.Payload, "article_no"),
			IsTable:      payloadBool(p.Payload, "is_table"),
			BookID:       payloadInt64(p.Payload, "book_id"),
			BookName:     payloadString(p.Payload, "book_name"),
			Author:       payloadString(p.Payload, "author"),
			Chapter:      payloadInt(p.Payload, "chapter"),
			ChapterTitle: payloadString(p.Payload, "chapter_title"),
			ChapterFile:  payloadString(p.Payload, "chapter_file"),
			ChapterURL:   payloadString(p.Payload, "chapter_url"),
			BookURL:      payloadString(p.Payload, "book_url"),
			BlockStart:   payloadInt(p.Payload, "block_start"),
			BlockEnd:     payloadInt(p.Payload, "block_end"),
			ChunkIndex:   payloadInt(p.Payload, "chunk_index"),
		})
	}
	return hits, nil
}

// DoQdrant 对 Qdrant 发一次 HTTP 请求并返回响应体（供 kb 索引命令复用）。
// path 形如 /collections/{name}/points；body 为 nil 表示无请求体。
func DoQdrant(ctx context.Context, method, path string, body any) ([]byte, error) {
	return doQdrant(ctx, method, path, body)
}

func doQdrant(ctx context.Context, method, path string, body any) ([]byte, error) {
	base := strings.TrimSuffix(configkit.GetString(QdrantBaseUrl), "/")
	if base == "" {
		return nil, exception.New("qdrant.baseUrl 未配置")
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, exception.New("构造 Qdrant 请求失败: " + err.Error())
		}
		reader = bytes.NewReader(b)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return nil, exception.New("构造 Qdrant 请求失败: " + err.Error())
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	if key := configkit.GetString(QdrantApiKey); key != "" {
		httpReq.Header.Set("api-key", key)
	}
	timeout := time.Duration(configkit.GetInt(QdrantTimeoutSeconds, 30)) * time.Second
	httpResp, err := (&http.Client{Timeout: timeout}).Do(httpReq)
	if err != nil {
		return nil, exception.New("请求 Qdrant 失败: " + err.Error())
	}
	defer httpResp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(httpResp.Body, 8<<20))
	if err != nil {
		return nil, exception.New("读取 Qdrant 响应失败: " + err.Error())
	}
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		msg := string(raw)
		if len(msg) > 512 {
			msg = msg[:512]
		}
		return nil, exception.New(fmt.Sprintf("Qdrant 返回状态 %d: %s", httpResp.StatusCode, msg))
	}
	return raw, nil
}

// FormatKBHits 把命中列表整理成模型可读的文本
func FormatKBHits(hits []KBHit) string {
	if len(hits) == 0 {
		return "知识库中未检索到相关内容。"
	}
	var sb strings.Builder
	for i, h := range hits {
		name := h.Source
		if name == "" {
			name = h.Title
		}
		if name == "" {
			name = "未知来源"
		}
		parts := []string{"来源: " + name}
		if h.DocType != "" {
			parts = append(parts, "类型: "+h.DocType)
		}
		if h.Section != "" && h.Section != h.Title {
			parts = append(parts, "章节: "+h.Section)
		}
		if h.ArticleNo != "" {
			parts = append(parts, "条: "+h.ArticleNo)
		}
		if h.IsTable {
			parts = append(parts, "表格")
		}
		fmt.Fprintf(&sb, "[%d] %s | 分数: %.3f\n%s\n\n", i+1, strings.Join(parts, " | "), h.Score, strings.TrimSpace(h.Text))
	}
	return sb.String()
}

// payloadString 读取 payload 中的字符串字段
func payloadString(p map[string]any, key string) string {
	if v, ok := p[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// payloadBool 读取 payload 中的布尔字段
func payloadBool(p map[string]any, key string) bool {
	if v, ok := p[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// payloadInt 读取 payload 中的整数字段（JSON 反序列化后数字为 float64）
func payloadInt(p map[string]any, key string) int {
	return int(payloadInt64(p, key))
}

// payloadInt64 读取 payload 中的 int64 字段（兼容 float64/json.Number/字符串数字）
func payloadInt64(p map[string]any, key string) int64 {
	v, ok := p[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	case string:
		i, _ := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i
	}
	return 0
}

// configFloat 读取浮点配置（configkit 无 GetFloat，按字符串读出后解析）
func configFloat(key string, def float64) float64 {
	if s := strings.TrimSpace(configkit.GetString(key)); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v
		}
	}
	return def
}
