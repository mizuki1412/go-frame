// Package sessiondao ai_chat_session 表的数据访问。
package sessiondao

import (
	"context"

	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

// Dao AI 会话（ai_chat_session 表）
type Dao struct {
	sqlkit.Dao[model.ChatSession]
}

func New(ds ...*sqlkit.DataSource) Dao {
	return Dao{sqlkit.New[model.ChatSession](ds...)}
}

// GetByIdCtx 按主键取会话（不过滤状态，由调用方判断）
func (dao Dao) GetByIdCtx(ctx context.Context, id int64) *model.ChatSession {
	if id <= 0 {
		return nil
	}
	return dao.SelectOneByIdCtx(ctx, id)
}

// FindReusableCtx 找同一归属 + 场景下最近一个仍进行中（status=0）且 updated_at >= since 的会话
func (dao Dao) FindReusableCtx(ctx context.Context, namespace, ownerType, ownerID, scene, sceneID string, since int64) *model.ChatSession {
	return dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID).
		Where("scene=?", scene).
		Where("scene_id=?", sceneID).
		Where("status=?", model.SessionStatusActive).
		Where("updated_at>=?", since).
		OrderByDesc("updated_at").
		OrderByDesc("id").
		OneCtx(ctx)
}

// ListByOwnerCtx 某归属的会话列表（分页，按最近更新倒序）；scene / sceneID 为空时不过滤
func (dao Dao) ListByOwnerCtx(ctx context.Context, namespace, ownerType, ownerID, scene, sceneID string, page sqlkit.Page) ([]*model.ChatSession, uint64) {
	q := dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID).
		Where("status<>?", model.SessionStatusDeleted)
	if scene != "" {
		q = q.Where("scene=?", scene)
	}
	if sceneID != "" {
		q = q.Where("scene_id=?", sceneID)
	}
	return q.OrderByDesc("updated_at").OrderByDesc("id").PageCtx(ctx, page)
}

// ListIdleCtx 超过 cutoff 未更新、仍进行中的会话（供 worker 空闲关闭）
func (dao Dao) ListIdleCtx(ctx context.Context, cutoff int64, limit int) []*model.ChatSession {
	return dao.Select().
		Where("status=?", model.SessionStatusActive).
		Where("updated_at<?", cutoff).
		OrderBy("id").
		Limit(uint64(limit)).
		ListCtx(ctx)
}
