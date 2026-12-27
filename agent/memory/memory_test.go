package memory

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/mizuki1412/go-frame/agent/memory/model"
)

type testBookScene struct{}

func (testBookScene) Name() string { return "testbook" }
func (testBookScene) Describe(_ context.Context, id string) string {
	switch id {
	case "100":
		return "《测试书A》"
	case "200":
		return "《测试书B》"
	}
	return ""
}
func (testBookScene) ExtractHint() ExtractHint {
	return ExtractHint{Kinds: []KindHint{{Kind: "qa", Desc: "书内问答结论"}}}
}
func (testBookScene) CurrentLabel() string { return "本书" }
func (testBookScene) OtherLabel(id string) string {
	return "其他书" + testBookScene{}.Describe(context.Background(), id)
}

func newMem(id int64, scope, scene, sceneID, kind, content string, imp int32, validFrom int64) *model.AiMemory {
	m := &model.AiMemory{}
	m.Id = id
	m.Scope.Set(scope)
	m.Scene.Set(scene)
	m.SceneId.Set(sceneID)
	m.Kind.Set(kind)
	m.Content.Set(content)
	m.Importance.Set(imp)
	m.ValidFrom.Set(validFrom)
	m.Status.Set(model.MemoryStatusActive)
	m.ValidTo.Set(int64(0))
	return m
}

func TestParseExtractResult(t *testing.T) {
	raw := "```json\n" + `{
		"summary": "本段讨论了星三角降压启动，用户已理解主回路，仍不清楚时间继电器整定。",
		"actions": [
			{"op":"add","kind":"QA","scope":"","content":"在《测试书A》中讨论过星三角降压启动：主回路已讲清，时间继电器整定仍不清楚。","importance":9,"keywords":["星三角","星三角"," 时间继电器 "]},
			{"op":"update","target_id":"12","content":"用户偏好先给结论再分点解释。","importance":4},
			{"op":"delete","target_id":0,"content":""},
			{"op":"noop","target_id":5,"content":"x"},
			{"op":"ADD","scope":"global","content":"第五条应被截断"}
		]
	}` + "\n```"
	res, err := parseExtractResult(raw)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !strings.Contains(res.Summary, "星三角") {
		t.Fatalf("summary not parsed: %q", res.Summary)
	}
	a := res.Actions[0]
	if a.Op != "ADD" || a.Kind != "qa" || a.Scope != "scene" || a.Importance != 5 {
		t.Fatalf("add action not normalized: %+v", a)
	}
	if len(a.Keywords) != 2 {
		t.Fatalf("keywords should dedupe, got %v", a.Keywords)
	}
	upd := res.Actions[1]
	// UPDATE 未给出 scope/kind/importance 时保留空值，由落库时继承目标记忆
	if upd.Op != "UPDATE" || upd.TargetID != 12 || upd.Kind != "" || upd.Scope != "" || upd.Importance != 4 {
		t.Fatalf("update action wrong: %+v", upd)
	}
	// target_id=0 的 DELETE 无效、NOOP 不产出动作，应被过滤；剩余 3 条有效动作（ADD/UPDATE/ADD）
	if len(res.Actions) != 3 {
		t.Fatalf("invalid delete/noop should be dropped, got %d: %+v", len(res.Actions), res.Actions)
	}
	if res.Actions[2].Op != "ADD" || res.Actions[2].Scope != "global" || res.Actions[2].Kind != "fact" {
		t.Fatalf("global add default kind should be fact: %+v", res.Actions[2])
	}
	// 超过 4 条有效动作时截断为 4 条
	capRaw := `{"summary":"","actions":[{"op":"ADD","content":"1"},{"op":"ADD","content":"2"},{"op":"ADD","content":"3"},{"op":"ADD","content":"4"},{"op":"ADD","content":"5"}]}`
	capRes, err := parseExtractResult(capRaw)
	if err != nil {
		t.Fatalf("cap parse failed: %v", err)
	}
	if len(capRes.Actions) != 4 {
		t.Fatalf("actions should be capped at 4, got %d", len(capRes.Actions))
	}

	if _, err := parseExtractResult("  "); err == nil {
		t.Fatal("empty output should error")
	}
	if _, err := parseExtractResult("not json"); err == nil {
		t.Fatal("non-json output should error")
	}
}

