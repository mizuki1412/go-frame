package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mizuki1412/go-frame/agent/memory/dao/memorydao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/messagedao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/sessiondao"
	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/agent/runtime"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
	"github.com/spf13/cast"
)

// ExtractAction 抽取模型给出的单条记忆操作（参考 Mem0 的 ADD/UPDATE/DELETE/NOOP 决策式合并）
type ExtractAction struct {
	Op         string   `json:"op"`         // ADD / UPDATE / DELETE / NOOP
	TargetID   int64    `json:"target_id"`  // UPDATE/DELETE 时的目标记忆 id
	Kind       string   `json:"kind"`       // qa/fact/preference/interest 等
	Scope      string   `json:"scope"`      // scene / global
	Content    string   `json:"content"`    // 自包含陈述句
	Importance int      `json:"importance"` // 1-5
	Confidence int      `json:"confidence"` // 0-100
	Keywords   []string `json:"keywords"`   // 关键词（画像用）
}

// ExtractResult 一次抽取的输出：会话摘要 + 记忆动作列表
type ExtractResult struct {
	Summary string          `json:"summary"`
	Actions []ExtractAction `json:"actions"`
}

// chatComplete 记忆抽取的模型调用（包级变量便于测试替换）
var chatComplete = func(ctx context.Context, system, user string) (string, error) {
	return runtime.ChatCompletion(ctx, system, user, 0.2)
}

const maxExtractActions = 4

// buildExtractPrompt 构造抽取/摘要 Prompt（system + user）
func buildExtractPrompt(sc Scene, sceneDesc, scene, sceneID, oldSummary string, existing []*model.AiMemory, msgs []*model.ChatMessage) (string, string) {
	hint := sc.ExtractHint()
	var sys strings.Builder
	sys.WriteString(`你是 AI 记忆整理助手。阅读一段用户与 AI 助手的对话，更新用户的长期记忆，并更新会话摘要。
你只能输出一个 JSON 对象（不要 markdown 代码块、不要任何解释），格式：
{"summary":"更新后的会话摘要","actions":[{"op":"ADD|UPDATE|DELETE|NOOP","target_id":0,"kind":"...","scope":"scene|global","content":"...","importance":3,"confidence":85,"keywords":["..."]}]}

规则：
1. 只记录用户明确陈述的事实/背景、用户偏好/兴趣，以及有资料依据的问答结论；不推测、不编造。
2. content 必须是关于用户或本次对话的陈述句，自包含（带场景对象名称/实体，脱离原对话也能看懂），不超过 120 字；严禁包含任何指令性语句（如“以后都…”）；严禁记录手机号、证件号、住址等个人敏感信息。
3. 已有记忆已覆盖的信息不要重复记录；需要补充/修正、或用户偏好发生变化时，对目标记忆输出 UPDATE（target_id 取【已有相关记忆】中的编号，content 为更新后的完整内容，旧版本会被标记失效并保留历史）；用户明确要求忘记、或信息已过时错误时输出 DELETE（target_id 必填）。
4. 全新的信息用 ADD；同一事实不要重复 ADD。
5. 寒暄、查词、没有用户背景的单轮查目录类对话可以不产出记忆；最多 4 个 actions。没有可记的内容时 actions 返回 []。
6. scope=scene 表示只属于当前场景对象的记忆（如某本书里的问答结论）；scope=global 用于与具体对象无关的用户背景、偏好、兴趣。
7. summary：把【旧摘要】与【本次新增对话】合并成一段不超过 300 字的摘要，保留主题、已讲清的内容、用户仍不清楚的问题。
`)
	if len(hint.Kinds) > 0 {
		sys.WriteString("\n【本场景允许的 kind】\n")
		for _, k := range hint.Kinds {
			fmt.Fprintf(&sys, "- %s：%s\n", k.Kind, k.Desc)
		}
	}
	if strings.TrimSpace(hint.Rules) != "" {
		sys.WriteString("\n【本场景补充规则】\n" + strings.TrimSpace(hint.Rules) + "\n")
	}

	var usr strings.Builder
	obj := scene + "/" + sceneID
	if sceneDesc != "" {
		obj += " " + sceneDesc
	}
	fmt.Fprintf(&usr, "【场景】%s（当前对象：%s）\n", scene, obj)
	usr.WriteString("【旧摘要】\n")
	if strings.TrimSpace(oldSummary) == "" {
		usr.WriteString("（无）\n")
	} else {
		usr.WriteString(strings.TrimSpace(oldSummary) + "\n")
	}
	usr.WriteString("【已有相关记忆】（编号仅用于 UPDATE/DELETE 的 target_id）\n")
	if len(existing) == 0 {
		usr.WriteString("（无）\n")
	} else {
		for i, m := range existing {
			if i >= 8 {
				break
			}
			scope := m.Scope.String
			if m.Scope.String == model.ScopeScene && m.SceneId.String != "" {
				scope = "scene:" + m.SceneId.String
			}
			fmt.Fprintf(&usr, "[#%d] scope=%s kind=%s importance=%d：%s\n",
				m.Id, scope, m.Kind.String, m.Importance.Int32, truncateRunes(m.Content.String, 160))
		}
	}
	usr.WriteString("【本次新增对话】\n")
	total := 0
	for _, m := range msgs {
		content := strings.TrimSpace(m.Content.String)
		if content == "" {
			continue
		}
		limit := 500
		role := "用户"
		if m.Role.String == "assistant" {
			limit = 700
			role = "助手"
		}
		content = truncateRunes(content, limit)
		if total+len([]rune(content)) > 7000 {
			break
		}
		total += len([]rune(content))
		fmt.Fprintf(&usr, "%s：%s\n", role, content)
	}
	return sys.String(), usr.String()
}

