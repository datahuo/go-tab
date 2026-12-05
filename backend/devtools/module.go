package devtools

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
)

// Module 注册开发者工具只读诊断路由。
type Module struct{ service *Service }

// NewModule 创建开发者工具模块；service 为 nil 时拒绝。
func NewModule(service *Service) (*Module, error) {
	if service == nil {
		return nil, errors.New("开发者工具服务未初始化")
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string { return "devtools" }

// RegisterRoutes 注册只读诊断路由；全部要求 ops.manage 权限。
func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api/devtools", auth.Require("ops.manage", ""))
	api.GET("/runtime", m.runtime)
	api.GET("/schema/tables", m.tables)
	api.GET("/schema/tables/:table/columns", m.columns)
	return nil
}

func (m *Module) runtime(c *gin.Context) {
	c.JSON(http.StatusOK, m.service.Runtime())
}

func (m *Module) tables(c *gin.Context) {
	items, err := m.service.Tables()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) columns(c *gin.Context) {
	items, err := m.service.Columns(c.Param("table"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func writeError(c *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, ErrInvalidTable):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, ErrTableNotFound):
		status, code = http.StatusNotFound, "not_found"
	}
	message := "服务内部错误"
	if status != http.StatusInternalServerError {
		message = err.Error()
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}
