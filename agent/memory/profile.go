package memory

import (
	"context"
	"sort"
	"strings"

	"github.com/mizuki1412/go-frame/agent/memory/dao/interestdao"
	"github.com/mizuki1412/go-frame/agent/memory/dao/memorydao"
	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

const profileSourceMemory = "memory"

type interestTag struct {
	Tag   string
	Score float64
}

// aggregateInterest 从有效记忆的关键词聚合兴趣标签（L3 画像，与 L2 记忆分开存取）。
// 偏好类记忆（回答风格）不计入兴趣；分值 = Σ importance/5 × 时间衰减。
func aggregateInterest(rows []*model.AiMemory, p Policy, now int64, topN int) []interestTag {
	scores := map[string]float64{}
	display := map[string]string{}
	for _, m := range rows {
		if m == nil || !m.IsActive() || m.Kind.String == model.KindPreference {
			continue
		}
		decay := decayOf(m, p, now)
		imp := m.Importance.Int32
		if imp < 1 {
			imp = 1
		}
		if imp > 5 {
			imp = 5
		}
		w := float64(imp) / 5.0 * decay
		for _, kw := range parseKeywords(m.KeywordsJson.String) {
			key := strings.ToLower(strings.TrimSpace(kw))
			if key == "" {
				continue
			}
			scores[key] += w
			if _, ok := display[key]; !ok {
				display[key] = kw
			}
		}
	}
	list := make([]interestTag, 0, len(scores))
	for key, sc := range scores {
		list = append(list, interestTag{Tag: display[key], Score: sc})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Score == list[j].Score {
			return list[i].Tag < list[j].Tag
		}
		return list[i].Score > list[j].Score
	})
	if topN > 0 && len(list) > topN {
		list = list[:topN]
	}
	return list
}

// RebuildProfile 重建某归属的兴趣画像（全量重算 memory 来源的标签；失败不影响主链路）
func RebuildProfile(ctx context.Context, sc Scope) {
	sc = sc.Normalize()
	if sc.OwnerID == "" {
		return
	}
	p := DefaultPolicy()
	now := nowUnix()
	rows := memorydao.New().ListActiveCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, 500)
	tags := aggregateInterest(rows, p, now, 50)
	sqlkit.TxArea(func(ds *sqlkit.DataSource) {
		idao := interestdao.New(ds)
		idao.DeleteByOwnerSourceCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, profileSourceMemory)
		for _, t := range tags {
			rec := &model.AiUserInterest{}
			rec.Namespace.Set(sc.Namespace)
			rec.OwnerType.Set(sc.OwnerType)
			rec.OwnerId.Set(sc.OwnerID)
			rec.TagType.Set("topic")
			rec.TagValue.Set(t.Tag)
			rec.Score.Set(t.Score)
			rec.Source.Set(profileSourceMemory)
			rec.UpdatedAt.Set(now)
			idao.InsertObjCtx(ctx, rec)
		}
	})
}

// GetProfile 读取某归属的兴趣画像（按得分倒序）
func GetProfile(ctx context.Context, sc Scope, limit int) []*model.AiUserInterest {
	sc = sc.Normalize()
	if sc.OwnerID == "" {
		return nil
	}
	if limit <= 0 {
		limit = 20
	}
	return interestdao.New().ListTopCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, limit)
}

// archiveExcess 有效记忆数超过上限时，按「重要度低、更新时间老」的顺序归档（时间失效）
func archiveExcess(ctx context.Context, sc Scope, p Policy) {
	maxN := p.MaxActivePerUser
	if maxN <= 0 || sc.OwnerID == "" {
		return
	}
	md := memorydao.New()
	cnt := md.CountActiveCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID)
	if cnt <= int64(maxN) {
		return
	}
	excess := int(cnt) - maxN
	if excess > 200 {
		excess = 200
	}
	rows := md.ListActiveLowCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, excess)
	now := nowUnix()
	stale := make([]int64, 0, len(rows))
	for _, m := range rows {
		if md.SupersedeCtx(ctx, m.Id, now, 0) > 0 {
			stale = append(stale, m.Id)
		}
	}
	safeRun("archive_vectors", func() { deleteVectors(ctx, stale) })
}

// ListMemories 查看某归属的有效记忆（分页）
func ListMemories(ctx context.Context, sc Scope, scope, scene, sceneID string, page, size int) ([]*model.AiMemory, uint64) {
	sc = sc.Normalize()
	if sc.OwnerID == "" {
		return nil, 0
	}
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 50 {
		size = 50
	}
	return memorydao.New().ListActivePageCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID,
		strings.TrimSpace(scope), strings.TrimSpace(scene), strings.TrimSpace(sceneID), sqlkitPage(page, size))
}

// DeleteMemory 删除单条记忆（时间失效 + 删除向量 + 重建画像）；返回是否实际删除
func DeleteMemory(ctx context.Context, sc Scope, id int64) bool {
	sc = sc.Normalize()
	m := memorydao.New().GetByIdCtx(ctx, id)
	if !sameOwner(m, sc) || !m.IsActive() {
		return false
	}
	now := nowUnix()
	if memorydao.New().SupersedeCtx(ctx, id, now, 0) == 0 {
		return false
	}
	safeRun("delete_memory_vector", func() { deleteVectors(ctx, []int64{id}) })
	safeRun("delete_memory_profile", func() { RebuildProfile(ctx, sc) })
	return true
}

// ClearMemories 清空某归属的全部有效记忆；返回失效条数
func ClearMemories(ctx context.Context, sc Scope) int {
	sc = sc.Normalize()
	if sc.OwnerID == "" {
		return 0
	}
	ids := memorydao.New().SupersedeAllCtx(ctx, sc.Namespace, sc.OwnerType, sc.OwnerID, nowUnix())
	if len(ids) > 0 {
		safeRun("clear_memories_vectors", func() { deleteVectors(ctx, ids) })
	}
	safeRun("clear_memories_profile", func() { RebuildProfile(ctx, sc) })
	return len(ids)
}
