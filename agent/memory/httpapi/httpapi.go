// Package httpapi 是基于 restkit 的 AI 记忆/会话通用 REST 接口组件：
// 把「用户查看/删除/清空记忆、兴趣画像、会话列表/消息/删除」这些纯转发接口沉淀为
// 可挂载路由，业务侧只传命名空间、场景名与场景对象 id 的字段名（如 book_id）。
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mizuki1412/go-frame/agent/memory"
	memorymodel "github.com/mizuki1412/go-frame/agent/memory/model"
	restctx "github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/middleware"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/openapi"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
)

// Options 通用接口挂载选项
type Options struct {
	// Namespace 记忆命名空间（写入 ai_* 表的 namespace 字段）
	Namespace string
	// Scene 会话/记忆场景类型（如 book）；记忆列表按该场景过滤
	Scene string
	// SceneIDField 场景对象 id 的请求/响应字段名（默认 scene_id；如 book_id）
	SceneIDField string
	// SceneIDAsInt 响应中场景对象 id 按整数输出（默认字符串）
	SceneIDAsInt bool
	// Tag OpenAPI 分组标签（默认按接口类型给通用标签）
	Tag string
	// MessageView 可选：会话消息 DTO 映射（业务侧自定义额外字段如 quote/chapter）；nil 用默认 DTO
	MessageView func(m *memorymodel.ChatMessage) any
}

func (o Options) sceneIDField() string {
	if f := strings.TrimSpace(o.SceneIDField); f != "" {
		return f
	}
	return "scene_id"
}

func (o Options) tag(def string) string {
	if t := strings.TrimSpace(o.Tag); t != "" {
		return t
	}
	return def
}

func (o Options) scopeFor(uid int64) memory.Scope {
	return memory.UserScope(o.Namespace, uid)
}

