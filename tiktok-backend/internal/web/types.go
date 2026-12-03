package web

import "github.com/gin-gonic/gin"

// RouteRegistrar 所有业务 Handler 都实现这个接口
type RouteRegistrar interface {
	RegisterRoutes(groups *RouteGroups)
}

// RouteGroups 将不同鉴权级别的路由组统一打包，避免每个 Handler 重复建 /api/v1
type RouteGroups struct {
	Public   *gin.RouterGroup // 完全公开（无需 Token）
	Optional *gin.RouterGroup // 弱鉴权（游客可访问，登录态解析 user_id）
	Required *gin.RouterGroup // 强鉴权（必须登录，否则拦截返回 40101）
	Internal *gin.RouterGroup // 例如内部服务调用或 Webhook
}

// InitRouter 统一组装全局中间件与所有业务路由。
func InitRouter(r *gin.Engine, optAuth, reqAuth gin.HandlerFunc, handlers ...RouteRegistrar) {
	// 1. 创建 /api/v1 根分组
	v1 := r.Group("/api/v1")

	// 2. 按鉴权级别拆分路由组
	groups := &RouteGroups{
		Public:   v1.Group(""),
		Optional: v1.Group("", optAuth),
		Required: v1.Group("", reqAuth),
	}

	// 3. 挂载所有业务模块路由
	for _, h := range handlers {
		h.RegisterRoutes(groups)
	}
}
