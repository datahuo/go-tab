package observability

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/logging"
	"gorm.io/gorm"
)

const ContextRequestID = "go_tab_request_id"

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID 接受合法的调用方 request id，否则生成新的随机 ID。
func RequestID(c *gin.Context) string {
	if value, ok := c.Get(ContextRequestID); ok {
		if id, ok := value.(string); ok {
			return id
		}
	}
	return ""
}

// Middleware 提供 request id、访问日志和 HTTP 指标；不记录 URL 查询串、请求体或请求头。
func Middleware(output *logging.JSONLogger, metrics *Metrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := strings.TrimSpace(c.GetHeader("X-Request-ID"))
		if !requestIDPattern.MatchString(requestID) {
			requestID = newRequestID()
		}
		c.Set(ContextRequestID, requestID)
		c.Header("X-Request-ID", requestID)
		started := time.Now()
		path := c.FullPath()
		if path == "" {
			path = "unmatched"
		}
		c.Next()
		status := c.Writer.Status()
		duration := time.Since(started)
		if metrics != nil {
			metrics.Observe(c.Request.Method, path, status)
		}
		fields := map[string]any{"request_id": requestID, "method": c.Request.Method, "route": path,
			"status": status, "duration_ms": duration.Milliseconds()}
		if identity, ok := auth.Current(c); ok {
			fields["actor_id"] = identity.UserID
			fields["actor_name"] = identity.Username
		}
		level := "info"
		if status >= http.StatusInternalServerError {
			level = "error"
		} else if status >= http.StatusBadRequest {
			level = "warn"
		}
		output.Log(level, "http request", fields)
	}
}

// Recovery 将 panic 转为 500，只记录 request id 和路由模板，不记录可能含凭据的 panic 值或堆栈。
func Recovery(output *logging.JSONLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recover() == nil {
				return
			}
			output.Log("error", "http panic", map[string]any{"request_id": RequestID(c), "route": c.FullPath()})
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "服务内部错误"})
		}()
		c.Next()
	}
}

func newRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(value[:])
}

// AuditRecorder 是审计中间件的最小输出契约。
type AuditRecorder interface {
	Record(requestID string, actorID uint, actorName, action, resourceType string, resourceID uint, outcome string, statusCode int) error
}

// AuditMiddleware 记录 API 写操作、失败读取和失败认证；发布/撤回由 Service 与状态变更同事务记录，避免重复。
func AuditMiddleware(recorder AuditRecorder, output *logging.JSONLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if recorder == nil || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
			return
		}
		path := c.Request.URL.Path
		status := c.Writer.Status()
		if !strings.HasPrefix(path, "/api/") || path == "/api/health" {
			return
		}
		if strings.HasPrefix(path, "/api/operations/releases") && status < http.StatusBadRequest {
			// 成功发布/撤回已由 Service 与状态变更同事务记录。
			return
		}
		if c.Request.Method == http.MethodGet && status < http.StatusBadRequest {
			return
		}
		requestID := RequestID(c)
		if requestID == "" {
			return
		}
		actorID, actorName := uint(0), ""
		if identity, ok := auth.Current(c); ok {
			actorID, actorName = identity.UserID, identity.Username
		}
		outcome := "succeeded"
		if status >= http.StatusBadRequest {
			outcome = "failed"
		}
		action := c.Request.Method + " " + c.FullPath()
		if action == "" || strings.HasSuffix(action, " ") {
			action = c.Request.Method + " unmatched"
		}
		resourceType, resourceID := auditResource(c.FullPath(), c)
		if err := recorder.Record(requestID, actorID, actorName, action, resourceType, resourceID, outcome, status); err != nil {
			// 底层错误可能包含 SQL 或约束值，只保留可追踪的失败事件。
			output.Log("error", "audit write failed", map[string]any{"request_id": requestID, "route": c.FullPath()})
		}
	}
}

func auditResource(route string, c *gin.Context) (string, uint) {
	segments := strings.Split(strings.Trim(route, "/"), "/")
	if len(segments) < 3 {
		return "", 0
	}
	resourceType := segments[1]
	switch resourceType {
	case "auth", "data-sources", "queries", "mounts", "boards":
	default:
		return "", 0
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	return resourceType, uint(id)
}

// HealthHandler 返回数据库就绪状态；liveness 与 readiness 分离，避免依赖故障触发容器重启。
func HealthHandler(db *gorm.DB, metrics ...*Metrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		status := http.StatusOK
		databaseUp := db != nil
		if databaseUp {
			sqlDB, err := db.DB()
			if err != nil || sqlDB.Ping() != nil {
				status = http.StatusServiceUnavailable
				databaseUp = false
			}
		} else {
			status = http.StatusServiceUnavailable
		}
		if len(metrics) > 0 && metrics[0] != nil {
			metrics[0].SetDatabaseUp(databaseUp)
		}
		c.JSON(status, gin.H{"status": map[bool]string{true: "ok", false: "unavailable"}[databaseUp], "database_up": databaseUp})
	}
}

// CheckDatabase 复用单连接池内的连接执行就绪探测。
func CheckDatabase(db *gorm.DB) error {
	if db == nil {
		return errors.New("database is nil")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}
