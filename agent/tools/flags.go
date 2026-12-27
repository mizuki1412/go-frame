package tools

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// qdrant.* Qdrant 向量库（知识库检索后端）
	// QdrantBaseUrl Qdrant 服务地址（如 http://127.0.0.1:6333）。
	// 留空或 qdrant.collection / embedding.baseUrl / embedding.model 任一未配置时不注册知识库检索工具。
	QdrantBaseUrl = "qdrant.baseUrl"
	// QdrantApiKey Qdrant API Key（api-key 请求头）；服务端未开启鉴权时留空
	QdrantApiKey = "qdrant.apiKey"
	// QdrantCollection 知识库集合名（默认 kb；须与 kb index 写入的集合一致）
	QdrantCollection = "qdrant.collection"
	// QdrantVectorName 稠密向量名（默认 dense；须与集合建库时的向量名一致）
	QdrantVectorName = "qdrant.vectorName"
	// QdrantTextField 全文索引所在的 payload 字段名（默认 text；BM25 关键词路使用）
	QdrantTextField = "qdrant.textField"
	// QdrantTopK 每次检索返回的 chunk 数量（默认 5）
	QdrantTopK = "qdrant.topK"
	// QdrantCandidates 混合检索各路预取候选数（默认 20，最终融合后取 topK）
	QdrantCandidates = "qdrant.candidates"
	// QdrantScoreThreshold 稠密向量相似度阈值（默认 0=不启用；仅纯向量模式生效，融合后的 RRF 分数不适用）
	QdrantScoreThreshold = "qdrant.scoreThreshold"
	// QdrantHybrid 是否启用混合检索（稠密向量 + 全文 BM25，RRF 融合，默认 true）；
	// 全文索引不存在等失败时自动降级为纯向量检索
	QdrantHybrid = "qdrant.hybrid"
	// QdrantTimeoutSeconds 检索请求超时秒数（默认 30）
	QdrantTimeoutSeconds = "qdrant.timeoutSeconds"

	// embedding.* OpenAI 兼容 Embedding 接口（查询向量与 kb index 入库共用）
	// EmbeddingBaseUrl 服务地址（OpenAI 兼容根地址，如 http://127.0.0.1:11434/v1；请求发往 <baseUrl>/embeddings）
	EmbeddingBaseUrl = "embedding.baseUrl"
	// EmbeddingApiKey Embedding 服务 API Key（Bearer 认证）；本地匿名部署留空
	EmbeddingApiKey = "embedding.apiKey"
	// EmbeddingModel 向量模型名（如 bge-m3；须与 kb index 入库时的模型一致，向量维度不同无法互相检索）
	EmbeddingModel = "embedding.model"
	// EmbeddingTimeoutSeconds Embedding 请求超时秒数（默认 30）
	EmbeddingTimeoutSeconds = "embedding.timeoutSeconds"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(QdrantBaseUrl, "", "Qdrant 服务地址，如 http://127.0.0.1:6333")
		f.String(QdrantApiKey, "", "Qdrant API Key（api-key 请求头），未开启鉴权留空")
		f.String(QdrantCollection, "kb", "Qdrant 知识库集合名")
		f.String(QdrantVectorName, "dense", "Qdrant 稠密向量名")
		f.String(QdrantTextField, "text", "Qdrant 全文索引所在的 payload 字段名（BM25 关键词路）")
		f.Int(QdrantTopK, 5, "每次检索返回的 chunk 数量")
		f.Int(QdrantCandidates, 20, "混合检索各路预取候选数")
		f.String(QdrantScoreThreshold, "0", "稠密向量相似度阈值，0=不启用（仅纯向量模式生效）")
		f.Bool(QdrantHybrid, true, "是否启用混合检索（稠密向量 + BM25，RRF 融合）")
		f.Int(QdrantTimeoutSeconds, 30, "Qdrant 检索请求超时秒数")
		f.String(EmbeddingBaseUrl, "", "Embedding 服务地址（OpenAI 兼容根地址，如 http://127.0.0.1:11434/v1）")
		f.String(EmbeddingApiKey, "", "Embedding 服务 API Key（Bearer 认证）")
		f.String(EmbeddingModel, "", "Embedding 模型名（如 bge-m3）")
		f.Int(EmbeddingTimeoutSeconds, 30, "Embedding 请求超时秒数")
	})
}
