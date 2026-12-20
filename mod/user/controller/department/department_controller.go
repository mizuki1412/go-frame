package department

import (
	"github.com/mizuki1412/go-frame/mod/user/model"
	"github.com/mizuki1412/go-frame/mod/user/service"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/middleware"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/openapi"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
)

func Init(router *router.Router) {
	tag := "department:用户模块-部门管理"
	// 部门是数据范围的唯一依据，部门管理必须收敛到 department:manage 权限之下
	r := router.Group("/department").Use(middleware.AuthPerm(model.PermDeptManage))
	r.Post("/create", CreateDepartment).Api(openapi.Tag(tag), openapi.Summary("部门新增"), openapi.ReqBody(createParams{}))
	r.Post("/update", UpdateDepartment).Api(openapi.Tag(tag), openapi.Summary("部门修改"), openapi.ReqBody(updateParams{}))
	r.Post("/del", DeleteDepartment).Api(openapi.Tag(tag), openapi.Summary("部门删除"), openapi.ReqParam(delParams{}))
	r.Post("/list", ListDepartments).Api(openapi.Tag(tag), openapi.Summary("部门列表"), openapi.Response([]*model.Department{}))
}

type createParams = service.CreateDepartmentParams

func CreateDepartment(ctx *context.Context) {
	params := createParams{}
	ctx.BindForm(&params)
	service.CreateDepartment(params)
	ctx.JsonSuccess()
}

type updateParams = service.UpdateDepartmentParams

func UpdateDepartment(ctx *context.Context) {
	params := updateParams{}
	ctx.BindForm(&params)
	service.UpdateDepartment(params)
	ctx.JsonSuccess()
}

type delParams = service.DeleteDepartmentParams

func DeleteDepartment(ctx *context.Context) {
	params := delParams{}
	ctx.BindForm(&params)
	service.DeleteDepartment(params.Id)
	ctx.JsonSuccess()
}

func ListDepartments(ctx *context.Context) {
	ctx.JsonSuccess(service.ListDepartments())
}
