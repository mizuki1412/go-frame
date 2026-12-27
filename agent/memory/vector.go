package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/agent/tools"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
	"github.com/spf13/cast"
)

// vectorStore 用户记忆的 Qdrant 读写封装（独立集合，默认 ai_memory）。
// 强制按 namespace + owner_type + owner_id 过滤，避免跨用户/跨应用串数据。
type vectorStore struct {
	collection string
	vectorName string
	dim        int
}

func newVectorStore() *vectorStore {
	return &vectorStore{
		collection: configkit.GetString(ConfigCollection, "ai_memory"),
		vectorName: configkit.GetString(ConfigVectorName, "dense"),
		dim:        configkit.GetInt(ConfigEmbedDim, 1024),
	}
}

// vectorConfigured 是否具备语义召回条件（Qdrant 与 embedding 均已配置）
func vectorConfigured() bool {
	return strings.TrimSpace(configkit.GetString(tools.QdrantBaseUrl)) != "" &&
		strings.TrimSpace(configkit.GetString(tools.EmbeddingBaseUrl)) != "" &&
		strings.TrimSpace(configkit.GetString(tools.EmbeddingModel)) != ""
}

func embedText(ctx context.Context, text string) ([]float32, error) {
	vecs, err := tools.EmbedTexts(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 || len(vecs[0]) == 0 {
		return nil, fmt.Errorf("embedding 返回空向量")
	}
	return vecs[0], nil
}

var (
	vectorEnsureMu sync.Mutex
	vectorEnsured  bool
)

// ensure 确保记忆集合与 payload 索引存在；进程内只成功执行一次
func (v *vectorStore) ensure(ctx context.Context) error {
	vectorEnsureMu.Lock()
	defer vectorEnsureMu.Unlock()
	if vectorEnsured {
		return nil
	}
	path := "/collections/" + url.PathEscape(v.collection)
	raw, err := tools.DoQdrant(ctx, http.MethodGet, path, nil)
	if err != nil {
		if !strings.Contains(err.Error(), " 404") {
			return err
		}
		// 集合不存在：创建（命名向量）
		body := map[string]any{
			"vectors": map[string]any{
				v.vectorName: map[string]any{"size": v.dim, "distance": "Cosine"},
			},
		}
		if _, err := tools.DoQdrant(ctx, http.MethodPut, path, body); err != nil {
			// 并发创建可能撞 409，再查一次确认
			if _, e2 := tools.DoQdrant(ctx, http.MethodGet, path, nil); e2 != nil {
				return err
			}
		}
		// payload 索引（已存在时 Qdrant 幂等或报已存在，忽略错误）
		for _, field := range []string{"namespace", "owner_type", "owner_id", "scene", "scene_id", "scope", "kind"} {
			_, _ = tools.DoQdrant(ctx, http.MethodPut, path+"/index?wait=true", map[string]any{
				"field_name":   field,
				"field_schema": "keyword",
			})
		}
		logkit.Info("ai memory collection created", "collection", v.collection, "dim", v.dim)
	} else {
		_ = checkVectorDim(raw, v.vectorName, v.dim)
	}
	vectorEnsured = true
	return nil
}

func resetVectorEnsure() {
	vectorEnsureMu.Lock()
	vectorEnsured = false
	vectorEnsureMu.Unlock()
}

// checkVectorDim 校验已有集合的向量维度与配置一致（不一致只告警，不阻塞）
func checkVectorDim(raw []byte, vectorName string, dim int) error {
	var resp struct {
		Result struct {
			Config struct {
				Params struct {
					Vectors map[string]any `json:"vectors"`
				} `json:"params"`
			} `json:"config"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil
	}
	vs := resp.Result.Config.Params.Vectors
	if vs == nil {
		return nil
	}
	// 命名向量：vectors.{name}.size；单向量：vectors.size
	if named, ok := vs[vectorName].(map[string]any); ok {
		if size := cast.ToInt(named["size"]); size > 0 && size != dim {
			logkit.Error("ai memory collection dim mismatch", "collection_dim", size, "config_dim", dim)
		}
	} else if size := cast.ToInt(vs["size"]); size > 0 && size != dim {
		logkit.Error("ai memory collection dim mismatch", "collection_dim", size, "config_dim", dim)
	}
	return nil
}

func (v *vectorStore) upsert(ctx context.Context, m *model.AiMemory, vec []float32) error {
	if err := v.ensure(ctx); err != nil {
		return err
	}
	payload := map[string]any{
		"namespace":  m.Namespace.String,
		"owner_type": m.OwnerType.String,
		"owner_id":   m.OwnerId.String,
		"scope":      m.Scope.String,
		"scene":      m.Scene.String,
		"scene_id":   m.SceneId.String,
		"kind":       m.Kind.String,
		"importance": m.Importance.Int32,
		"valid_from": m.ValidFrom.Int64,
		"version":    m.Version.Int32,
		"text":       m.Content.String,
	}
	body := map[string]any{
		"points": []map[string]any{{
			"id":      m.Id,
			"vector":  map[string]any{v.vectorName: vec},
			"payload": payload,
		}},
	}
	_, err := tools.DoQdrant(ctx, http.MethodPut, "/collections/"+url.PathEscape(v.collection)+"/points?wait=true", body)
	return err
}

func (v *vectorStore) delete(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	body := map[string]any{"points": ids}
	_, err := tools.DoQdrant(ctx, http.MethodPost, "/collections/"+url.PathEscape(v.collection)+"/points/delete?wait=true", body)
	return err
}

type vectorHit struct {
	ID    int64
	Score float64
}

// search 在用户记忆集合内检索；filter 强制包含 namespace + owner_type + owner_id
func (v *vectorStore) search(ctx context.Context, sc Scope, vec []float32, limit int) ([]vectorHit, error) {
	if limit <= 0 {
		limit = 12
	}
	filter := map[string]any{
		"must": []any{
			map[string]any{"key": "namespace", "match": map[string]any{"value": sc.Namespace}},
			map[string]any{"key": "owner_type", "match": map[string]any{"value": sc.OwnerType}},
			map[string]any{"key": "owner_id", "match": map[string]any{"value": sc.OwnerID}},
		},
	}
	body := map[string]any{
		"query":        vec,
		"using":        v.vectorName,
		"limit":        limit,
		"with_payload": false,
		"filter":       filter,
	}
	raw, err := tools.DoQdrant(ctx, http.MethodPost, "/collections/"+url.PathEscape(v.collection)+"/points/query", body)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result struct {
			Points []struct {
				ID    any     `json:"id"`
				Score float64 `json:"score"`
			} `json:"points"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("解析 Qdrant 记忆检索结果失败: %w", err)
	}
	out := make([]vectorHit, 0, len(resp.Result.Points))
	for _, pt := range resp.Result.Points {
		id := cast.ToInt64(pt.ID)
		if id <= 0 {
			continue
		}
		out = append(out, vectorHit{ID: id, Score: pt.Score})
	}
	return out, nil
}
