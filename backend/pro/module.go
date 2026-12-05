package pro

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Module 装配专业版保存视图 API；只有显式授权后才应加入 app.Options.Modules。
type Module struct {
	db *gorm.DB
}

func NewModule(db *gorm.DB) (*Module, error) {
	if db == nil {
		return nil, errors.New("pro 数据库未初始化")
	}
	return &Module{db: db}, nil
}

func (m *Module) Name() string { return "pro-saved-views" }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api/pro")
	api.GET("/saved-views", auth.Require(PermissionRead, ""), m.list)
	api.POST("/saved-views", auth.Require(PermissionWrite, ""), m.create)
	api.DELETE("/saved-views/:id", auth.Require(PermissionWrite, ""), m.delete)
	return nil
}

type writeRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	BoardID     string          `json:"board_id"`
	Config      json.RawMessage `json:"config"`
}

func (m *Module) list(c *gin.Context) {
	var items []SavedView
	if err := m.silent().Order("id").Find(&items).Error; err != nil {
		writeError(c, http.StatusInternalServerError, "internal_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) create(c *gin.Context) {
	var request writeRequest
	if c.ShouldBindJSON(&request) != nil {
		writeError(c, http.StatusBadRequest, "invalid_request")
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	request.BoardID = strings.TrimSpace(request.BoardID)
	request.Config = bytes.TrimSpace(request.Config)
	if request.Name == "" || len(request.Name) > 120 || len(request.Description) > 500 ||
		request.BoardID == "" || len(request.BoardID) > 64 || len(request.Config) == 0 ||
		request.Config[0] != '{' || !json.Valid(request.Config) {
		writeError(c, http.StatusBadRequest, "invalid_request")
		return
	}
	var count int64
	if err := m.silent().Model(&SavedView{}).Where("name = ?", request.Name).Count(&count).Error; err != nil {
		writeError(c, http.StatusInternalServerError, "internal_error")
		return
	}
	if count != 0 {
		writeError(c, http.StatusConflict, "conflict")
		return
	}
	now := time.Now().UTC()
	view := SavedView{Name: request.Name, Description: strings.TrimSpace(request.Description), BoardID: request.BoardID, Config: request.Config, CreatedAt: now, UpdatedAt: now}
	if err := m.silent().Create(&view).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			writeError(c, http.StatusConflict, "conflict")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error")
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (m *Module) delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		writeError(c, http.StatusBadRequest, "invalid_request")
		return
	}
	result := m.silent().Delete(&SavedView{}, id)
	if result.Error != nil {
		writeError(c, http.StatusInternalServerError, "internal_error")
		return
	}
	if result.RowsAffected == 0 {
		writeError(c, http.StatusNotFound, "not_found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (m *Module) silent() *gorm.DB {
	return m.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

func writeError(c *gin.Context, status int, code string) {
	c.JSON(status, gin.H{"code": code, "message": code})
}
