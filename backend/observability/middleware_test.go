package observability_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/logging"
	"github.com/go-tab/go-tab/backend/observability"
)

type recorder struct {
	requestID string
	actorID   uint
	action    string
	outcome   string
	status    int
	err       error
}

func (r *recorder) Record(requestID string, actorID uint, actorName, action, resourceType string, resourceID uint, outcome string, status int) error {
	r.requestID, r.actorID, r.action, r.outcome, r.status = requestID, actorID, action, outcome, status
	return r.err
}

func TestMiddlewareRequestIDMetricsAndRedaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	metrics := observability.NewMetrics()
	engine := gin.New()
	engine.Use(observability.Middleware(logging.NewJSONLogger(&output), metrics))
	engine.GET("/api/items/:id", func(c *gin.Context) { c.String(http.StatusOK, "password=do-not-log") })
	request := httptest.NewRequest(http.MethodGet, "/api/items/1?token=query-secret", nil)
	request.Header.Set("X-Request-ID", "request-123")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Header().Get("X-Request-ID") != "request-123" {
		t.Fatalf("request id = %q", response.Header().Get("X-Request-ID"))
	}
	data := output.String()
	if strings.Contains(data, "query-secret") || strings.Contains(data, "do-not-log") || !strings.Contains(data, `"route":"/api/items/:id"`) {
		t.Fatalf("unsafe access log: %s", data)
	}
	metricsRequest := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	engine.GET("/metrics", metrics.Handler())
	metricsResponse := httptest.NewRecorder()
	engine.ServeHTTP(metricsResponse, metricsRequest)
	body := metricsResponse.Body.String()
	if !strings.Contains(body, `route="/api/items/:id"`) || !strings.Contains(body, `status="200"`) {
		t.Fatalf("metrics = %s", body)
	}
}

func TestAuditMiddlewareRecordsWritesAndDeniedReads(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	audit := &recorder{}
	engine := gin.New()
	engine.Use(observability.Middleware(logging.NewJSONLogger(&output), nil))
	engine.Use(func(c *gin.Context) {
		c.Set(auth.ContextIdentity, auth.Identity{UserID: 7, Username: "operator"})
		c.Next()
	})
	engine.Use(observability.AuditMiddleware(audit, logging.NewJSONLogger(&output)))
	engine.POST("/api/mounts/:id/query", func(c *gin.Context) { c.Status(http.StatusCreated) })
	engine.GET("/api/queries/:id", func(c *gin.Context) { c.Status(http.StatusForbidden) })
	engine.GET("/api/queries", func(c *gin.Context) { c.Status(http.StatusOK) })
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/api/mounts/9/query", http.StatusCreated},
		{http.MethodGet, "/api/queries/9", http.StatusForbidden},
		{http.MethodGet, "/api/queries", http.StatusOK},
	} {
		request := httptest.NewRequest(test.method, test.path, nil)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Fatalf("status = %d", response.Code)
		}
		if test.path == "/api/queries" {
			if audit.action != "GET /api/queries/:id" {
				t.Fatalf("successful read was audited: %+v", audit)
			}
			continue
		}
		if audit.requestID == "" || audit.actorID != 7 || audit.status != test.status {
			t.Fatalf("audit = %+v", audit)
		}
	}
}

func TestAuditFailureLogDoesNotLeakDatabaseError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	audit := &recorder{err: errors.New("SQL constraint password=audit-secret")}
	engine := gin.New()
	engine.Use(observability.Middleware(logging.NewJSONLogger(&output), nil))
	engine.Use(observability.AuditMiddleware(audit, logging.NewJSONLogger(&output)))
	engine.POST("/api/mounts", func(c *gin.Context) { c.Status(http.StatusCreated) })
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/mounts", nil))
	if strings.Contains(output.String(), "audit-secret") || !strings.Contains(output.String(), "audit write failed") {
		t.Fatalf("audit failure log = %s", output.String())
	}
}

func TestRecoveryDoesNotLeakPanicValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	engine := gin.New()
	engine.Use(observability.Middleware(logging.NewJSONLogger(&output), nil))
	engine.Use(observability.Recovery(logging.NewJSONLogger(&output)))
	engine.GET("/panic", func(c *gin.Context) { panic("password=panic-secret") })
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("recovery = %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(output.String(), "panic-secret") || !strings.Contains(output.String(), "http panic") {
		t.Fatalf("panic log = %s", output.String())
	}
}

func TestHealthHandlerReportsUnavailableDatabase(t *testing.T) {
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/api/health", observability.HealthHandler(db))
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"database_up":false`) {
		t.Fatalf("health = %d %s", response.Code, response.Body.String())
	}
}