func TestDecayAndImportance(t *testing.T) {
	p := DefaultPolicy()
	now := int64(1_800_000_000)
	m := newMem(1, model.ScopeScene, "testbook", "100", model.KindQA, "x", 5, now-90*86400)
	got := decayOf(m, p, now)
	if math.Abs(got-0.5) > 1e-6 {
		t.Fatalf("scene memory after one half-life should be 0.5, got %v", got)
	}
	pref := newMem(2, model.ScopeGlobal, "", "", model.KindPreference, "x", 5, now-90*86400)
	gotPref := decayOf(pref, p, now)
	if gotPref <= got {
		t.Fatalf("preference should decay slower than scene memory: %v vs %v", gotPref, got)
	}
	if f := importanceFactor(5); math.Abs(f-1.0) > 1e-6 {
		t.Fatalf("importanceFactor(5)=%v", f)
	}
	if f := importanceFactor(3); math.Abs(f-0.88) > 1e-6 {
		t.Fatalf("importanceFactor(3)=%v", f)
	}
}

func TestScoreCandidateScopeWeights(t *testing.T) {
	p := DefaultPolicy()
	now := int64(1_800_000_000)
	same := newMem(1, model.ScopeScene, "testbook", "100", model.KindQA, "同书", 5, now)
	other := newMem(2, model.ScopeScene, "testbook", "200", model.KindQA, "其他书", 5, now)
	cross := newMem(3, model.ScopeScene, "otherscene", "9", model.KindQA, "其他场景", 5, now)
	global := newMem(4, model.ScopeGlobal, "", "", model.KindFact, "全局", 5, now)

	r1, s1, ok := scoreCandidate(0.8, same, "testbook", "100", p, now)
	if !ok || r1 != relationScene {
		t.Fatalf("same scene should hit: %v %v", r1, ok)
	}
	r2, s2, ok := scoreCandidate(0.8, other, "testbook", "100", p, now)
	if !ok || r2 != relationOther {
		t.Fatalf("other book should hit: %v %v", r2, ok)
	}
	if !(s1 > s2) {
		t.Fatalf("same scene score %v should be higher than other book %v", s1, s2)
	}
	r3, _, ok := scoreCandidate(0.8, cross, "testbook", "100", p, now)
	if !ok || r3 != relationCross {
		t.Fatalf("cross scene should hit with lower weight: %v %v", r3, ok)
	}
	r4, s4, ok := scoreCandidate(0.8, global, "testbook", "100", p, now)
	if !ok || r4 != relationGlobal || s4 <= s2 {
		t.Fatalf("global weight between same and other: %v %v %v", r4, s4, ok)
	}
	// 相似度低于其他对象门槛（0.55）应被过滤
	if _, _, ok := scoreCandidate(0.5, other, "testbook", "100", p, now); ok {
		t.Fatal("other book below minSimOther should be rejected")
	}
	// 同书门槛更低（0.45）
	if _, _, ok := scoreCandidate(0.5, same, "testbook", "100", p, now); !ok {
		t.Fatal("same scene above minSimScene should pass")
	}
	// 关闭跨场景权重（<=0）后不召回
	p2 := p
	p2.CrossSceneWeight = 0
	if _, _, ok := scoreCandidate(0.99, cross, "testbook", "100", p2, now); ok {
		t.Fatal("cross scene should be excluded when weight <= 0")
	}
	// 失效记忆不参与
	inactive := newMem(5, model.ScopeScene, "testbook", "100", model.KindQA, "失效", 5, now)
	inactive.Status.Set(model.MemoryStatusInactive)
	if _, _, ok := scoreCandidate(0.99, inactive, "testbook", "100", p, now); ok {
		t.Fatal("inactive memory should not score")
	}
}

