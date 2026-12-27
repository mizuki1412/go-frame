package memory

import (
	"strconv"
	"strings"

	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（memory.*）。权重阈值类用浮点字符串存储，读取时经 getFloat 解析。
const (
	ConfigEnabled            = "memory.enabled"               // 总开关（默认 true）
	ConfigCollection         = "memory.collection"            // Qdrant 记忆集合名（默认 ai_memory）
	ConfigVectorName         = "memory.vectorName"            // 稠密向量名（默认 dense）
	ConfigEmbedDim           = "memory.embedDim"              // 新建集合时的向量维度（默认 1024，须与 embedding 模型一致）
	ConfigSceneWeight        = "memory.sceneWeight"           // 同场景对象权重（默认 1.0）
	ConfigGlobalWeight       = "memory.globalWeight"          // 用户全局权重（默认 0.85）
	ConfigOtherSceneWeight   = "memory.otherSceneWeight"      // 同场景类型、不同对象（如其他书）权重（默认 0.6）
	ConfigCrossSceneWeight   = "memory.crossSceneWeight"      // 不同场景类型权重（默认 0.3；<=0 表示不召回）
	ConfigMinSimScene        = "memory.minSimScene"           // 同场景对象相似度门槛（默认 0.45）
	ConfigMinSimOther        = "memory.minSimOther"           // 全局/其他对象相似度门槛（默认 0.55）
	ConfigSceneHalfLifeDays  = "memory.sceneHalfLifeDays"     // 场景内记忆半衰期天数（默认 90）
	ConfigGlobalHalfLifeDays = "memory.globalHalfLifeDays"    // 全局记忆半衰期天数（默认 180）
	ConfigPrefHalfLifeDays   = "memory.prefHalfLifeDays"      // 偏好记忆半衰期天数（默认 365）
	ConfigMaxItems           = "memory.maxItems"              // 单次最多注入记忆条数（默认 5）
	ConfigMaxOtherItems      = "memory.maxOtherItems"         // 其他对象/其他场景记忆最多条数（默认 2）
	ConfigMaxContextChars    = "memory.maxContextChars"       // 记忆块总字数上限（默认 600）
	ConfigRecallCandidates   = "memory.recallCandidates"      // 语义召回候选数（默认 12）
	ConfigExtractEveryMsgs   = "memory.extractEveryMsgs"      // 每隔多少条完整消息触发一次抽取（默认 6）
	ConfigIdleCloseMinutes   = "memory.idleCloseMinutes"      // 会话空闲多久自动关闭并做最后一次抽取（默认 15）
	ConfigMaxActivePerUser   = "memory.maxActivePerUser"      // 每用户有效记忆上限，超出按重要度/时间归档（默认 300）
	ConfigWorkerIntervalSec  = "memory.workerIntervalSeconds" // worker 轮询间隔秒（默认 5）
	ConfigLLMTimeoutSeconds  = "memory.llmTimeoutSeconds"     // 抽取模型调用超时秒（默认 60）
	ConfigEmbedStaleSeconds  = "memory.embedStaleSeconds"     // 向量同步失败后的重试间隔秒（默认 600）
)

// init 注册本包配置 flag，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.Bool(ConfigEnabled, true, "是否启用 AI 记忆（会话落库、抽取、召回）")
		f.String(ConfigCollection, "ai_memory", "Qdrant 用户记忆集合名")
		f.String(ConfigVectorName, "dense", "Qdrant 记忆稠密向量名")
		f.Int(ConfigEmbedDim, 1024, "新建记忆集合时的向量维度")
		f.Float64(ConfigSceneWeight, 1.0, "同场景对象记忆权重")
		f.Float64(ConfigGlobalWeight, 0.85, "用户全局记忆权重")
		f.Float64(ConfigOtherSceneWeight, 0.6, "同场景类型其他对象（其他书）记忆权重")
		f.Float64(ConfigCrossSceneWeight, 0.3, "不同场景类型记忆权重，<=0 不召回")
		f.Float64(ConfigMinSimScene, 0.45, "同场景对象相似度门槛")
		f.Float64(ConfigMinSimOther, 0.55, "全局/其他对象相似度门槛")
		f.Float64(ConfigSceneHalfLifeDays, 90, "场景内记忆半衰期天数")
		f.Float64(ConfigGlobalHalfLifeDays, 180, "全局记忆半衰期天数")
		f.Float64(ConfigPrefHalfLifeDays, 365, "偏好记忆半衰期天数")
		f.Int(ConfigMaxItems, 5, "单次最多注入记忆条数")
		f.Int(ConfigMaxOtherItems, 2, "其他对象/其他场景记忆最多条数")
		f.Int(ConfigMaxContextChars, 600, "记忆块总字数上限")
		f.Int(ConfigRecallCandidates, 12, "语义召回候选数")
		f.Int(ConfigExtractEveryMsgs, 6, "每隔多少条完整消息触发一次记忆抽取")
		f.Int(ConfigIdleCloseMinutes, 15, "会话空闲多少分钟自动关闭并做最后一次抽取")
		f.Int(ConfigMaxActivePerUser, 300, "每用户有效记忆上限")
		f.Int(ConfigWorkerIntervalSec, 5, "记忆 worker 轮询间隔秒")
		f.Int(ConfigLLMTimeoutSeconds, 60, "记忆抽取模型调用超时秒")
		f.Int(ConfigEmbedStaleSeconds, 600, "向量同步失败后的重试间隔秒")
	})
}

func enabled() bool {
	return configkit.GetBool(ConfigEnabled, true)
}

func getFloat(key string, def float64) float64 {
	s := configkit.GetString(key, strconv.FormatFloat(def, 'f', -1, 64))
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return def
	}
	return v
}