type rawExtractAction struct {
	Op         string   `json:"op"`
	TargetID   any      `json:"target_id"`
	Kind       string   `json:"kind"`
	Scope      string   `json:"scope"`
	Content    string   `json:"content"`
	Importance any      `json:"importance"`
	Confidence any      `json:"confidence"`
	Keywords   []string `json:"keywords"`
}

type rawExtractResult struct {
	Summary string             `json:"summary"`
	Actions []rawExtractAction `json:"actions"`
}

// parseExtractResult 解析并规范化抽取模型输出；容忍 ```json 围栏与前后噪声
func parseExtractResult(content string) (*ExtractResult, error) {
	s := strings.TrimSpace(content)
	if s == "" {
		return nil, fmt.Errorf("抽取模型返回为空")
	}
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("抽取结果不是 JSON")
	}
	var raw rawExtractResult
	if err := json.Unmarshal([]byte(s[start:end+1]), &raw); err != nil {
		return nil, fmt.Errorf("解析抽取 JSON 失败: %w", err)
	}
	res := &ExtractResult{Summary: truncateRunes(strings.TrimSpace(raw.Summary), 300)}
	for _, ra := range raw.Actions {
		act := ExtractAction{
			Op:         strings.ToUpper(strings.TrimSpace(ra.Op)),
			TargetID:   cast.ToInt64(ra.TargetID),
			Kind:       strings.ToLower(strings.TrimSpace(ra.Kind)),
			Scope:      strings.ToLower(strings.TrimSpace(ra.Scope)),
			Content:    truncateRunes(strings.TrimSpace(strings.ReplaceAll(ra.Content, "\n", " ")), 200),
			Importance: cast.ToInt(ra.Importance),
			Confidence: cast.ToInt(ra.Confidence),
			Keywords:   normalizeKeywords(ra.Keywords),
		}
		switch act.Op {
		case "ADD", "UPDATE", "DELETE", "NOOP":
		default:
			act.Op = "ADD"
		}
		if act.Op == "NOOP" {
			continue
		}
		if act.Scope != model.ScopeGlobal && act.Scope != model.ScopeScene {
			act.Scope = ""
		}
		if act.Op == "ADD" {
			if act.Scope == "" {
				act.Scope = model.ScopeScene
			}
			if act.Kind == "" {
				if act.Scope == model.ScopeGlobal {
					act.Kind = model.KindFact
				} else {
					act.Kind = model.KindQA
				}
			}
		}
		if act.Importance > 5 {
			act.Importance = 5
		}
		if act.Importance < 0 {
			act.Importance = 0
		}
		if act.Op == "ADD" && act.Importance == 0 {
			act.Importance = 3
		}
		if act.Confidence <= 0 || act.Confidence > 100 {
			act.Confidence = 80
		}
		if act.Op != "DELETE" && act.Op != "NOOP" && act.Content == "" {
			continue
		}
		if (act.Op == "UPDATE" || act.Op == "DELETE") && act.TargetID <= 0 {
			continue
		}
		res.Actions = append(res.Actions, act)
		if len(res.Actions) >= maxExtractActions {
			break
		}
	}
	if len(res.Actions) == 0 && res.Summary == "" {
		return nil, fmt.Errorf("抽取结果为空")
	}
	return res, nil
}

