package externalsvc

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadEnabledReturnsEmptyWhenNoConfig(t *testing.T) {
	t.Setenv("EXTERNAL_SERVICES_CONFIG", "")
	t.Chdir(t.TempDir())
	services, err := LoadEnabled()
	require.NoError(t, err)
	assert.Empty(t, services)
}

func TestLoadEnabledReadsSingleFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "external_services.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`services:
  - name: ai-assistant
    display_name: "AI 助手"
    base_url: "http://127.0.0.1:9009/api/ai"
    enabled: true
    health_path: "/health"
    token: "secret"
`), 0o600))
	t.Setenv("EXTERNAL_SERVICES_CONFIG", path)
	services, err := LoadEnabled()
	require.NoError(t, err)
	require.Len(t, services, 1)
	svc := services["ai-assistant"]
	assert.Equal(t, "ai-assistant", svc.Name)
	assert.Equal(t, "AI 助手", svc.DisplayName)
	assert.Equal(t, "http://127.0.0.1:9009/api/ai", svc.BaseURL)
	assert.Equal(t, "/health", svc.HealthPath)
	assert.Equal(t, "secret", svc.Token)
}

func TestLoadEnabledSkipsDisabledServices(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "external_services.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`services:
  - name: enabled-svc
    base_url: "http://127.0.0.1:8080"
    enabled: true
  - name: disabled-svc
    base_url: "http://127.0.0.1:8081"
    enabled: false
`), 0o600))
	t.Setenv("EXTERNAL_SERVICES_CONFIG", path)
	services, err := LoadEnabled()
	require.NoError(t, err)
	assert.Len(t, services, 1)
	_, ok := services["enabled-svc"]
	assert.True(t, ok)
}

func TestLoadEnabledRejectsDuplicateNames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "external_services.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`services:
  - name: dup
    base_url: "http://127.0.0.1:8080"
    enabled: true
  - name: dup
    base_url: "http://127.0.0.1:8081"
    enabled: true
`), 0o600))
	t.Setenv("EXTERNAL_SERVICES_CONFIG", path)
	_, err := LoadEnabled()
	assert.Error(t, err)
}

func TestLoadEnabledRejectsInvalidName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "external_services.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`services:
  - name: Bad Name
    base_url: "http://127.0.0.1:8080"
    enabled: true
`), 0o600))
	t.Setenv("EXTERNAL_SERVICES_CONFIG", path)
	_, err := LoadEnabled()
	assert.Error(t, err)
}

func TestLoadEnabledRejectsInvalidBaseURL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "external_services.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`services:
  - name: bad-url
    base_url: "ftp://127.0.0.1:8080"
    enabled: true
`), 0o600))
	t.Setenv("EXTERNAL_SERVICES_CONFIG", path)
	_, err := LoadEnabled()
	assert.Error(t, err)
}

func TestLoadEnabledLoadsDirectory(t *testing.T) {
	dir := t.TempDir()
	d := filepath.Join(dir, "external_services.d")
	require.NoError(t, os.MkdirAll(d, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(d, "a.yaml"), []byte(`services:
  - name: svc-a
    base_url: "http://127.0.0.1:8080"
    enabled: true
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(d, "b.yaml"), []byte(`services:
  - name: svc-b
    base_url: "http://127.0.0.1:8081"
    enabled: true
`), 0o600))
	t.Setenv("EXTERNAL_SERVICES_CONFIG", d)
	services, err := LoadEnabled()
	require.NoError(t, err)
	assert.Len(t, services, 2)
}

func TestServiceStripsTokenFromResponses(t *testing.T) {
	svc, err := NewService(Options{
		Services: map[string]ExternalService{
			"ai": {
				Name:    "ai",
				BaseURL: "http://127.0.0.1:9009",
				Token:   "secret-token",
				Enabled: true,
			},
		},
	})
	require.NoError(t, err)
	list := svc.Services()
	require.Len(t, list, 1)
	assert.Empty(t, list[0].Token)
	got, ok := svc.Get("ai")
	require.True(t, ok)
	assert.Empty(t, got.Token)
}

func TestServiceHealthCheckSucceeds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "secret-token", r.Header.Get("X-External-Token"))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	svc, err := NewService(Options{
		Services: map[string]ExternalService{
			"ai": {
				Name:       "ai",
				BaseURL:    server.URL,
				HealthPath: "/health",
				Token:      "secret-token",
				Enabled:    true,
			},
		},
	})
	require.NoError(t, err)
	result, err := svc.Health("ai")
	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, http.StatusOK, result.Status)
}

func TestServiceHealthCheckFailsForDownstream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	svc, err := NewService(Options{
		Services: map[string]ExternalService{
			"ai": {
				Name:       "ai",
				BaseURL:    server.URL,
				HealthPath: "/health",
				Enabled:    true,
			},
		},
	})
	require.NoError(t, err)
	result, err := svc.Health("ai")
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, http.StatusServiceUnavailable, result.Status)
}

func TestServiceHealthNotFound(t *testing.T) {
	svc, err := NewService(Options{Services: map[string]ExternalService{}})
	require.NoError(t, err)
	_, err = svc.Health("nonexistent")
	assert.ErrorIs(t, err, ErrServiceNotFound)
}