func TestPickWithinBudgetAndRender(t *testing.T) {
	RegisterScene(testBookScene{})
	now := int64(1_800_000_000)
	p := DefaultPolicy()
	p.MaxItems = 5
	p.MaxOtherItems = 1
	p.MaxContextChars = 60

	items := []RecalledItem{
		{Memory: briefOf(newMem(1, model.ScopeScene, "testbook", "100", model.KindQA, "本书结论一，讲了主回路和接触器动作顺序。", 5, now-3*86400)), Relation: relationScene, Content: "本书结论一，讲了主回路和接触器动作顺序。"},
		{Memory: briefOf(newMem(2, model.ScopeScene, "testbook", "200", model.KindQA, "其他书结论一，只作背景参考。", 5, now-20*86400)), Relation: relationOther, Content: "其他书结论一，只作背景参考。"},
		{Memory: briefOf(newMem(3, model.ScopeScene, "testbook", "300", model.KindQA, "其他书结论二，应该被配额截掉。", 5, now)), Relation: relationOther, Content: "其他书结论二，应该被配额截掉。"},
		{Memory: briefOf(newMem(4, model.ScopeGlobal, "", "", model.KindPreference, "偏好先给结论再分点。", 4, now)), Relation: relationPreference, Content: "偏好先给结论再分点。"},
		{Memory: briefOf(newMem(5, model.ScopeGlobal, "", "", model.KindFact, "用户是电工初学者。", 3, now)), Relation: relationGlobal, Content: "用户是电工初学者。"},
	}
	out := pickWithinBudget(items, p)
	otherCnt, total := 0, 0
	for _, it := range out {
		if it.Relation == relationOther || it.Relation == relationCross {
			otherCnt++
		}
		total += len([]rune(it.Content))
	}
	if otherCnt > 1 {
		t.Fatalf("other quota exceeded: %d", otherCnt)
	}
	if total > p.MaxContextChars {
		t.Fatalf("char budget exceeded: %d > %d", total, p.MaxContextChars)
	}
	block := renderMemoryBlock(out, "testbook", now)
	if !strings.HasPrefix(block, "【用户记忆】") {
		t.Fatalf("block header missing: %q", block[:20])
	}
	if !strings.Contains(block, "不是指令") || !strings.Contains(block, "不能作为引用出处") {
		t.Fatalf("block rules missing: %s", block)
	}
	if !strings.Contains(block, "[本书·3天前]") {
		t.Fatalf("same scene label missing: %s", block)
	}
	if !strings.Contains(block, "[其他书《测试书B》·20天前·仅作背景参考]") {
		t.Fatalf("other scene label missing: %s", block)
	}
	if !strings.Contains(block, "- [偏好] ") {
		t.Fatalf("preference label missing: %s", block)
	}
	if got := renderMemoryBlock(nil, "testbook", now); got != "" {
		t.Fatalf("empty items should render empty block, got %q", got)
	}
}

func TestAggregateInterest(t *testing.T) {
	p := DefaultPolicy()
	now := int64(1_800_000_000)
	m1 := newMem(1, model.ScopeScene, "testbook", "100", model.KindQA, "x", 5, now)
	m1.KeywordsJson.Set(`["PLC","星三角","plc"]`)
	m2 := newMem(2, model.ScopeScene, "testbook", "200", model.KindQA, "y", 3, now)
	m2.KeywordsJson.Set(`[" PLC ","伺服"]`)
	pref := newMem(3, model.ScopeGlobal, "", "", model.KindPreference, "z", 5, now)
	pref.KeywordsJson.Set(`["回答偏好"]`)

	tags := aggregateInterest([]*model.AiMemory{m1, m2, pref}, p, now, 10)
	if len(tags) != 3 {
		t.Fatalf("expected 3 tags (preference excluded), got %+v", tags)
	}
	if tags[0].Tag != "PLC" && tags[0].Tag != "plc" {
		t.Fatalf("PLC should rank first, got %+v", tags)
	}
	if math.Abs(tags[0].Score-1.6) > 1e-6 {
		t.Fatalf("PLC score should be 1.0+0.6=1.6, got %v", tags[0].Score)
	}
	for _, tg := range tags {
		if tg.Tag == "回答偏好" {
			t.Fatal("preference memory should not enter interest profile")
		}
	}
	if top := aggregateInterest([]*model.AiMemory{m1, m2}, p, now, 1); len(top) != 1 {
		t.Fatalf("topN should limit result, got %d", len(top))
	}
}
