package routes

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRegistrySortsAndAppliesDomains(t *testing.T) {
	registry := NewRegistry()
	var order []string
	registry.Register("reports", MinOrder+10, func(group *gin.RouterGroup) {
		order = append(order, "reports")
		group.GET("/reports", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	})
	registry.Register("assets", MinOrder, func(group *gin.RouterGroup) {
		order = append(order, "assets")
		group.GET("/assets", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	})

	domains := registry.Domains()
	if len(domains) != 2 || domains[0].Name != "assets" || domains[1].Name != "reports" {
		t.Fatalf("domains = %+v", domains)
	}

	engine := gin.New()
	registry.Apply(engine, "/api")
	if !reflect.DeepEqual(order, []string{"assets", "reports"}) {
		t.Fatalf("apply order = %v", order)
	}
	assertStatus(t, engine, "/api/assets", http.StatusNoContent)
	assertStatus(t, engine, "/api/reports", http.StatusNoContent)
}

func TestRegistryAppliesAuthenticationBoundary(t *testing.T) {
	registry := NewRegistry()
	registry.Register("secure", MinOrder, func(group *gin.RouterGroup) {
		group.GET("/secure", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	})
	engine := gin.New()
	registry.Apply(engine, "/api", func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	})

	assertStatus(t, engine, "/api/secure", http.StatusUnauthorized)
	request := httptest.NewRequest(http.MethodGet, "/api/secure", nil)
	request.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("authorized status = %d, want %d", response.Code, http.StatusNoContent)
	}
}

func TestRegistryRejectsInvalidAndDuplicateDomains(t *testing.T) {
	registry := NewRegistry()
	noop := func(*gin.RouterGroup) {}
	assertPanics := func(t *testing.T, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic")
			}
		}()
		fn()
	}

	assertPanics(t, func() { registry.Register(" ", MinOrder, noop) })
	assertPanics(t, func() { registry.Register("pro", MinOrder, nil) })
	assertPanics(t, func() { registry.Register("pro", MinOrder-1, noop) })
	registry.Register("pro", MinOrder, noop)
	assertPanics(t, func() { registry.Register("pro", MinOrder+1, noop) })
	assertPanics(t, func() { registry.Register("pro-extra", MinOrder, noop) })
}

func assertStatus(t *testing.T, engine *gin.Engine, target string, want int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != want {
		t.Fatalf("GET %s status = %d, want %d", target, response.Code, want)
	}
}