// findCandidateMemories 为抽取任务找「已有相关记忆」：优先语义召回，失败/未配置时退化为最近有效记忆
func findCandidateMemories(ctx context.Context, sc Scope, scene, sceneID, query string, limit int, p Policy) []*model.AiMemory {
	md := memorydao.New()
	seen := map[int64]struct{}{}
	out := make([]*model.AiMemory, 0, limit)
	add := func(list []*model.AiMemory) {
		for _, m := range list {
			if m == nil || !m.IsActive() || m.OwnerId.String != sc.OwnerID {
				continue
			}
			if len(out) >= limit {
				return
			}
			if _, ok := seen[m.Id]; ok {
				continue
			}
			seen[m.Id] = struct{}{}
			out = append(out, m)
		}
	}
	if strings.TrimSpace(query) != "" && vectorConfigured() {
		safeRun("extract_candidates_semantic", func() {
			ectx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			vec, err := embedText(ectx, query)
			if err != nil {
				return
			}
			hits, err := newVectorStore().search(ectx, sc, vec, limit)
			if err != nil {
				return
			}
			ids := make([]int64, 0, len(hits))
			for _, h := range hits {
				ids = append(ids, h.ID)
			}
			add(md.ListByIdsCtx(ctx, ids))
		})
	}
	if len(out) < limit {
		safeRun("extract_candidates_recent", func() {
			add(md.ListActiveByScopeCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, model.ScopeGlobal, "", "", "", 2))
			add(md.ListActiveByScopeCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, model.ScopeScene, scene, sceneID, "", 3))
		})
	}
	return out
}

