package catalog

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/datasource"
)

type Module struct{ service *Service }

func NewModule(options ServiceOptions) (*Module, error) {
	service, err := NewService(options)
	if err != nil {
		return nil, err
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string { return "catalog" }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	api.GET("/catalogs/tree", auth.RequireAny("catalog.read"), m.tree)
	api.GET("/catalogs/tables", auth.RequireAny("catalog.read"), m.tables)
	api.GET("/catalogs/objects", auth.RequireAny("catalog.read"), m.object)
	return nil
}

func (m *Module) tree(c *gin.Context) {
	sourceID, ok := sourceID(c)
	if !ok || !allowed(c, sourceID) {
		return
	}
	result, err := m.service.Tree(c.Request.Context(), sourceID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (m *Module) tables(c *gin.Context) {
	sourceID, ok := sourceID(c)
	if !ok || !allowed(c, sourceID) {
		return
	}
	items, err := m.service.Tables(c.Request.Context(), sourceID, c.Query("schema"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data_source_id": sourceID, "schema": c.Query("schema"), "items": items})
}

func (m *Module) object(c *gin.Context) {
	sourceID, ok := sourceID(c)
	if !ok || !allowed(c, sourceID) {
		return
	}
	result, err := m.service.Object(c.Request.Context(), sourceID, c.Query("schema"), c.Query("object"), c.Query("type"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func sourceID(c *gin.Context) (uint, bool) {
	value, err := strconv.ParseUint(c.Query("data_source_id"), 10, 64)
	if err != nil || value == 0 || value > uint64(^uint(0)>>1) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": "数据源 ID 无效"})
		return 0, false
	}
	return uint(value), true
}

func allowed(c *gin.Context, sourceID uint) bool {
	identity, ok := auth.Current(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"code": "unauthorized", "message": "请先登录"})
		return false
	}
	if !identity.Allowed("catalog.read", "datasource", sourceID) {
		c.JSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "没有读取该数据源目录的权限"})
		return false
	}
	return true
}

func writeError(c *gin.Context, err error) {
	var validation *datasource.ValidationError
	switch {
	case errors.As(err, &validation):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": err.Error()})
	case errors.Is(err, ErrNotFound), errors.Is(err, datasource.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "目录对象或数据源不存在"})
	case errors.Is(err, ErrTooLarge), errors.Is(err, datasource.ErrCatalogTooLarge):
		c.JSON(http.StatusBadRequest, gin.H{"code": "catalog_too_large", "message": err.Error()})
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{"code": "catalog_timeout", "message": "读取数据目录超时"})
	case errors.Is(err, datasource.ErrConnectionFailed):
		c.JSON(http.StatusBadGateway, gin.H{"code": "connection_failed", "message": "数据源连接失败，请检查连接配置"})
	default:
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "服务暂时无法读取数据目录"})
	}
}
