// Package mount 提供按表格引擎隔离配置的数据挂载模块。
package mount

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"gorm.io/gorm"
)

// Module 把数据挂载服务装配到 Gin 路由。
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

func (m *Module) Name() string { return "mount" }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	api.GET("/mount-engines", auth.RequireAny("mount.read"), m.listEngines)
	api.GET("/mounts", auth.RequireAny("mount.read"), m.listMounts)
	api.POST("/mounts", auth.Require("mount.write", ""), m.createMount)
	api.GET("/mounts/:id", auth.Require("mount.read", "mount"), m.getMount)
	api.PUT("/mounts/:id", auth.Require("mount.write", "mount"), m.updateMount)
	api.DELETE("/mounts/:id", auth.Require("mount.write", "mount"), m.deleteMount)
	api.POST("/mounts/:id/query", auth.Require("mount.execute", "mount"), m.queryMount)
	return nil
}

func (m *Module) listEngines(c *gin.Context) {
	c.JSON(http.StatusOK, m.service.Engines())
}

func (m *Module) listMounts(c *gin.Context) {
	views, err := m.service.List(c.Query("engine"))
	if err != nil {
		writeError(c, err)
		return
	}
	identity, _ := auth.Current(c)
	filtered := make([]View, 0, len(views))
	for _, view := range views {
		if identity.Allowed("mount.read", "mount", view.ID) {
			filtered = append(filtered, view)
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": filtered})
}

func (m *Module) createMount(c *gin.Context) {
	var request WriteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, invalid("请求 JSON 无效：%v", err))
		return
	}
	view, err := m.service.Create(request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (m *Module) getMount(c *gin.Context) {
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

func (m *Module) updateMount(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request WriteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, invalid("请求 JSON 无效：%v", err))
		return
	}
	view, err := m.service.Update(id, request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (m *Module) deleteMount(c *gin.Context) {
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

func (m *Module) queryMount(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request QueryRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, invalid("请求 JSON 无效：%v", err))
		return
	}
	result, err := m.service.Query(id, request.Params)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(c, err)
			return
		}
		writeError(c, invalid("查询预览失败：%v", err))
		return
	}
	c.JSON(http.StatusOK, result)
}

func pathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || id > uint64(^uint(0)>>1) {
		writeError(c, invalid("挂载 ID 无效"))
		return 0, false
	}
	return uint(id), true
}

func writeError(c *gin.Context, err error) {
	var validation *ValidationError
	switch {
	case errors.As(err, &validation):
		c.JSON(http.StatusBadRequest, errorBody("invalid_request", err.Error()))
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, errorBody("not_found", err.Error()))
	case errors.Is(err, ErrConflict):
		c.JSON(http.StatusConflict, errorBody("conflict", err.Error()))
	default:
		c.Error(err)
		c.JSON(http.StatusInternalServerError, errorBody("internal_error", "服务暂时无法完成该操作"))
	}
}

func errorBody(code, message string) gin.H {
	return gin.H{"code": code, "message": message}
}
