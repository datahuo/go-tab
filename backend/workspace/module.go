package workspace

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"gorm.io/gorm"
)

type Module struct{ service *Service }

func NewModule(db *gorm.DB) (*Module, error) {
	service, err := NewService(db, Options{})
	if err != nil {
		return nil, err
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string { return "workspace" }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	visits := api.Group("/workspace/visits", auth.Require("workspace.read", ""))
	visits.GET("", m.list)
	visits.POST("", m.record)
	visits.DELETE("", m.clear)
	return nil
}

func (m *Module) list(c *gin.Context) {
	identity, _ := auth.Current(c)
	items, err := m.service.List(identity.UserID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) record(c *gin.Context) {
	var request RecordRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, ErrInvalidPath)
		return
	}
	identity, _ := auth.Current(c)
	visit, err := m.service.Record(identity.UserID, request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, visit)
}

func (m *Module) clear(c *gin.Context) {
	identity, _ := auth.Current(c)
	if err := m.service.Clear(identity.UserID); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeError(c *gin.Context, err error) {
	if errors.Is(err, ErrInvalidPath) || errors.Is(err, ErrInvalidTitle) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": err.Error()})
		return
	}
	c.Error(err)
	c.JSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "服务暂时无法完成该操作"})
}
