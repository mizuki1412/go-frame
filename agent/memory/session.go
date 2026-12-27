package memory

import (
	"context"
	"strings"

	"github.com/Masterminds/squirrel"
	"github.com/mizuki1412/go-frame/agent/memory/dao/jobdao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/memorydao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/messagedao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/sessiondao"
	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

// History 会话历史（供宿主组装多轮对话）
type History struct {
	Session    *model.ChatSession
	Messages   []*model.ChatMessage
	Summary    string // 更早消息的滚动摘要（仅当有更早消息且摘要非空时有值）
	HasEarlier bool
}

// ResolveSession 解析或创建会话：
//   - explicitID>0：校验归属与场景后复用（已关闭的会话会被重新打开）；不存在/不属于当前归属直接 panic；
//   - explicitID<=0：续接空闲窗口（memory.idleCloseMinutes）内同归属同场景的最近进行中会话，否则新建。
func ResolveSession(ctx context.Context, key SessionKey, explicitID int64) *model.ChatSession {
	k := key.normalize()
	if k.OwnerID == "" || k.Scene == "" {
		panic(exception.New("会话参数错误"))
	}
	dao := sessiondao.New()
	now := nowUnix()
	if explicitID > 0 {
		s := dao.GetByIdCtx(ctx, explicitID)
		if s == nil || s.Status.Int32 == model.SessionStatusDeleted ||
			s.Namespace.String != k.Namespace || s.OwnerType.String != k.OwnerType || s.OwnerId.String != k.OwnerID ||
			s.Scene.String != k.Scene || s.SceneId.String != k.SceneID {
			panic(exception.New("会话不存在"))
		}
		if s.Status.Int32 == model.SessionStatusClosed {
			dao.Update().SetMap(map[string]any{
				"status":     model.SessionStatusActive,
				"updated_at": now,
			}).Where("id=?", s.Id).ExecCtx(ctx)
			s.Status.Set(model.SessionStatusActive)
			s.UpdatedAt.Set(now)
		}
		return s
	}
	p := DefaultPolicy()
	since := now - int64(p.IdleCloseMinutes)*60
	if s := dao.FindReusableCtx(ctx, k.Namespace, k.OwnerType, k.OwnerID, k.Scene, k.SceneID, since); s != nil {
		return s
	}
	return NewSession(ctx, k)
}

// NewSession 显式新建一个会话
func NewSession(ctx context.Context, key SessionKey) *model.ChatSession {
	k := key.normalize()
	if k.OwnerID == "" || k.Scene == "" {
		panic(exception.New("会话参数错误"))
	}
	now := nowUnix()
	s := &model.ChatSession{}
	s.Namespace.Set(k.Namespace)
	s.OwnerType.Set(k.OwnerType)
	s.OwnerId.Set(k.OwnerID)
	s.Scene.Set(k.Scene)
	s.SceneId.Set(k.SceneID)
	s.Title.Set("")
	s.Summary.Set("")
	s.SummaryMsgId.Set(int64(0))
	s.MsgCount.Set(int32(0))
	s.Status.Set(model.SessionStatusActive)
	s.CreatedAt.Set(now)
	s.UpdatedAt.Set(now)
	sessiondao.New().InsertObjCtx(ctx, s)
	return s
}

// LoadHistory 加载会话最近 limit 条完整消息（时间正序）；若存在更早的消息且摘要非空，一并返回摘要。
func LoadHistory(ctx context.Context, session *model.ChatSession, limit int) *History {
	h := &History{Session: session}
	if session == nil {
		return h
	}
	if limit <= 0 {
		limit = 6
	}
	rows := messagedao.New().ListRecentCtx(ctx, session.Id, limit)
	// id 倒序 → 时间正序
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	h.Messages = rows
	if int(session.MsgCount.Int32) > len(rows) {
		h.HasEarlier = true
		if session.Summary.Valid {
			h.Summary = strings.TrimSpace(session.Summary.String)
		}
	}
	return h
}

// ImportHistory 把客户端上传的历史消息导入会话（仅当会话尚无消息时生效）。
// 导入消息 source=2：只作后续上下文，不参与记忆抽取。
func ImportHistory(ctx context.Context, session *model.ChatSession, items []HistoryMessage) int {
	if session == nil || len(items) == 0 || session.MsgCount.Int32 > 0 {
		return 0
	}
	now := nowUnix()
	md := messagedao.New()
	n := 0
	title := ""
	for _, it := range items {
		role := strings.ToLower(strings.TrimSpace(it.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(it.Content)
		if content == "" {
			continue
		}
		if role == "user" && title == "" {
			title = truncateRunes(strings.ReplaceAll(content, "\n", " "), 30)
		}
		rec := &model.ChatMessage{}
		rec.SessionId.Set(session.Id)
		rec.Namespace.Set(session.Namespace.String)
		rec.OwnerType.Set(session.OwnerType.String)
		rec.OwnerId.Set(session.OwnerId.String)
		rec.Scene.Set(session.Scene.String)
		rec.SceneId.Set(session.SceneId.String)
		rec.Role.Set(role)
		rec.Content.Set(truncateRunes(content, 4000))
		rec.ContextJson.Set("")
		rec.RefsJson.Set("")
		rec.Status.Set(model.MessageStatusComplete)
		rec.Source.Set(model.MessageSourceClient)
		rec.CreatedAt.Set(now)
		md.InsertObjCtx(ctx, rec)
		n++
	}
	if n == 0 {
		return 0
	}
	sets := map[string]any{
		"msg_count":  squirrel.Expr("msg_count + ?", n),
		"updated_at": now,
	}
	if strings.TrimSpace(session.Title.String) == "" && title != "" {
		sets["title"] = title
		session.Title.Set(title)
	}
	sessiondao.New().Update().SetMap(sets).Where("id=?", session.Id).ExecCtx(ctx)
	session.MsgCount.Set(session.MsgCount.Int32 + int32(n))
	session.UpdatedAt.Set(now)
	return n
}

// AppendMessage 追加一条消息并更新会话计数/时间/标题；完整消息（status=1）才计入 msg_count。
func AppendMessage(ctx context.Context, session *model.ChatSession, in MessageInput) *model.ChatMessage {
	if session == nil {
		panic(exception.New("会话不存在"))
	}
	role := strings.ToLower(strings.TrimSpace(in.Role))
	if role != "user" && role != "assistant" {
		panic(exception.New("消息角色错误"))
	}
	status := model.MessageStatusComplete
	if in.Interrupted {
		status = model.MessageStatusInterrupted
	}
	source := in.Source
	if source != model.MessageSourceClient {
		source = model.MessageSourceServer
	}
	now := nowUnix()
	rec := &model.ChatMessage{}
	rec.SessionId.Set(session.Id)
	rec.Namespace.Set(session.Namespace.String)
	rec.OwnerType.Set(session.OwnerType.String)
	rec.OwnerId.Set(session.OwnerId.String)
	rec.Scene.Set(session.Scene.String)
	rec.SceneId.Set(session.SceneId.String)
	rec.Role.Set(role)
	rec.Content.Set(in.Content)
	rec.ContextJson.Set(toJSONString(in.Context))
	rec.RefsJson.Set(toJSONString(in.Refs))
	rec.PromptTokens.Set(int32(in.PromptTokens))
	rec.CompletionTokens.Set(int32(in.CompletionTokens))
	rec.Model.Set(in.Model)
	rec.LatencyMs.Set(int32(in.LatencyMs))
	rec.Status.Set(int32(status))
	rec.Source.Set(int32(source))
	rec.CreatedAt.Set(now)
	messagedao.New().InsertObjCtx(ctx, rec)

	sets := map[string]any{"updated_at": now}
	if status == model.MessageStatusComplete {
		sets["msg_count"] = squirrel.Expr("msg_count + 1")
		session.MsgCount.Set(session.MsgCount.Int32 + 1)
	}
	if role == "user" && strings.TrimSpace(session.Title.String) == "" {
		title := truncateRunes(strings.ReplaceAll(strings.TrimSpace(in.Content), "\n", " "), 30)
		if title != "" {
			sets["title"] = title
			session.Title.Set(title)
		}
	}
	sessiondao.New().Update().SetMap(sets).Where("id=?", session.Id).ExecCtx(ctx)
	session.UpdatedAt.Set(now)
	return rec
}

// AfterTurn 一轮完整回答落库后调用：待抽取消息达到阈值则投递抽取任务（失败只记日志，不影响聊天）。
func AfterTurn(ctx context.Context, sessionID int64) {
	safeRun("after_turn", func() {
		session := sessiondao.New().GetByIdCtx(ctx, sessionID)
		if session == nil || session.Status.Int32 != model.SessionStatusActive {
			return
		}
		ensureExtractJob(ctx, session, DefaultPolicy())
	})
}

// MarkInterrupted 把一条已落库的消息标记为中断（不参与历史与记忆抽取），并回退会话完整消息计数。
func MarkInterrupted(ctx context.Context, messageID int64) {
	if messageID <= 0 {
		return
	}
	msg := messagedao.New().SelectOneByIdCtx(ctx, messageID)
	if msg == nil || msg.Status.Int32 != model.MessageStatusComplete {
		return
	}
	messagedao.New().Update().
		SetMap(map[string]any{"status": model.MessageStatusInterrupted}).
		Where("id=?", messageID).
		ExecCtx(ctx)
	sessiondao.New().Update().
		SetMap(map[string]any{
			"msg_count":  squirrel.Expr("CASE WHEN msg_count > 0 THEN msg_count - 1 ELSE 0 END"),
			"updated_at": nowUnix(),
		}).
		Where("id=?", msg.SessionId.Int64).
		ExecCtx(ctx)
}

// ensureExtractJob 若 summary_msg_id 之后的服务端完整消息数达到阈值，则投递一次抽取任务
func ensureExtractJob(ctx context.Context, session *model.ChatSession, p Policy) {
	md := messagedao.New()
	after := session.SummaryMsgId.Int64
	if md.CountExtractableSinceCtx(ctx, session.Id, after) < int64(p.ExtractEveryMsgs) {
		return
	}
	to := md.MaxExtractableIdCtx(ctx, session.Id, after)
	if to <= after {
		return
	}
	enqueueExtract(ctx, session, after, to)
}

func enqueueExtract(ctx context.Context, session *model.ChatSession, fromMsgID, toMsgID int64) {
	now := nowUnix()
	job := &model.AiMemoryJob{}
	job.Type.Set(model.JobTypeExtract)
	job.Namespace.Set(session.Namespace.String)
	job.OwnerType.Set(session.OwnerType.String)
	job.OwnerId.Set(session.OwnerId.String)
	job.SessionId.Set(session.Id)
	job.FromMessageId.Set(fromMsgID)
	job.ToMessageId.Set(toMsgID)
	job.Status.Set(model.JobStatusPending)
	job.RetryCount.Set(int32(0))
	job.Error.Set("")
	job.CreatedAt.Set(now)
	job.StartedAt.Set(int64(0))
	job.FinishedAt.Set(int64(0))
	jobdao.New().InsertIgnoreCtx(ctx, job)
}

// ListSessions 某归属（可按场景对象过滤）的会话分页列表
func ListSessions(ctx context.Context, sc Scope, scene, sceneID string, page, size int) ([]*model.ChatSession, uint64) {
	sc = sc.Normalize()
	if sc.OwnerID == "" {
		return nil, 0
	}
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 50 {
		size = 50
	}
	return sessiondao.New().ListByOwnerCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID,
		strings.TrimSpace(scene), strings.TrimSpace(sceneID), sqlkitPage(page, size))
}

// SessionMessages 取会话消息（时间正序返回）；校验会话归属
func SessionMessages(ctx context.Context, sc Scope, sessionID, beforeID int64, limit int) []*model.ChatMessage {
	sc = sc.Normalize()
	s := mustOwnSession(ctx, sc, sessionID)
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	rows := messagedao.New().ListBySessionCtx(ctx, s.Id, beforeID, limit)
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows
}

// DeleteSession 删除会话：软删会话本身、物理删消息、失效由其产出的记忆并删除向量
func DeleteSession(ctx context.Context, sc Scope, sessionID int64) {
	sc = sc.Normalize()
	s := sessiondao.New().GetByIdCtx(ctx, sessionID)
	if s == nil || s.Status.Int32 == model.SessionStatusDeleted {
		return
	}
	if s.Namespace.String != sc.Namespace || s.OwnerType.String != sc.OwnerType || s.OwnerId.String != sc.OwnerID {
		panic(exception.New("会话不存在"))
	}
	now := nowUnix()
	sessiondao.New().Update().SetMap(map[string]any{
		"status":     model.SessionStatusDeleted,
		"updated_at": now,
	}).Where("id=?", s.Id).ExecCtx(ctx)
	ids := memorydao.New().SupersedeBySessionCtx(ctx, s.Id, now)
	messagedao.New().DeleteBySessionCtx(ctx, s.Id)
	safeRun("delete_session_vectors", func() { deleteVectors(ctx, ids) })
	safeRun("delete_session_profile", func() { RebuildProfile(ctx, sc) })
}

func mustOwnSession(ctx context.Context, sc Scope, sessionID int64) *model.ChatSession {
	s := sessiondao.New().GetByIdCtx(ctx, sessionID)
	if s == nil || s.Status.Int32 == model.SessionStatusDeleted ||
		s.Namespace.String != sc.Namespace || s.OwnerType.String != sc.OwnerType || s.OwnerId.String != sc.OwnerID {
		panic(exception.New("会话不存在"))
	}
	return s
}
