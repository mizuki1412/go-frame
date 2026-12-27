package model

import "github.com/mizuki1412/go-frame/pkg/class"

// AiUserInterest 用户兴趣画像（L3，由有效记忆关键词离线聚合得到；与 L2 记忆分开存储，
// 供推荐等下游消费，不回流进对话 Prompt）
type AiUserInterest struct {
	Id        int64         `json:"id" db:"id" pk:"true" table:"ai_user_interest" auto:"true" comment:"主键"`
	Namespace class.String  `json:"namespace" db:"namespace" comment:"命名空间"`
	OwnerType class.String  `json:"owner_type" db:"owner_type" comment:"归属类型"`
	OwnerId   class.String  `json:"owner_id" db:"owner_id" comment:"归属 id"`
	TagType   class.String  `json:"tag_type" db:"tag_type" comment:"标签类型：topic/category/author 等"`
	TagValue  class.String  `json:"tag_value" db:"tag_value" comment:"标签值"`
	Score     class.Float64 `json:"score" db:"score" comment:"综合得分（重要度×时间衰减累加）"`
	Source    class.String  `json:"source" db:"source" comment:"来源：memory/behavior"`
	UpdatedAt class.Int64   `json:"updated_at" db:"updated_at" comment:"更新时间（秒）"`
}
