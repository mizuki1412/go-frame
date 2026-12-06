package configkey

// mineru.* MinerU 文档解析服务配置（V1 Tasks API 4.1+，业务实现在主项目 mineru/）

// MineruNodes MinerU 节点配置（必填，至少一个节点；map，键=节点名，值含 url/concurrency/apiKey/tier 子键；
// 结构化 map 无法用 cobra flag 表达，不注册 flag，仅由 config.yml 提供——与 mcp.servers 同例外）。
// 没有单节点 baseUrl 回退：节点是解析后端的唯一来源。客户端在有空槽的健康节点中按「最少在飞」
// 分派文件，节点故障自动摘除并在恢复后重新接入；apiKey/tier 缺省回退 mineru 顶层同名字段，
// concurrency 缺省 1
const MineruNodes = "mineru.nodes"

// MineruNodes 字段名（mineru.nodes.<name>.<field>）
const (
	MineruNodesFieldURL         = "url"         // 节点服务地址（必填；空/非法的节点跳过）
	MineruNodesFieldConcurrency = "concurrency" // 本节点同时处理的文件数（默认 1；建议=服务端 --concurrency）
	MineruNodesFieldApiKey      = "apiKey"      // 节点级 API Key（缺省回退 mineru.apiKey）
	MineruNodesFieldTier        = "tier"        // 节点级档位（缺省回退 mineru.tier）
)

// MineruApiKey MinerU API Key（Bearer 认证，--api-key 启动鉴权时填写）；本地匿名部署留空
const MineruApiKey = "mineru.apiKey"

// MineruTier 解析档位：flash/basic/standard/advanced（默认 basic；
// CPU 自建镜像只烘焙 basic 档模型，standard 会被服务端明确拒绝）
const MineruTier = "mineru.tier"

// MineruPollTimeoutSeconds 单文件解析轮询预算秒数：任务 waiting-file/pending/running 的最长等待，
// 超时后本次放弃（服务端任务可能仍在跑，凭 task_id 可续查）；0 不限制（默认 1800）
const MineruPollTimeoutSeconds = "mineru.pollTimeoutSeconds"

// MineruPdfChunkPages 大 PDF 分片页数上限（默认 200，0=不拆分）：PDF 页数超过该值时按
// 1-200、201-400… 拆成多个 page_range 任务分别解析（每片单独轮询预算，规避服务端
// 单文件 --task-timeout），全部分片完成后合并 markdown 与 images 为一份产物
const MineruPdfChunkPages = "mineru.pdfChunkPages"

// MineruImageParse 是否启用 Office 产物图片二次解析合并：Office 文档原生解析只提取内嵌
// 图片不做内容识别，产物 markdown 中每处图片引用将作为图片再次交 MinerU 解析，解析出的
// markdown 合并回引用位置（结果留存于产物目录 images-parsed/）；仅对 Office 源生效（默认开启）
const MineruImageParse = "mineru.imageParse"

// MineruPdfChunkConcurrency 单个大 PDF 内部的分片并发度（默认 2）：超过 pdfChunkPages 的 PDF
// 拆成多个 page_range 任务后，除首片外其余分片按此并发度同时派发，让一个超大 PDF 的多片
// 分散到不同节点的并发槽（整本解析时一个文件只占 1 个槽，大文件收尾阶段其余节点会空转）。
// 首片仍单独先跑，负责上传源文件；其余分片靠 sha256 秒传预检复用服务端源缓存
const MineruPdfChunkConcurrency = "mineru.pdfChunkConcurrency"

// MineruProbeIntervalSeconds 被摘除节点的后台探活间隔秒数（默认 30，0=关闭后台探活）。
// 节点因传输层故障或 5xx 被摘除后，批量运行期间按此间隔轮询 GET /v1/health，
// 恢复即重新接入并唤醒等待中的分派；关闭后台探活时，仅在全池摘除或全池试尽时才被动探活，
// 其余节点仍健康期间被摘除节点会一直空闲
const MineruProbeIntervalSeconds = "mineru.probeIntervalSeconds"
