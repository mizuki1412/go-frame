// Package memorydao ai_memory 表的数据访问。
package memorydao

import (
	"context"

	"github.com/Masterminds/squirrel"
	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

// Dao 记忆条目（ai_memory 表）；「有效」口径：status=1 且 valid_to=0
type Dao struct {
	sqlkit.Dao[model.AiMemory]
}

func New(ds ...*sqlkit.DataSource) Dao {
	return Dao{sqlkit.New[model.AiMemory](ds...)}
}

func (dao Dao) active(q sqlkit.SelectDao[model.AiMemory]) sqlkit.SelectDao[model.AiMemory] {
	return q.Where("status=?", model.MemoryStatusActive).Where("valid_to=?", 0)
}

// GetByIdCtx 按主键取（不过滤状态）
func (dao Dao) GetByIdCtx(ctx context.Context, id int64) *model.AiMemory {
	if id <= 0 {
		return nil
	}
	return dao.SelectOneByIdCtx(ctx, id)
}

// ListByIdsCtx 按 id 集合取
func (dao Dao) ListByIdsCtx(ctx context.Context, ids []int64) []*model.AiMemory {
	if len(ids) == 0 {
		return nil
	}
	return dao.Select().WhereUnnestIn("id", ids).ListCtx(ctx)
}

// ListActiveCtx 某归属全部有效记忆（按更新时间倒序）
func (dao Dao) ListActiveCtx(ctx context.Context, namespace, ownerType, ownerID string, limit int) []*model.AiMemory {
	if limit <= 0 {
		return nil
	}
	return dao.active(dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID)).
		OrderByDesc("updated_at").OrderByDesc("id").
		Limit(uint64(limit)).ListCtx(ctx)
}

// ListActiveByScopeCtx 按作用域取有效记忆；scene / sceneID / kind 为空时不过滤
func (dao Dao) ListActiveByScopeCtx(ctx context.Context, namespace, ownerType, ownerID, scope, scene, sceneID, kind string, limit int) []*model.AiMemory {
	if limit <= 0 {
		return nil
	}
	q := dao.active(dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID))
	if scope != "" {
		q = q.Where("scope=?", scope)
	}
	if scene != "" {
		q = q.Where("scene=?", scene)
	}
	if sceneID != "" {
		q = q.Where("scene_id=?", sceneID)
	}
	if kind != "" {
		q = q.Where("kind=?", kind)
	}
	return q.OrderByDesc("importance").OrderByDesc("updated_at").OrderByDesc("id").
		Limit(uint64(limit)).ListCtx(ctx)
}

// FindActiveByHashCtx 按正文指纹找同归属的有效记忆（ADD 去重兜底）
func (dao Dao) FindActiveByHashCtx(ctx context.Context, namespace, ownerType, ownerID, hash string) *model.AiMemory {
	if hash == "" {
		return nil
	}
	return dao.active(dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID).
		Where("content_hash=?", hash)).OneCtx(ctx)
}

// ListActivePageCtx 某归属有效记忆分页（管理/用户查看用）
func (dao Dao) ListActivePageCtx(ctx context.Context, namespace, ownerType, ownerID, scope, scene, sceneID string, page sqlkit.Page) ([]*model.AiMemory, uint64) {
	q := dao.active(dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID))
	if scope != "" {
		q = q.Where("scope=?", scope)
	}
	if scene != "" {
		q = q.Where("scene=?", scene)
	}
	if sceneID != "" {
		q = q.Where("scene_id=?", sceneID)
	}
	return q.OrderByDesc("updated_at").OrderByDesc("id").PageCtx(ctx, page)
}

// ListActiveLowCtx 有效记忆按「重要度升序、更新时间升序」取（超上限归档时用）
func (dao Dao) ListActiveLowCtx(ctx context.Context, namespace, ownerType, ownerID string, limit int) []*model.AiMemory {
	if limit <= 0 {
		return nil
	}
	return dao.active(dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID)).
		OrderBy("importance").OrderBy("updated_at").OrderBy("id").
		Limit(uint64(limit)).ListCtx(ctx)
}

// CountActiveCtx 有效记忆数
func (dao Dao) CountActiveCtx(ctx context.Context, namespace, ownerType, ownerID string) int64 {
	return dao.active(dao.Select().
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID)).CountCtx(ctx)
}