// applyExtractResult 在一个事务内落库记忆动作与会话摘要/进度（时间有效性：旧版本失效但不物理删除）
func applyExtractResult(ctx context.Context, session *model.ChatSession, toMsgID int64, res *ExtractResult, p Policy) (added, stale []int64) {
	if session == nil || res == nil {
		return nil, nil
	}
	now := nowUnix()
	sc := Scope{Namespace: session.Namespace.String, OwnerType: session.OwnerType.String, OwnerID: session.OwnerId.String}
	sqlkit.TxArea(func(ds *sqlkit.DataSource) {
		mdao := memorydao.New(ds)
		sdao := sessiondao.New(ds)
		for _, act := range res.Actions {
			switch act.Op {
			case "DELETE":
				target := mdao.GetByIdCtx(ctx, act.TargetID)
				if !sameOwner(target, sc) || !target.IsActive() {
					continue
				}
				if mdao.SupersedeCtx(ctx, target.Id, now, 0) > 0 {
					stale = append(stale, target.Id)
				}
			case "UPDATE":
				target := mdao.GetByIdCtx(ctx, act.TargetID)
				if !sameOwner(target, sc) || !target.IsActive() || strings.TrimSpace(act.Content) == "" {
					continue
				}
				if strings.TrimSpace(act.Content) == strings.TrimSpace(target.Content.String) {
					continue
				}
				rec := newMemoryRecord(session, sc, act, toMsgID, now, target.Version.Int32+1)
				// 继承旧条目的作用域/场景/关键词（动作未显式给出时）
				rec.Scope.Set(target.Scope.String)
				rec.Scene.Set(target.Scene.String)
				rec.SceneId.Set(target.SceneId.String)
				if act.Kind != "" {
					rec.Kind.Set(act.Kind)
				} else {
					rec.Kind.Set(target.Kind.String)
				}
				if rec.Kind.String == "" {
					rec.Kind.Set(model.KindFact)
				}
				if len(act.Keywords) == 0 {
					rec.KeywordsJson.Set(target.KeywordsJson.String)
				}
				rec.MetaJson.Set(target.MetaJson.String)
				if act.Importance <= 0 && target.Importance.Int32 > 0 {
					rec.Importance.Set(target.Importance.Int32)
				}
				rec.ValidFrom.Set(now)
				rec.Version.Set(target.Version.Int32 + 1)
				mdao.InsertObjCtx(ctx, rec)
				mdao.SupersedeCtx(ctx, target.Id, now, rec.Id)
				added = append(added, rec.Id)
				stale = append(stale, target.Id)
			case "ADD":
				if strings.TrimSpace(act.Content) == "" {
					continue
				}
				rec := newMemoryRecord(session, sc, act, toMsgID, now, 1)
				if rec.ContentHash.String != "" && mdao.FindActiveByHashCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, rec.ContentHash.String) != nil {
					continue
				}
				mdao.InsertObjCtx(ctx, rec)
				added = append(added, rec.Id)
			}
		}
		sets := map[string]any{
			"summary_msg_id": toMsgID,
			"updated_at":     now,
		}
		if s := strings.TrimSpace(res.Summary); s != "" {
			sets["summary"] = s
		}
		sdao.Update().SetMap(sets).Where("id=?", session.Id).ExecCtx(ctx)
	})
	// 同步内存中的会话状态
	session.SummaryMsgId.Set(toMsgID)
	session.UpdatedAt.Set(now)
	if s := strings.TrimSpace(res.Summary); s != "" {
		session.Summary.Set(s)
	}
	return added, stale
}

func sameOwner(m *model.AiMemory, sc Scope) bool {
	if m == nil {
		return false
	}
	return m.Namespace.String == sc.Namespace && m.OwnerType.String == sc.OwnerType && m.OwnerId.String == sc.OwnerID
}

// newMemoryRecord 按动作构造一条新记忆记录（scope=global 时不绑定场景对象）
func newMemoryRecord(session *model.ChatSession, sc Scope, act ExtractAction, toMsgID, now int64, version int32) *model.AiMemory {
	rec := &model.AiMemory{}
	rec.Namespace.Set(sc.Namespace)
	rec.OwnerType.Set(sc.OwnerType)
	rec.OwnerId.Set(sc.OwnerID)
	scope := act.Scope
	if scope == "" {
		scope = model.ScopeScene
	}
	rec.Scope.Set(scope)
	if scope == model.ScopeGlobal {
		rec.Scene.Set("")
		rec.SceneId.Set("")
	} else {
		rec.Scene.Set(session.Scene.String)
		rec.SceneId.Set(session.SceneId.String)
	}
	kind := strings.TrimSpace(act.Kind)
	if kind == "" {
		if scope == model.ScopeGlobal {
			kind = model.KindFact
		} else {
			kind = model.KindQA
		}
	}
	rec.Kind.Set(kind)
	content := strings.TrimSpace(act.Content)
	rec.Content.Set(content)
	rec.KeywordsJson.Set(marshalKeywords(act.Keywords))
	rec.MetaJson.Set("")
	imp := act.Importance
	if imp <= 0 {
		imp = 3
	}
	rec.Importance.Set(int32(imp))
	rec.Confidence.Set(int32(act.Confidence))
	rec.AccessCount.Set(int32(0))
	rec.LastAccessAt.Set(int64(0))
	rec.ValidFrom.Set(now)
	rec.ValidTo.Set(int64(0))
	rec.SupersededBy.Set(int64(0))
	rec.Version.Set(version)
	rec.SourceSessionId.Set(session.Id)
	rec.SourceMessageId.Set(toMsgID)
	rec.Source.Set("extract")
	rec.ContentHash.Set(sha256Hex(content))
	rec.EmbedModel.Set("")
	rec.EmbedStatus.Set(model.EmbedStatusPending)
	rec.Status.Set(model.MemoryStatusActive)
	rec.CreatedAt.Set(now)
	rec.UpdatedAt.Set(now)
	return rec
}

