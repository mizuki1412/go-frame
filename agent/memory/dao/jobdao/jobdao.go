// Package jobdao ai_memory_job 表的数据访问。
package jobdao

import (
	"context"

	"github.com/Masterminds/squirrel"
	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

// Dao 异步任务（ai_memory_job 表）
type Dao struct {
	sqlkit.Dao[model.AiMemoryJob]
}

func New(ds ...*sqlkit.DataSource) Dao {
	return Dao{sqlkit.New[model.AiMemoryJob](ds...)}
}

// InsertIgnoreCtx 投递任务；唯一键 (type, session_id, to_message_id) 冲突时静默跳过。
// 返回受影响行数（0=已存在）。
func (dao Dao) InsertIgnoreCtx(ctx context.Context, job *model.AiMemoryJob) int64 {
	return dao.InsertObjIgnoreConflictCtx(ctx, job)
}

// ListPendingCtx 待处理任务
func (dao Dao) ListPendingCtx(ctx context.Context, limit int) []*model.AiMemoryJob {
	if limit <= 0 {
		return nil
	}
	return dao.Select().Where("status=?", model.JobStatusPending).OrderBy("id").Limit(uint64(limit)).ListCtx(ctx)
}

// ClaimCtx 抢占任务：status 0→1，retry_count+1；返回受影响行数（1=抢占成功）
func (dao Dao) ClaimCtx(ctx context.Context, id, now int64) int64 {
	return dao.Update().
		Set("status", model.JobStatusRunning).
		Set("started_at", now).
		Set("retry_count", squirrel.Expr("retry_count + 1")).
		Where("id=?", id).
		Where("status=?", model.JobStatusPending).
		ExecCtx(ctx)
}

// MarkDoneCtx 任务成功
func (dao Dao) MarkDoneCtx(ctx context.Context, id, now int64) {
	dao.Update().SetMap(map[string]any{
		"status":      model.JobStatusDone,
		"finished_at": now,
		"error":       "",
	}).Where("id=?", id).ExecCtx(ctx)
}

// MarkPendingCtx 任务失败但可重试：回到待处理
func (dao Dao) MarkPendingCtx(ctx context.Context, id int64, errMsg string) {
	dao.Update().SetMap(map[string]any{
		"status": model.JobStatusPending,
		"error":  errMsg,
	}).Where("id=?", id).ExecCtx(ctx)
}

// MarkFailedCtx 任务永久失败（超过重试次数）
func (dao Dao) MarkFailedCtx(ctx context.Context, id, now int64, errMsg string) {
	dao.Update().SetMap(map[string]any{
		"status":      model.JobStatusFailed,
		"finished_at": now,
		"error":       errMsg,
	}).Where("id=?", id).ExecCtx(ctx)
}

// ResetStuckCtx 把处理中超过 before 仍未完成的任务重置为待处理（进程崩溃兜底）
func (dao Dao) ResetStuckCtx(ctx context.Context, before int64) int64 {
	return dao.Update().
		Set("status", model.JobStatusPending).
		Where("status=?", model.JobStatusRunning).
		Where("started_at<?", before).
		ExecCtx(ctx)
}