// ListPendingEmbedCtx 待向量化/需重试同步的记忆（失败的在 staleBefore 之前更新的才重试，避免死循环刷接口）
func (dao Dao) ListPendingEmbedCtx(ctx context.Context, staleBefore int64, limit int) []*model.AiMemory {
	if limit <= 0 {
		return nil
	}
	return dao.active(dao.Select()).
		Where("(embed_status=? OR (embed_status=? AND updated_at<=?))",
			model.EmbedStatusPending, model.EmbedStatusFailed, staleBefore).
		OrderBy("id").
		Limit(uint64(limit)).ListCtx(ctx)
}

// SupersedeCtx 使记忆失效（时间有效性：不物理删除，写 valid_to 与 superseded_by）
func (dao Dao) SupersedeCtx(ctx context.Context, id, now, supersededBy int64) int64 {
	if id <= 0 {
		return 0
	}
	sets := map[string]any{
		"status":     model.MemoryStatusInactive,
		"valid_to":   now,
		"updated_at": now,
	}
	if supersededBy > 0 {
		sets["superseded_by"] = supersededBy
	}
	return dao.Update().SetMap(sets).
		Where("id=?", id).
		Where("status=?", model.MemoryStatusActive).
		Where("valid_to=?", 0).
		ExecCtx(ctx)
}

// SupersedeAllCtx 使某归属全部有效记忆失效，返回被失效的 id（供删除向量）
func (dao Dao) SupersedeAllCtx(ctx context.Context, namespace, ownerType, ownerID string, now int64) []int64 {
	rows := dao.active(dao.Select("id").
		Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID)).ListMapCtx(ctx)
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, toInt64(r["id"]))
	}
	if len(ids) == 0 {
		return ids
	}
	dao.Update().SetMap(map[string]any{
		"status":     model.MemoryStatusInactive,
		"valid_to":   now,
		"updated_at": now,
	}).Where("namespace=?", namespace).
		Where("owner_type=?", ownerType).
		Where("owner_id=?", ownerID).
		Where("status=?", model.MemoryStatusActive).
		Where("valid_to=?", 0).
		ExecCtx(ctx)
	return ids
}

// SupersedeBySessionCtx 使某会话产出的全部有效记忆失效，返回被失效的 id
func (dao Dao) SupersedeBySessionCtx(ctx context.Context, sessionID, now int64) []int64 {
	rows := dao.active(dao.Select("id").Where("source_session_id=?", sessionID)).ListMapCtx(ctx)
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, toInt64(r["id"]))
	}
	if len(ids) == 0 {
		return ids
	}
	dao.Update().SetMap(map[string]any{
		"status":     model.MemoryStatusInactive,
		"valid_to":   now,
		"updated_at": now,
	}).Where("source_session_id=?", sessionID).
		Where("status=?", model.MemoryStatusActive).
		Where("valid_to=?", 0).
		ExecCtx(ctx)
	return ids
}

// TouchAccessCtx 批量累加召回次数与最近召回时间（逐条更新，条数很少）
func (dao Dao) TouchAccessCtx(ctx context.Context, ids []int64, now int64) {
	for _, id := range ids {
		dao.Update().
			Set("access_count", squirrel.Expr("access_count + 1")).
			Set("last_access_at", now).
			Where("id=?", id).
			ExecCtx(ctx)
	}
}

// SetEmbedStatusCtx 更新向量同步状态
func (dao Dao) SetEmbedStatusCtx(ctx context.Context, id int64, status int32, modelName string, now int64) {
	sets := map[string]any{
		"embed_status": status,
		"updated_at":   now,
	}
	if modelName != "" {
		sets["embed_model"] = modelName
	}
	dao.Update().SetMap(sets).Where("id=?", id).ExecCtx(ctx)
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case []byte:
		var i int64
		for _, b := range n {
			if b < '0' || b > '9' {
				break
			}
			i = i*10 + int64(b-'0')
		}
		return i
	case string:
		var i int64
		for _, c := range n {
			if c < '0' || c > '9' {
				break
			}
			i = i*10 + int64(c-'0')
		}
		return i
	default:
		return 0
	}
}
