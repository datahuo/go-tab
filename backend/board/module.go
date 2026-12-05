package board

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/query"
)

var (
	ErrNotFound        = errors.New("看板或组件不存在")
	ErrInvalidManifest = errors.New("看板内容包契约无效")
)

type Module struct {
	service *Service
}

func NewModule(registry *Registry, queries *query.Service) (*Module, error) {
	service, err := NewService(registry, queries)
	if err != nil {
		return nil, err
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string      { return "board" }
func (m *Module) Service() *Service { return m.service }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	api.GET("/boards", requireIdentity, m.list)
	api.GET("/boards/:id", requireIdentity, m.get)
	api.POST("/boards/:id/widgets/:widget/execute", requireIdentity, m.execute)
	api.GET("/boards/:id/widgets/:widget/draft", requireIdentity, m.draft)
	return nil
}

func requireIdentity(c *gin.Context) {
	if _, ok := auth.Current(c); !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "unauthorized", "message": "请先登录"})
		return
	}
	c.Next()
}

func (m *Module) list(c *gin.Context) {
	identity, _ := auth.Current(c)
	items := make([]Manifest, 0)
	for _, manifest := range m.service.Manifests() {
		if identity.HasAny(manifest.RequiredPermission) {
			items = append(items, manifest)
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) get(c *gin.Context) {
	identity, _ := auth.Current(c)
	manifest, err := m.service.Manifest(c.Param("id"))
	if err != nil || !identity.HasAny(manifest.RequiredPermission) {
		writeError(c, ErrNotFound)
		return
	}
	c.JSON(http.StatusOK, manifest)
}

func (m *Module) execute(c *gin.Context) {
	identity, _ := auth.Current(c)
	var request ExecuteRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, &ValidationError{Message: "请求 JSON 无效"})
		return
	}
	if len(request.Params) > 100 {
		writeError(c, &ValidationError{Message: "看板参数不能超过 100 个"})
		return
	}
	resolved, err := m.service.ResolveWidget(c.Param("id"), c.Param("widget"), request.Params)
	if err != nil {
		writeError(c, err)
		return
	}
	manifest, err := m.service.Manifest(resolved.BoardID)
	if err != nil || !identity.HasAny(manifest.RequiredPermission) {
		writeError(c, ErrNotFound)
		return
	}
	if !identity.Allowed("query.execute", "query", resolved.QueryID) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "没有执行该看板查询的权限"})
		return
	}
	result, err := m.service.Execute(c.Request.Context(), resolved.BoardID, resolved.Widget.ID, request.Params)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// draft 只向同时具有看板读取与绑定查询执行权限的身份返回一次性工作台草稿。
func (m *Module) draft(c *gin.Context) {
	identity, _ := auth.Current(c)
	resolved, err := m.service.ResolveWidget(c.Param("id"), c.Param("widget"), nil)
	if err != nil {
		writeError(c, err)
		return
	}
	manifest, err := m.service.Manifest(resolved.BoardID)
	if err != nil || !identity.HasAny(manifest.RequiredPermission) {
		writeError(c, ErrNotFound)
		return
	}
	if !identity.Allowed("query.execute", "query", resolved.QueryID) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "没有执行该看板查询的权限"})
		return
	}
	definition, err := m.service.queries.Get(resolved.QueryID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"title": resolved.Widget.Title, "sql": definition.SQL,
		"data_source_id": definition.DataSourceID, "params": resolved.Params, "query_id": definition.ID})
}

type ExecuteRequest struct {
	Params map[string]any `json:"params"`
}

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func writeError(c *gin.Context, err error) {
	var validation *ValidationError
	switch {
	case errors.As(err, &validation):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": err.Error()})
	case errors.Is(err, ErrNotFound), errors.Is(err, query.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "看板、组件或绑定查询不存在"})
	case errors.As(err, new(*query.ValidationError)):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": err.Error()})
	case errors.Is(err, query.ErrConnectionFailed):
		c.JSON(http.StatusBadGateway, gin.H{"code": "connection_failed", "message": "看板查询数据源连接失败"})
	default:
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "服务暂时无法完成该操作"})
	}
}

// 确保 Module 满足产品模块契约。
var _ interface {
	Name() string
	RegisterRoutes(*gin.Engine) error
} = (*Module)(nil)
