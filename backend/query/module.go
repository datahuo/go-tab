package query

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"gorm.io/gorm"
)

type Module struct{ service *Service }

func NewModule(db *gorm.DB, options ServiceOptions) (*Module, error) {
	service, err := NewService(db, options)
	if err != nil {
		return nil, err
	}
	return &Module{service: service}, nil
}

func (m *Module) Name() string { return "query" }

func (m *Module) Service() *Service { return m.service }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	api.GET("/queries", auth.RequireAny("query.read"), m.list)
	api.POST("/queries", auth.Require("query.write", ""), m.create)
	api.GET("/queries/:id", auth.Require("query.read", "query"), m.get)
	api.PUT("/queries/:id", auth.Require("query.write", "query"), m.update)
	api.DELETE("/queries/:id", auth.Require("query.write", "query"), m.delete)
	api.POST("/queries/:id/execute", auth.Require("query.execute", "query"), m.execute)
	api.GET("/query-workbench/sessions", auth.RequireAny("query.execute"), m.sessions)
	api.PUT("/query-workbench/sessions", auth.RequireAny("query.execute"), m.saveSessions)
	api.POST("/query-workbench/execute", auth.RequireAny("query.execute"), m.executeTemporary)
	api.GET("/query-workbench/history", auth.RequireAny("query.execute"), m.history)
	api.POST("/query-workbench/favorites", auth.RequireAny("query.execute"), m.favorite)
	api.DELETE("/query-workbench/history/:id", auth.RequireAny("query.execute"), m.deleteHistory)
	api.DELETE("/query-workbench/history", auth.RequireAny("query.execute"), m.clearHistory)
	api.GET("/query-workbench/recents", auth.RequireAny("query.execute"), m.recents)
	api.GET("/query-workbench/stats", auth.RequireAny("query.execute"), m.stats)
	return nil
}

func (m *Module) list(c *gin.Context) {
	items, err := m.service.List()
	if err != nil {
		writeError(c, err)
		return
	}
	identity, _ := auth.Current(c)
	filtered := make([]View, 0, len(items))
	for _, item := range items {
		if identity.Allowed("query.read", "query", item.ID) {
			filtered = append(filtered, item)
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": filtered})
}
func (m *Module) create(c *gin.Context) {
	var request WriteRequest
	if c.ShouldBindJSON(&request) != nil {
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
func (m *Module) get(c *gin.Context) {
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
func (m *Module) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request WriteRequest
	if c.ShouldBindJSON(&request) != nil {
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
func (m *Module) delete(c *gin.Context) {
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
func (m *Module) execute(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request ExecuteRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, invalid("请求 JSON 无效"))
		return
	}
	result, err := m.service.Execute(c.Request.Context(), id, request.Params)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
func workbenchUser(c *gin.Context) (uint, bool) {
	identity, ok := auth.Current(c)
	if !ok || identity.UserID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"code": "unauthorized", "message": "请先登录"})
		return 0, false
	}
	return identity.UserID, true
}

func (m *Module) sessions(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	items, err := m.service.ListSessions(userID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) saveSessions(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	var request SessionsRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, invalid("请求 JSON 无效"))
		return
	}
	if err := m.service.SaveSessions(userID, request.Items); err != nil {
		writeError(c, err)
		return
	}
	items, err := m.service.ListSessions(userID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) executeTemporary(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	var request WorkbenchRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, invalid("请求 JSON 无效"))
		return
	}
	identity, _ := auth.Current(c)
	if !identity.Allowed("query.execute", "datasource", request.DataSourceID) {
		c.JSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "没有执行该数据源查询的权限"})
		return
	}
	result, history, recent, err := m.service.ExecuteWorkbench(c.Request.Context(), userID, request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": result, "history": history, "recent": recent})
}

func (m *Module) history(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	items, err := m.service.ListHistory(userID, c.Query("kind"))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) favorite(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	var request WorkbenchRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, invalid("请求 JSON 无效"))
		return
	}
	identity, _ := auth.Current(c)
	if !identity.Allowed("query.execute", "datasource", request.DataSourceID) {
		c.JSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "没有访问该数据源的权限"})
		return
	}
	item, err := m.service.AddFavorite(userID, request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (m *Module) deleteHistory(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := m.service.DeleteHistory(userID, id, false); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) clearHistory(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	if err := m.service.DeleteHistory(userID, 0, true); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) recents(c *gin.Context) {
	userID, ok := workbenchUser(c)
	if !ok {
		return
	}
	items, err := m.service.ListRecents(userID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) stats(c *gin.Context) {
	items, err := m.service.Stats(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func pathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || id > uint64(^uint(0)>>1) {
		writeError(c, invalid("查询 ID 无效"))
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
	case errors.Is(err, ErrConnectionFailed):
		c.JSON(http.StatusBadGateway, gin.H{"code": "connection_failed", "message": "查询数据源连接失败"})
	default:
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "服务暂时无法完成该操作"})
	}
}