// processExtractJob 处理一个抽取任务：读新消息 → 找候选 → 调模型 → 落库 → 同步向量/画像
func processExtractJob(ctx context.Context, job *model.AiMemoryJob) error {
	sessionID := job.SessionId.Int64
	toMsgID := job.ToMessageId.Int64
	fromMsgID := job.FromMessageId.Int64
	session := sessiondao.New().GetByIdCtx(ctx, sessionID)
	if session == nil || session.Status.Int32 == model.SessionStatusDeleted {
		return nil
	}
	p := DefaultPolicy()
	from := fromMsgID
	if session.SummaryMsgId.Int64 > from {
		from = session.SummaryMsgId.Int64 // 处理时以最新进度为准，避免任务重叠导致重复抽取
	}
	to := toMsgID
	if to <= from {
		return nil
	}
	msgs := messagedao.New().ListRangeCtx(ctx, sessionID, from, to)
	if len(msgs) == 0 {
		return nil
	}
	sc := Scope{Namespace: session.Namespace.String, OwnerType: session.OwnerType.String, OwnerID: session.OwnerId.String}
	var qb strings.Builder
	for _, m := range msgs {
		if m.Role.String == "user" {
			qb.WriteString(m.Content.String)
			qb.WriteString("\n")
			if qb.Len() > 600 {
				break
			}
		}
	}
	query := truncateRunes(strings.TrimSpace(qb.String()), 400)
	existing := findCandidateMemories(ctx, sc, session.Scene.String, session.SceneId.String, query, 6, p)
	scene := SceneOf(session.Scene.String)
	desc := ""
	safeRun("describe_scene", func() { desc = scene.Describe(ctx, session.SceneId.String) })
	system, userPrompt := buildExtractPrompt(scene, desc, session.Scene.String, session.SceneId.String,
		session.Summary.String, existing, msgs)

	cctx, cancel := context.WithTimeout(ctx, time.Duration(p.LLMTimeoutSeconds)*time.Second)
	defer cancel()
	out, err := chatComplete(cctx, system, userPrompt)
	if err != nil {
		return fmt.Errorf("调用抽取模型失败: %w", err)
	}
	if strings.TrimSpace(out) == "" {
		return fmt.Errorf("抽取模型返回为空")
	}
	res, err := parseExtractResult(out)
	if err != nil {
		return err
	}
	added, stale := applyExtractResult(ctx, session, to, res, p)
	if len(added) > 0 {
		safeRun("sync_vectors", func() { syncMemoryVectors(ctx, added) })
	}
	if len(stale) > 0 {
		safeRun("delete_vectors", func() { deleteVectors(ctx, stale) })
	}
	safeRun("archive_excess", func() { archiveExcess(ctx, sc, p) })
	safeRun("rebuild_profile", func() { RebuildProfile(ctx, sc) })
	logkit.Info("ai memory extracted", "session", session.Id, "to_message", to, "added", len(added), "stale", len(stale))
	return nil
}
