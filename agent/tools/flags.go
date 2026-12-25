package tools

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// ragflow.* RAGFlow 知识库检索配置
	// RagflowBaseUrl RAGFlow 服务地址（如 http://ragflow-host:9380）。
	// 留空或 ragflow.datasetIds 未配置时不注册知识库检索工具。
	RagflowBaseUrl = "ragflow.baseUrl"
	// RagflowApiKey RAGFlow API Key（Bearer 认证，RAGFlow 网页端生成）
	RagflowApiKey = "ragflow.apiKey"
	// RagflowDatasetIds 要检索的知识库（dataset）ID 列表，英文逗号分隔
	RagflowDatasetIds = "ragflow.datasetIds"
	// RagflowKnnTopK 参与向量相似度计算的候选 chunk 数量（默认 1024）
	RagflowKnnTopK = "ragflow.knnTopK"
	// RagflowSimilarityThreshold 相似度阈值：低于该分数的 chunk 不返回（默认 0.2）
	RagflowSimilarityThreshold = "ragflow.similarityThreshold"
	// RagflowVectorSimilarityWeight 向量相似度权重（0~1），剩余权重给关键词相似度（默认 0.3）
	RagflowVectorSimilarityWeight = "ragflow.vectorSimilarityWeight"
	// RagflowPageSize 每次检索返回的 chunk 数量（默认 5）
	RagflowPageSize = "ragflow.pageSize"
	// RagflowKeyword 是否启用关键词匹配（默认 false）
	RagflowKeyword = "ragflow.keyword"
	// RagflowTimeoutSeconds 检索请求超时秒数（默认 30）
	RagflowTimeoutSeconds = "ragflow.timeoutSeconds"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(RagflowBaseUrl, "", "RAGFlow 服务地址，如 http://ragflow-host:9380")
		f.String(RagflowApiKey, "", "RAGFlow API Key（Bearer 认证）")
		f.String(RagflowDatasetIds, "", "要检索的知识库 dataset ID 列表，英文逗号分隔")
		f.Int(RagflowPageSize, 5, "每次检索返回的 chunk 数量")
		f.String(RagflowSimilarityThreshold, "0.2", "相似度阈值：低于该分数的 chunk 不返回")
		f.String(RagflowVectorSimilarityWeight, "0.3", "向量相似度权重（0~1），剩余权重给关键词相似度")
		f.Int(RagflowKnnTopK, 1024, "参与向量相似度计算的候选 chunk 数量")
		f.Bool(RagflowKeyword, false, "是否启用关键词匹配")
		f.Int(RagflowTimeoutSeconds, 30, "检索请求超时秒数")
	})
}
