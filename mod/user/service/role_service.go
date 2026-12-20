package service

import (
	"strings"
	"time"

	"github.com/mizuki1412/go-frame/mod/user/dao/privilegedao"
	"github.com/mizuki1412/go-frame/mod/user/dao/roledao"
	"github.com/mizuki1412/go-frame/mod/user/dao/userdao"
	"github.com/mizuki1412/go-frame/mod/user/dao/userroledao"
	"github.com/mizuki1412/go-frame/mod/user/model"
	"github.com/mizuki1412/go-frame/pkg/class"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

func ListAllPrivileges() []*model.PrivilegeConstant {
	dao := privilegedao.New(privilegedao.OptsNone)
	return dao.ListPrivileges()
}

// knownPrivileges 系统登记的全部权限码：代码常量（model 接口码）∪ 码表 sys_privilege_constant。
// 码表以这些常量做种子，存量库未重跑 bootstrap 时由并集兜底。
func knownPrivileges() map[string]bool {
	m := map[string]bool{
		model.PermUserAdmin: true, model.PermUserSession: true, model.PermRoleManage: true,
		model.PermDeptManage: true, model.PermCommonFile: true,
	}
	for _, c := range ListAllPrivileges() {
		if c != nil && strings.TrimSpace(c.Id) != "" {
			m[c.Id] = true
		}
	}
	return m
}

// checkPrivileges 角色权限码白名单：只接受系统已登记的权限码。
// 通配 * / menu:* 只属于内置超管角色（id=0，不可修改），不允许经角色管理接口写进任何角色——
// 否则持有 role:manage 的账号可以凭空造出一个全权限角色再挂给自己。
func checkPrivileges(codes []string) {
	if len(codes) == 0 {
		return
	}
	known := knownPrivileges()
	for _, p := range codes {
		if !known[p] {
			panic(exception.New("非法权限码：" + p))
		}
	}
}

type CreateRoleParams struct {
	Name           string          `validate:"required"`
	PrivilegesJson class.ArrString `validate:"required" default:"[]" comment:"[a,b,c]"`
	Extend         class.MapString
}

func CreateRole(params CreateRoleParams) {
	checkPrivileges(params.PrivilegesJson.Array)
	role := &model.Role{}
	role.Name.Set(params.Name)
	role.Privileges = params.PrivilegesJson
	role.CreateDt.Set(time.Now())
	role.Extend.Set(params.Extend)
	rdao := roledao.New(roledao.OptsDefault)
	rdao.InsertObj(role)
}

type UpdateRoleParams struct {
	Id             int64 `validate:"required"`
	Name           class.String
	PrivilegesJson class.ArrString `comment:"数组json字符串：[a,b,c]"`
	Extend         class.MapString
}

func UpdateRole(params UpdateRoleParams) {
	// 内置超管角色（id=0）整体不可修改：通配权限码 * 与角色名都是系统不变量，
	// 不能只靠前端置灰（任何持有 role:manage 的账号都能直接调接口）
	if params.Id == model.RoleIdSuperAdmin {
		panic(exception.New("内置超级管理员角色不可修改"))
	}
	dao := roledao.New(roledao.OptsDefault)
	role := dao.SelectOneById(params.Id)
	if role == nil {
		panic(exception.New("角色不存在"))
	}
	if params.Name.Valid {
		// 内置角色（immutable）名称锁定；权限码仍可由管理员调整
		if role.Immutable.Bool && strings.TrimSpace(params.Name.String) != role.Name.String {
			panic(exception.New("内置角色不可改名"))
		}
		role.Name.Set(params.Name.String)
	}
	if params.PrivilegesJson.Valid {
		checkPrivileges(params.PrivilegesJson.Array)
		role.Privileges = params.PrivilegesJson
	}
	if params.Extend.IsValid() {
		role.Extend.PutAll(params.Extend.Map)
	}
	role.UpdateDt.Set(time.Now())
	dao.UpdateObj(role)
	// 权限码变了，该角色下所有用户的鉴权结果都要立即跟着变
	InvalidateRolePrincipals(role.Id)
}

type DeleteRoleParams struct {
	Id int64 `validate:"required"`
}

// DeleteRole 角色占用检查经 sys_user_role 中间表计数，避免拉取全量用户列表。
func DeleteRole(id int64) {
	dao := roledao.New(roledao.OptsNone)
	role := dao.SelectOneById(id)
	if role == nil {
		panic(exception.New("角色不存在"))
	}
	if role.Immutable.Bool {
		panic(exception.New("该角色不可删除"))
	}
	if userroledao.New(userroledao.OptsNone).CountByRoleId(id) > 0 {
		panic(exception.New("角色下还有用户,不能删除"))
	}
	dao.DeleteById(role.Id)
}

// ListRoles B14: 用 model.EnsurePrivileges 替代 controller 中的循环修补。
func ListRoles() []*model.Role {
	dao := roledao.New(roledao.OptsDefault)
	roles := dao.List()
	for _, r := range roles {
		r.EnsurePrivileges() // B14
	}
	return roles
}

type ListRolesWithUserParams struct {
	RoleId int64 `validate:"required"`
}

// ListRolesWithUser B12: 修复 bug — 原代码循环中每个 role 都查 params.RoleId 的用户，
// 应改为查当前 r.Id 的用户。
func ListRolesWithUser(params ListRolesWithUserParams) []*model.Role {
	dao := roledao.New(roledao.OptsDefault)
	list := dao.List()
	udao := userdao.New(userdao.OptsDefault)
	for _, r := range list {
		r.EnsurePrivileges()
		users, _ := udao.List(userdao.ListParam{Roles: []int64{r.Id}}) // B12: r.Id 而非 params.RoleId
		r.Extend.PutAll(map[string]any{
			"users": users,
		})
	}
	return list
}
