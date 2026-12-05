package operations

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/observability"
)

type Module struct{ service *Service }

func NewModule(service *Service) (*Module, error) {
	if service == nil {
		return nil, errors.New("运维服务未初始化")
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string      { return "operations" }
func (m *Module) Service() *Service { return m.service }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api/operations", auth.Require("ops.manage", ""))
	api.GET("/releases", m.releases)
	api.POST("/releases", m.publish)
	api.POST("/releases/:id/withdraw", m.withdraw)
	api.GET("/audit-events", m.auditEvents)
	return nil
}

func writeError(c *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, ErrInvalidRelease):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, ErrConflict):
		status, code = http.StatusConflict, "conflict"
	case errors.Is(err, ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	}
	message := "服务内部错误"
	if status != http.StatusInternalServerError {
		message = err.Error()
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}

func (m *Module) releases(c *gin.Context) {
	items, err := m.service.Releases()
	if err != nil {
		writeError(c, err)
		return
	}
	active, err := m.service.ActiveRelease()
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "active": active})
}

func (m *Module) publish(c *gin.Context) {
	var request ReleaseRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, ErrInvalidRelease)
		return
	}
	request.RequestID = observability.RequestID(c)
	identity, _ := auth.Current(c)
	item, err := m.service.Publish(Actor{ID: identity.UserID, Username: identity.Username}, request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (m *Module) withdraw(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || id > uint64(^uint(0)>>1) {
		writeError(c, ErrInvalidRelease)
		return
	}
	identity, _ := auth.Current(c)
	item, err := m.service.Withdraw(Actor{ID: identity.UserID, Username: identity.Username}, uint(id), observability.RequestID(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (m *Module) auditEvents(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	items, err := m.service.AuditEvents(limit)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
