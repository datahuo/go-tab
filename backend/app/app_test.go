package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type stubModule struct {
	name     string
	register func(*gin.Engine) error
}

func (m stubModule) Name() string { return m.name }

func (m stubModule) RegisterRoutes(engine *gin.Engine) error {
	if m.register != nil {
		return m.register(engine)
	}
	return nil
}

func TestNewRegistersCoreAndModuleRoutesInOrder(t *testing.T) {
	var order []string
	application, err := New(Options{
		Engine: gin.New(),
		CoreRoutes: func(engine *gin.Engine) error {
			order = append(order, "core")
			engine.GET("/core", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			return nil
		},
		Modules: []Module{stubModule{
			name: "pro",
			register: func(engine *gin.Engine) error {
				order = append(order, "pro")
				engine.GET("/pro", func(c *gin.Context) { c.Status(http.StatusNoContent) })
				return nil
			},
		}},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if len(order) != 2 || order[0] != "core" || order[1] != "pro" {
		t.Fatalf("registration order = %v", order)
	}
	assertStatus(t, application.Engine, "/core", http.StatusNoContent)
	assertStatus(t, application.Engine, "/pro", http.StatusNoContent)
}

func TestNewRejectsInvalidModules(t *testing.T) {
	for _, tc := range []struct {
		name    string
		modules []Module
	}{
		{name: "nil", modules: []Module{nil}},
		{name: "empty", modules: []Module{stubModule{name: " "}}},
		{name: "duplicate", modules: []Module{stubModule{name: "pro"}, stubModule{name: " pro "}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(Options{Engine: gin.New(), Modules: tc.modules}); err == nil {
				t.Fatal("expected module validation error")
			}
		})
	}
}

func TestNewWrapsRegistrationErrors(t *testing.T) {
	want := errors.New("register failed")
	_, err := New(Options{
		Engine:     gin.New(),
		CoreRoutes: func(*gin.Engine) error { return want },
	})
	if !errors.Is(err, want) {
		t.Fatalf("core error = %v, want %v", err, want)
	}

	_, err = New(Options{
		Engine: gin.New(),
		Modules: []Module{stubModule{
			name: "pro",
			register: func(*gin.Engine) error {
				return want
			},
		}},
	})
	if !errors.Is(err, want) {
		t.Fatalf("module error = %v, want %v", err, want)
	}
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
