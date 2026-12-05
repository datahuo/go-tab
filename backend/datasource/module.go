// Package datasource 提供数据源管理模块。
package datasource

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"gorm.io/gorm"
)

type Module struct {
	service *Service
}

func NewModule(db *gorm.DB, options ServiceOptions) (*Module, error) {
	service, err := NewService(db, options)
	if err != nil {
		return nil, err
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string { return "datasource" }

func (m *Module) Service() *Service { return m.service }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	api.GET("/data-source-drivers", auth.RequireAny("datasource.read"), m.listDrivers)
	api.GET("/data-sources", auth.RequireAny("datasource.read"), m.listDataSources)
	api.POST("/data-sources", auth.Require("datasource.write", ""), m.createDataSource)
	api.GET("/data-sources/:id", auth.Require("datasource.read", "datasource"), m.getDataSource)
	api.PUT("/data-sources/:id", auth.Require("datasource.write", "datasource"), m.updateDataSource)
	api.DELETE("/data-sources/:id", auth.Require("datasource.write", "datasource"), m.deleteDataSource)
	api.POST("/data-sources/:id/test", auth.Require("datasource.write", "datasource"), m.testDataSource)
	return nil
}

func (m *Module) listDrivers(c *gin.Context) {
	c.JSON(http.StatusOK, m.service.Drivers())
}

func (m *Module) listDataSources(c *gin.Context) {
	views, err := m.service.List(c.Query("driver"))
	if err != nil {
		writeError(c, err)
		return
	}
	identity, _ := auth.Current(c)
	filtered := make([]View, 0, len(views))
	for _, view := range views {
		if identity.Allowed("datasource.read", "datasource", view.ID) {
			filtered = append(filtered, view)
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": filtered})
}

func (m *Module) createDataSource(c *gin.Context) {
	var request WriteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, invalid("请求 JSON 无效"))
		return
	}
	view, err := m.service.Create(request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (m *Module) getDataSource(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	view, err := m.service.Get(id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (m *Module) updateDataSource(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request WriteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, invalid("请求 JSON 无效"))
		return
	}
	view, err := m.service.Update(id, request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (m *Module) deleteDataSource(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := m.service.Delete(id); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) testDataSource(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := m.service.Test(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func pathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || id > uint64(^uint(0)>>1) {
		writeError(c, invalid("数据源 ID 无效"))
		return 0, false
	}
	return uint(id), true
}

func writeError(c *gin.Context, err error) {
	var validation *ValidationError
	switch {
	case errors.As(err, &validation):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": err.Error()})
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "message": err.Error()})
	case errors.Is(err, ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"code": "conflict", "message": err.Error()})
	case errors.Is(err, ErrSourceInUse):
		c.JSON(http.StatusConflict, gin.H{"code": "conflict", "message": err.Error()})
	case errors.Is(err, ErrConnectionFailed):
		c.JSON(http.StatusBadGateway, gin.H{"code": "connection_failed", "message": "数据源连接失败，请检查连接配置"})
	default:
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "服务暂时无法完成该操作"})
	}
}