// InitMemory 在 prefix 下挂载用户侧记忆管理路由（需登录，GetPost）：
//
//	POST {prefix}/list     记忆列表（scope/scene_id/page/page_size）
//	POST {prefix}/delete   删除单条记忆（id）
//	POST {prefix}/clear    清空全部记忆
//	POST {prefix}/profile  兴趣画像（limit）
func InitMemory(r *router.Router, prefix string, opts Options) {
	group := r.Group(prefix, middleware.AuthLogin())
	tag := opts.tag("aiMemory:AI记忆")
	group.GetPost("/list", func(ctx *restctx.Context) { listMemories(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("我的 AI 记忆列表"), openapi.ReqParam(memoryListParam{}))
	group.GetPost("/delete", func(ctx *restctx.Context) { deleteMemory(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("删除单条 AI 记忆"), openapi.ReqParam(memoryDeleteParam{}))
	group.GetPost("/clear", func(ctx *restctx.Context) { clearMemories(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("清空我的全部 AI 记忆"))
	group.GetPost("/profile", func(ctx *restctx.Context) { profile(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("我的兴趣画像（由记忆关键词聚合）"), openapi.ReqParam(profileParam{}))
}

// InitSessions 在 prefix 下挂载用户侧会话路由（需登录，GetPost）：
//
//	POST {prefix}/sessionList      会话列表（scene_id/page/page_size）
//	POST {prefix}/sessionMessages  会话历史消息（session_id/before_id/limit）
//	POST {prefix}/sessionDelete    删除会话（session_id）
func InitSessions(r *router.Router, prefix string, opts Options) {
	group := r.Group(prefix, middleware.AuthLogin())
	tag := opts.tag("aiMemory:AI会话")
	group.GetPost("/sessionList", func(ctx *restctx.Context) { sessionList(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("AI 历史会话列表"), openapi.ReqParam(sessionListParam{}))
	group.GetPost("/sessionMessages", func(ctx *restctx.Context) { sessionMessages(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("AI 会话历史消息"), openapi.ReqParam(sessionMessagesParam{}))
	group.GetPost("/sessionDelete", func(ctx *restctx.Context) { sessionDelete(ctx, opts) }).Api(
		openapi.Tag(tag), openapi.Summary("删除 AI 会话"), openapi.ReqParam(sessionDeleteParam{}))
}

// ---------- 请求参数（动态字段名通过 readParams 读取，以下结构仅用于 OpenAPI 文档） ----------

type memoryListParam struct {
	Scope    string `json:"scope" comment:"作用域筛选：scene / global（空=全部）"`
	SceneId  string `json:"scene_id" comment:"场景对象 id（可选；业务可改名为 book_id 等）"`
	Page     int64  `json:"page" comment:"页码，默认1"`
	PageSize int64  `json:"page_size" comment:"每页数量，默认20，最大50"`
}

type memoryDeleteParam struct {
	Id int64 `json:"id" comment:"记忆id"`
}

type profileParam struct {
	Limit int64 `json:"limit" comment:"返回标签数，默认20，最大50"`
}

type sessionListParam struct {
	SceneId  string `json:"scene_id" comment:"场景对象 id（可选，0=全部；业务可改名为 book_id 等）"`
	Page     int64  `json:"page" comment:"页码，默认1"`
	PageSize int64  `json:"page_size" comment:"每页数量，默认20，最大50"`
}

type sessionMessagesParam struct {
	SessionId int64 `json:"session_id" comment:"会话id"`
	BeforeId  int64 `json:"before_id" comment:"取更早的消息（可选，传当前最早一条消息id）"`
	Limit     int64 `json:"limit" comment:"每页数量，默认20，最大50"`
}

type sessionDeleteParam struct {
	SessionId int64 `json:"session_id" comment:"会话id"`
}

// ---------- 记忆接口 ----------

func listMemories(ctx *restctx.Context, opts Options) {
	p := readParams(ctx)
	page, size := pageParams(p)
	sceneID := strings.TrimSpace(p.str(opts.sceneIDField()))
	if sceneID == "" {
		sceneID = strings.TrimSpace(p.str("scene_id"))
	}
	sceneID = normalizeSceneID(sceneID)
	rows, total := memory.ListMemories(context.Background(), opts.scopeFor(ctx.GetUid()),
		strings.TrimSpace(p.str("scope")), opts.Scene, strings.TrimSpace(sceneID), page, size)
	list := make([]map[string]any, 0, len(rows))
	for _, m := range rows {
		list = append(list, memoryItem(m, opts))
	}
	ctx.JsonSuccessWithPage(list, total)
}

func memoryItem(m *memorymodel.AiMemory, opts Options) map[string]any {
	item := map[string]any{
		"id":                m.Id,
		"scope":             m.Scope.String,
		"scene":             m.Scene.String,
		"scene_id":          m.SceneId.String,
		"kind":              m.Kind.String,
		"content":           m.Content.String,
		"keywords":          parseKeywords(m.KeywordsJson.String),
		"importance":        int(m.Importance.Int32),
		"access_count":      int(m.AccessCount.Int32),
		"valid_from":        m.ValidFrom.Int64,
		"updated_at":        m.UpdatedAt.Int64,
		"source_session_id": m.SourceSessionId.Int64,
	}
	// 业务字段名（如 book_id）与通用 scene_id 并存：保持旧接口契约
	if f := opts.sceneIDField(); f != "scene_id" {
		if opts.SceneIDAsInt {
			id, _ := strconv.ParseInt(strings.TrimSpace(m.SceneId.String), 10, 64)
			item[f] = id
		} else {
			item[f] = m.SceneId.String
		}
	}
	return item
}

func parseKeywords(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func deleteMemory(ctx *restctx.Context, opts Options) {
	p := readParams(ctx)
	deleted := memory.DeleteMemory(context.Background(), opts.scopeFor(ctx.GetUid()), p.int64("id"))
	ctx.JsonSuccess(map[string]any{"deleted": deleted})
}

func clearMemories(ctx *restctx.Context, opts Options) {
	ctx.JsonSuccess(map[string]any{"cleared": memory.ClearMemories(context.Background(), opts.scopeFor(ctx.GetUid()))})
}

func profile(ctx *restctx.Context, opts Options) {
	p := readParams(ctx)
	limit := p.int("limit", 20)
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	rows := memory.GetProfile(context.Background(), opts.scopeFor(ctx.GetUid()), limit)
	list := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		list = append(list, map[string]any{
			"tag":        r.TagValue.String,
			"score":      r.Score.Float64,
			"updated_at": r.UpdatedAt.Int64,
		})
	}
	ctx.JsonSuccess(list)
}

// ---------- 会话接口 ----------

func sessionList(ctx *restctx.Context, opts Options) {
	p := readParams(ctx)
	page, size := pageParams(p)
	sceneID := strings.TrimSpace(p.str(opts.sceneIDField()))
	if sceneID == "" {
		sceneID = strings.TrimSpace(p.str("scene_id"))
	}
	sceneID = normalizeSceneID(sceneID)
	rows, total := memory.ListSessions(context.Background(), opts.scopeFor(ctx.GetUid()),
		opts.Scene, sceneID, page, size)
	list := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		item := map[string]any{
			"id":         s.Id,
			"title":      s.Title.String,
			"msg_count":  int(s.MsgCount.Int32),
			"created_at": s.CreatedAt.Int64,
			"updated_at": s.UpdatedAt.Int64,
		}
		if sum := strings.TrimSpace(s.Summary.String); sum != "" {
			item["summary"] = sum
		}
		if f := opts.sceneIDField(); opts.SceneIDAsInt {
			id, _ := strconv.ParseInt(strings.TrimSpace(s.SceneId.String), 10, 64)
			item[f] = id
		} else {
			item[f] = s.SceneId.String
		}
		list = append(list, item)
	}
	ctx.JsonSuccessWithPage(list, total)
}

func sessionMessages(ctx *restctx.Context, opts Options) {
	p := readParams(ctx)
	sid := p.int64("session_id")
	beforeID := p.int64("before_id")
	limit := p.int("limit", 20)
	rows := memory.SessionMessages(context.Background(), opts.scopeFor(ctx.GetUid()), sid, beforeID, limit)
	list := make([]any, 0, len(rows))
	for _, m := range rows {
		if opts.MessageView != nil {
			list = append(list, opts.MessageView(m))
		} else {
			list = append(list, defaultMessageView(m))
		}
	}
	ctx.JsonSuccess(list)
}

type messageItem struct {
	Id        int64           `json:"id"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Refs      json.RawMessage `json:"refs,omitempty"`
	CreatedAt int64           `json:"created_at"`
}

func defaultMessageView(m *memorymodel.ChatMessage) any {
	item := messageItem{
		Id:        m.Id,
		Role:      m.Role.String,
		Content:   m.Content.String,
		CreatedAt: m.CreatedAt.Int64,
	}
	if raw := rawJSONObject(m.RefsJson.String); raw != nil {
		item.Refs = raw
	}
	return item
}

// rawJSONObject 非空且合法的 JSON 值转为 RawMessage（空/null 返回 nil）
func rawJSONObject(raw string) json.RawMessage {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || !json.Valid([]byte(raw)) {
		return nil
	}
	return json.RawMessage(raw)
}

func sessionDelete(ctx *restctx.Context, opts Options) {
	p := readParams(ctx)
	memory.DeleteSession(context.Background(), opts.scopeFor(ctx.GetUid()), p.int64("session_id"))
	ctx.JsonSuccess()
}

// ---------- 参数读取 ----------

// params 合并 query / form(multipart/urlencoded) / json body 的请求参数（字符串化）。
func readParams(ctx *restctx.Context) params {
	out := params{}
	req := ctx.Request
	ct := strings.ToLower(req.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		if raw, err := io.ReadAll(req.Body); err == nil {
			req.Body = io.NopCloser(bytes.NewReader(raw))
			var m map[string]any
			if json.Unmarshal(raw, &m) == nil {
				for k, v := range m {
					if v != nil {
						out[k] = anyToString(v)
					}
				}
			}
		}
	} else {
		_ = req.ParseMultipartForm(32 << 20)
		for k, vs := range req.Form {
			if len(vs) > 0 {
				out[k] = vs[0]
			}
		}
		for k, vs := range req.PostForm {
			if len(vs) > 0 {
				out[k] = vs[0]
			}
		}
	}
	for k, vs := range req.URL.Query() {
		if _, ok := out[k]; !ok && len(vs) > 0 {
			out[k] = vs[0]
		}
	}
	return out
}

func anyToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

type params map[string]string

func (p params) str(key string) string {
	return strings.TrimSpace(p[key])
}

func (p params) int64(key string) int64 {
	n, _ := strconv.ParseInt(p.str(key), 10, 64)
	return n
}

func (p params) int(key string, def int) int {
	if p.str(key) == "" {
		return def
	}
	n, err := strconv.Atoi(p.str(key))
	if err != nil {
		return def
	}
	return n
}

// normalizeSceneID 场景对象 id 归一：0/负数等同不限（空串），保持旧接口「book_id<=0 查全部」语义。
func normalizeSceneID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n <= 0 {
		return ""
	}
	return s
}

// pageParams 分页参数：page 默认 1（<=0 归 1），size 默认 20、上限 50。
func pageParams(p params) (int, int) {
	page := p.int("page", 1)
	if page <= 0 {
		page = 1
	}
	size := p.int("page_size", 20)
	if size <= 0 {
		size = 20
	}
	if size > 50 {
		size = 50
	}
	return page, size
}
