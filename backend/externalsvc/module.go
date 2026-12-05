package externalsvc

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
)

// Module 注册外部服务的只读发现与健康检查路由。
type Module struct{ service *Service }

// NewModule 创建外部服务模块；service 为 nil 时拒绝。
func NewModule(service *Service) (*Module, error) {
	if service == nil {
		return nil, errors.New("外部服务未初始化")
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string { return "external-services" }

// RegisterRoutes 注册路由；全部要求 ops.manage 权限。
// 未配置任何外部服务时路由仍注册但返回空清单，不改变其他模块行为。
func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api/external-services", auth.Require("ops.manage", ""))
	api.GET("", m.list)
	api.GET("/:name/health", m.health)
	return nil
}

func (m *Module) list(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": m.service.Services()})
}

func (m *Module) health(c *gin.Context) {
	result, err := m.service.Health(c.Param("name"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func writeError(c *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	message := "服务内部错误"
	if errors.Is(err, ErrServiceNotFound) {
		status, code = http.StatusNotFound, "not_found"
		message = err.Error()
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}
