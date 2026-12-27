// Package messagedao ai_chat_message 表的数据访问。
package messagedao

import (
	"context"

	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

// Dao AI 会话消息（ai_chat_message 表）
type Dao struct {
	sqlkit.Dao[model.ChatMessage]
}

func New(ds ...*sqlkit.DataSource) Dao {
	return Dao{sqlkit.New[model.ChatMessage](ds...)}
}

// ListRecentCtx 会话最近 limit 条完整消息（id 倒序，调用方自行反转为时间正序）
func (dao Dao) ListRecentCtx(ctx context.Context, sessionID int64, limit int) []*model.ChatMessage {
	if sessionID <= 0 || limit <= 0 {
		return nil
	}
	return dao.Select().
		Where("session_id=?", sessionID).
		Where("status=?", model.MessageStatusComplete).
		OrderByDesc("id").
		Limit(uint64(limit)).
		ListCtx(ctx)
}

// ListRangeCtx 取会话 (fromExclusive, toInclusive] 之间参与记忆抽取的消息
// （仅服务端产生的完整消息；客户端导入的历史 source=2 不参与抽取）
func (dao Dao) ListRangeCtx(ctx context.Context, sessionID, fromExclusive, toInclusive int64) []*model.ChatMessage {
	if sessionID <= 0 {
		return nil
	}
	return dao.Select().
		Where("session_id=?", sessionID).
		Where("id>?", fromExclusive).
		Where("id<=?", toInclusive).
		Where("status=?", model.MessageStatusComplete).
		Where("source=?", model.MessageSourceServer).
		OrderBy("id").
		ListCtx(ctx)
}

// CountExtractableSinceCtx 统计会话中 summary_msg_id 之后待抽取的服务端完整消息数
func (dao Dao) CountExtractableSinceCtx(ctx context.Context, sessionID, afterID int64) int64 {
	if sessionID <= 0 {
		return 0
	}
	return dao.Select().
		Where("session_id=?", sessionID).
		Where("id>?", afterID).
		Where("status=?", model.MessageStatusComplete).
		Where("source=?", model.MessageSourceServer).
		CountCtx(ctx)
}

// MaxExtractableIdCtx 会话中 afterID 之后待抽取消息的最大 id（0 表示没有）
func (dao Dao) MaxExtractableIdCtx(ctx context.Context, sessionID, afterID int64) int64 {
	if sessionID <= 0 {
		return 0
	}
	return dao.Select("id").
		Where("session_id=?", sessionID).
		Where("id>?", afterID).
		Where("status=?", model.MessageStatusComplete).
		Where("source=?", model.MessageSourceServer).
		OrderByDesc("id").
		OneNumberCtx(ctx)
}

// ListBySessionCtx 会话消息分页（beforeID>0 时取更早的消息，按 id 倒序）
func (dao Dao) ListBySessionCtx(ctx context.Context, sessionID, beforeID int64, limit int) []*model.ChatMessage {
	if sessionID <= 0 || limit <= 0 {
		return nil
	}
	q := dao.Select().
		Where("session_id=?", sessionID).
		Where("status=?", model.MessageStatusComplete)
	if beforeID > 0 {
		q = q.Where("id<?", beforeID)
	}
	return q.OrderByDesc("id").Limit(uint64(limit)).ListCtx(ctx)
}

// DeleteBySessionCtx 物理删除某会话的全部消息（仅用于用户删除会话）
func (dao Dao) DeleteBySessionCtx(ctx context.Context, sessionID int64) int64 {
	if sessionID <= 0 {
		return 0
	}
	return dao.Delete().Where("session_id=?", sessionID).ExecCtx(ctx)
}
