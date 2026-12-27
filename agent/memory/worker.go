package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/mizuki1412/go-frame/agent/memory/dao/jobdao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/memorydao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/messagedao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/sessiondao"
	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/agent/tools"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
)

const (
	maxJobRetries  = 3
	jobStuckSecond = 600
)

// RunWorker 后台记忆 worker：阻塞循环，直到 ctx 取消。
// 职责：关闭空闲会话并投递最后一次抽取、抢占并处理抽取任务、补同步待向量化记忆。
// 多实例部署时靠任务表条件更新抢占，不会重复处理同一个任务。
func RunWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Duration(DefaultPolicy().WorkerIntervalSeconds) * time.Second
	}
	logkit.Info("ai memory worker started", "interval", interval.String())
	ProcessOnce(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logkit.Info("ai memory worker stopped")
			return
		case <-ticker.C:
			ProcessOnce(ctx)
		}
	}
}

// ProcessOnce 执行一轮 worker 任务（供 RunWorker 与命令行/测试调用；各步骤失败互不影响）
func ProcessOnce(ctx context.Context) {
	if !enabled() {
		return
	}
	p := DefaultPolicy()
	safeRun("worker_idle_close", func() { closeIdleSessions(ctx, p) })
	safeRun("worker_reset_stuck", func() { jobdao.New().ResetStuckCtx(ctx, nowUnix()-jobStuckSecond) })
	safeRun("worker_jobs", func() { processJobs(ctx) })
	safeRun("worker_embed", func() { syncPendingVectors(ctx, p) })
}

// closeIdleSessions 关闭空闲超时的会话，并为其投递最后一次抽取任务
func closeIdleSessions(ctx context.Context, p Policy) {
	now := nowUnix()
	cutoff := now - int64(p.IdleCloseMinutes)*60
	sdao := sessiondao.New()
	list := sdao.ListIdleCtx(ctx, cutoff, 20)
	md := messagedao.New()
	for _, s := range list {
		sdao.Update().SetMap(map[string]any{
			"status": model.SessionStatusClosed,
		}).Where("id=?", s.Id).Where("status=?", model.SessionStatusActive).ExecCtx(ctx)
		after := s.SummaryMsgId.Int64
		to := md.MaxExtractableIdCtx(ctx, s.Id, after)
		if to > after {
			enqueueExtract(ctx, s, after, to)
		}
	}
}

// processJobs 抢占并处理待抽取任务
func processJobs(ctx context.Context) {
	jdao := jobdao.New()
	jobs := jdao.ListPendingCtx(ctx, 5)
	for _, j := range jobs {
		if jdao.ClaimCtx(ctx, j.Id, nowUnix()) != 1 {
			continue
		}
		err := runJob(ctx, j)
		if err == nil {
			jdao.MarkDoneCtx(ctx, j.Id, nowUnix())
			continue
		}
		attempts := j.RetryCount.Int32 + 1 // Claim 已在库里 +1，内存中的 j 仍是旧值
		msg := truncateRunes(err.Error(), 400)
		if attempts >= maxJobRetries {
			jdao.MarkFailedCtx(ctx, j.Id, nowUnix(), msg)
		} else {
			jdao.MarkPendingCtx(ctx, j.Id, msg)
		}
		logkit.Error("ai memory job failed", "job", j.Id, "attempts", attempts, "err", msg)
	}
}

func runJob(ctx context.Context, job *model.AiMemoryJob) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	switch job.Type.String {
	case model.JobTypeExtract:
		return processExtractJob(ctx, job)
	}
	return nil
}

// syncMemoryVectors 对指定记忆做「embedding + Qdrant upsert」，失败标记 embed_status=2 由 worker 重试
func syncMemoryVectors(ctx context.Context, ids []int64) {
	if len(ids) == 0 || !vectorConfigured() {
		return
	}
	store := newVectorStore()
	if err := store.ensure(ctx); err != nil {
		logkit.Error("ai memory vector ensure failed", "err", err.Error())
		return
	}
	modelName := configkit.GetString(tools.EmbeddingModel)
	for _, m := range memorydao.New().ListByIdsCtx(ctx, ids) {
		if !m.IsActive() || m.EmbedStatus.Int32 == model.EmbedStatusSynced {
			continue
		}
		syncOneMemory(ctx, store, m, modelName)
	}
}

// syncPendingVectors 处理待向量化 / 失败待重试的记忆
func syncPendingVectors(ctx context.Context, p Policy) {
	if !vectorConfigured() {
		return
	}
	now := nowUnix()
	rows := memorydao.New().ListPendingEmbedCtx(ctx, now-int64(p.EmbedStaleSeconds), 20)
	if len(rows) == 0 {
		return
	}
	store := newVectorStore()
	if err := store.ensure(ctx); err != nil {
		logkit.Error("ai memory vector ensure failed", "err", err.Error())
		return
	}
	modelName := configkit.GetString(tools.EmbeddingModel)
	for _, m := range rows {
		if !syncOneMemory(ctx, store, m, modelName) {
			break // 连续失败通常是模型/向量服务不可用，本轮不再刷
		}
	}
}

func syncOneMemory(ctx context.Context, store *vectorStore, m *model.AiMemory, modelName string) bool {
	now := nowUnix()
	mdao := memorydao.New()
	vec, err := embedText(ctx, m.Content.String)
	if err != nil {
		mdao.SetEmbedStatusCtx(ctx, m.Id, model.EmbedStatusFailed, "", now)
		logkit.Error("ai memory embed failed", "id", m.Id, "err", err.Error())
		return false
	}
	if err := store.upsert(ctx, m, vec); err != nil {
		mdao.SetEmbedStatusCtx(ctx, m.Id, model.EmbedStatusFailed, modelName, now)
		logkit.Error("ai memory vector upsert failed", "id", m.Id, "err", err.Error())
		return false
	}
	mdao.SetEmbedStatusCtx(ctx, m.Id, model.EmbedStatusSynced, modelName, now)
	return true
}

// deleteVectors 删除 Qdrant 中对应记忆点（尽力而为；召回时会回查 MySQL 状态兜底）
func deleteVectors(ctx context.Context, ids []int64) {
	if len(ids) == 0 || !vectorConfigured() {
		return
	}
	if err := newVectorStore().delete(ctx, ids); err != nil {
		logkit.Error("ai memory vector delete failed", "ids", len(ids), "err", err.Error())
	}
}
