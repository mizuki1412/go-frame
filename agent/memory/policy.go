package memory

import (
	"context"
	"sync"

	"github.com/mizuki1412/go-frame/pkg/service/configkit"
)

// KindHint 场景允许的记忆类型说明（写进抽取 Prompt）
type KindHint struct {
	Kind string
	Desc string
}

// ExtractHint 场景对记忆抽取的补充要求
type ExtractHint struct {
	Kinds []KindHint // 允许的 kind 及含义
	Rules string     // 该场景的额外抽取规则（可空）
}

// Scene 业务场景适配接口：通用内核不认识「书」，只通过 Scene 获取场景描述与抽取规则。
type Scene interface {
	// Name 场景类型标识，如 "book"
	Name() string
	// Describe 场景对象描述（给抽取与渲染用），如《书名》作者；对象不存在时返回空串
	Describe(ctx context.Context, sceneID string) string
	// ExtractHint 允许的 kind 及补充抽取规则
	ExtractHint() ExtractHint
}

// SceneLabeler 可选接口：自定义记忆块里对「本场景 / 其他对象」的称呼。
// 不实现时默认用「本场景 / 其他对象」。
type SceneLabeler interface {
	CurrentLabel() string             // 如 "本书"
	OtherLabel(sceneID string) string // 如 "其他书《xxx》"
}

var (
	sceneMu sync.RWMutex
	scenes  = map[string]Scene{}
)

// RegisterScene 注册场景适配（进程启动时调用；同名覆盖）
func RegisterScene(s Scene) {
	if s == nil || s.Name() == "" {
		return
	}
	sceneMu.Lock()
	defer sceneMu.Unlock()
	scenes[s.Name()] = s
}

// SceneOf 取已注册的场景适配；未注册时返回一个最小默认实现（不 panic）
func SceneOf(name string) Scene {
	sceneMu.RLock()
	s, ok := scenes[name]
	sceneMu.RUnlock()
	if ok && s != nil {
		return s
	}
	return defaultScene{name: name}
}

type defaultScene struct{ name string }

func (d defaultScene) Name() string                            { return d.name }
func (d defaultScene) Describe(context.Context, string) string { return "" }
func (d defaultScene) ExtractHint() ExtractHint                { return ExtractHint{} }
func (d defaultScene) CurrentLabel() string                    { return "本场景" }
func (d defaultScene) OtherLabel(sceneID string) string        { return "其他对象" }

// Policy 召回/写入策略（默认值来自 memory.* 配置，业务可按次覆盖）
type Policy struct {
	// 作用域权重
	SceneWeight      float64 // 同场景对象
	GlobalWeight     float64 // 用户全局
	OtherSceneWeight float64 // 同 scene 类型、不同 scene_id（其他书）
	CrossSceneWeight float64 // 不同 scene 类型（<=0 不召回）

	// 相似度门槛
	MinSimScene float64
	MinSimOther float64

	// 时间衰减半衰期（天）
	SceneHalfLifeDays  float64
	GlobalHalfLifeDays float64
	PrepHalfLifeDays   float64

	// 注入预算
	MaxItems         int
	MaxOtherItems    int
	MaxContextChars  int
	RecallCandidates int

	// 写入/任务节奏
	ExtractEveryMsgs      int
	IdleCloseMinutes      int
	MaxActivePerUser      int
	WorkerIntervalSeconds int
	LLMTimeoutSeconds     int
	EmbedStaleSeconds     int
}

// DefaultPolicy 从配置读取当前策略
func DefaultPolicy() Policy {
	p := Policy{
		SceneWeight:           getFloat(ConfigSceneWeight, 1.0),
		GlobalWeight:          getFloat(ConfigGlobalWeight, 0.85),
		OtherSceneWeight:      getFloat(ConfigOtherSceneWeight, 0.6),
		CrossSceneWeight:      getFloat(ConfigCrossSceneWeight, 0.3),
		MinSimScene:           getFloat(ConfigMinSimScene, 0.45),
		MinSimOther:           getFloat(ConfigMinSimOther, 0.55),
		SceneHalfLifeDays:     getFloat(ConfigSceneHalfLifeDays, 90),
		GlobalHalfLifeDays:    getFloat(ConfigGlobalHalfLifeDays, 180),
		PrepHalfLifeDays:      getFloat(ConfigPrefHalfLifeDays, 365),
		MaxItems:              configkit.GetInt(ConfigMaxItems, 5),
		MaxOtherItems:         configkit.GetInt(ConfigMaxOtherItems, 2),
		MaxContextChars:       configkit.GetInt(ConfigMaxContextChars, 600),
		RecallCandidates:      configkit.GetInt(ConfigRecallCandidates, 12),
		ExtractEveryMsgs:      configkit.GetInt(ConfigExtractEveryMsgs, 6),
		IdleCloseMinutes:      configkit.GetInt(ConfigIdleCloseMinutes, 15),
		MaxActivePerUser:      configkit.GetInt(ConfigMaxActivePerUser, 300),
		WorkerIntervalSeconds: configkit.GetInt(ConfigWorkerIntervalSec, 5),
		LLMTimeoutSeconds:     configkit.GetInt(ConfigLLMTimeoutSeconds, 60),
		EmbedStaleSeconds:     configkit.GetInt(ConfigEmbedStaleSeconds, 600),
	}
	if p.MaxItems <= 0 {
		p.MaxItems = 5
	}
	if p.MaxOtherItems < 0 {
		p.MaxOtherItems = 0
	}
	if p.MaxContextChars <= 0 {
		p.MaxContextChars = 600
	}
	if p.RecallCandidates <= 0 {
		p.RecallCandidates = 12
	}
	if p.ExtractEveryMsgs <= 0 {
		p.ExtractEveryMsgs = 6
	}
	if p.IdleCloseMinutes <= 0 {
		p.IdleCloseMinutes = 15
	}
	if p.WorkerIntervalSeconds <= 0 {
		p.WorkerIntervalSeconds = 5
	}
	if p.LLMTimeoutSeconds <= 0 {
		p.LLMTimeoutSeconds = 60
	}
	if p.EmbedStaleSeconds <= 0 {
		p.EmbedStaleSeconds = 600
	}
	return p
}
