// Package interestdao ai_user_interest 表的数据访问（L3 兴趣画像）。
package interestdao

import (
	"context"

	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

// Dao 用户兴趣画像（ai_user_interest 表）
type Dao struct {
	sqlkit.Dao[model.AiUserInterest]
}

func New(ds ...*sqlkit.DataSource) Dao {
	return Dao{sqlkit.New[model.AiUserInterest](ds...)}
}

// DeleteByOwnerSourceCtx 删除某归属某来源的全部标签（重建画像前先清旧）
func (dao Dao) DeleteByOwnerSourceCtx(ctx context.Context, namespace, ownerType, ownerID, source string) int64 {
	return dao.Delete().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID).
		Where("source=?", source).
		ExecCtx(ctx)
}

// ListTopCtx 取某归属得分最高的标签
func (dao Dao) ListTopCtx(ctx context.Context, namespace, ownerType, ownerID string, limit int) []*model.AiUserInterest {
	if limit <= 0 {
		return nil
	}
	return dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID).
		OrderByDesc("score").
		OrderByDesc("id").
		Limit(uint64(limit)).
		ListCtx(ctx)
}
