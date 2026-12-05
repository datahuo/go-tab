package parity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSwitchDefaultSwitchRollbackAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "switch.json")
	store := SwitchStore{Path: path, Now: func() time.Time { return time.Unix(100, 0).UTC() }}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, slice := range validSlices {
		if state.Slices[slice].Target != TargetLegacy {
			t.Fatalf("default %s target = %s", slice, state.Slices[slice].Target)
		}
	}
	state, err = store.Switch("datasource", TargetGoTab, "shadow passed")
	if err != nil {
		t.Fatal(err)
	}
	if state.Generation != 1 || state.Slices["datasource"].Previous != TargetLegacy {
		t.Fatalf("state = %#v", state)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Generation != 1 || reloaded.Slices["datasource"].Target != TargetGoTab {
		t.Fatalf("reloaded = %#v", reloaded)
	}
	state, err = store.Rollback("datasource", "rollback drill")
	if err != nil {
		t.Fatal(err)
	}
	if state.Generation != 2 || state.Slices["datasource"].Target != TargetLegacy || state.Slices["datasource"].Previous != TargetGoTab {
		t.Fatalf("rollback state = %#v", state)
	}
}

func TestSwitchRejectsInvalidAndCorruptState(t *testing.T) {
	store := SwitchStore{Path: filepath.Join(t.TempDir(), "switch.json")}
	if _, err := store.Switch("unknown", TargetGoTab, ""); err == nil {
		t.Fatal("unknown slice accepted")
	}
	if _, err := store.Switch("auth", "unknown", ""); err == nil {
		t.Fatal("unknown target accepted")
	}
	if err := os.WriteFile(store.Path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil || !strings.Contains(err.Error(), "拒绝启动") {
		t.Fatalf("corrupt state error = %v", err)
	}
}

func TestSwitchSerializesWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "switch.json")
	store := SwitchStore{Path: path}
	var wait sync.WaitGroup
	errors := make(chan error, 2)
	for _, slice := range []string{"auth", "datasource"} {
		wait.Add(1)
		go func(slice string) {
			defer wait.Done()
			_, err := store.Switch(slice, TargetGoTab, "concurrent")
			errors <- err
		}(slice)
	}
	wait.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if state.Generation != 2 {
		t.Fatalf("generation = %d", state.Generation)
	}
}

type mockProduct struct {
	legacy  bool
	mu      sync.Mutex
	nextID  int
	sources map[string]map[string]any
	mounts  map[string]map[string]any
}

func newMockProduct(legacy bool) *mockProduct {
	return &mockProduct{legacy: legacy, nextID: 1, sources: map[string]map[string]any{}, mounts: map[string]map[string]any{}}
}

func (m *mockProduct) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.Path
	var payload any
	status := http.StatusOK

	switch {
	case path == "/auth/login":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["password"] != "secret" {
			status = http.StatusUnauthorized
			payload = map[string]any{"code": "AUTH_INVALID_CREDENTIALS", "message": "invalid"}
		} else {
			payload = map[string]any{"token": "mock-token"}
		}
	case path == "/auth/me":
		if r.Header.Get("Authorization") == "" {
			if m.legacy {
				payload = map[string]any{"source": "anonymous", "user": map[string]any{"username": "anonymous"}}
			} else {
				status = http.StatusUnauthorized
				payload = map[string]any{"code": "unauthenticated"}
			}
		} else if m.legacy {
			payload = map[string]any{"user": map[string]any{"id": "1", "username": "admin"}}
		} else {
			payload = map[string]any{"user_id": 1, "username": "admin"}
		}
	case (path == "/datasources" || path == "/data-sources") && r.Method == http.MethodPost:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		id := fmt.Sprint(m.nextID)
		m.nextID++
		view := map[string]any{"id": id, "name": body["name"], "password": "", "active": 1, "type": "sqlite", "enabled": true, "driver": "sqlite"}
		m.sources[id] = view
		payload = view
	case (path == "/datasources" || path == "/data-sources") && r.Method == http.MethodGet:
		items := make([]any, 0, len(m.sources))
		for _, source := range m.sources {
			items = append(items, source)
		}
		if m.legacy {
			payload = items
		} else {
			payload = map[string]any{"items": items}
		}
	case path == "/datasources/test" || strings.HasSuffix(path, "/test"):
		payload = map[string]any{"ok": true}
	case path == "/query":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasPrefix(fmt.Sprint(body["sql"]), "DELETE") && m.legacy {
			payload = []any{}
		} else if strings.HasPrefix(fmt.Sprint(body["sql"]), "DELETE") {
			status = http.StatusBadRequest
			payload = map[string]any{"code": "QUERY_REJECTED", "message": "read only"}
		} else if m.legacy {
			payload = []any{map[string]any{"answer": 7}}
		} else {
			payload = queryPayload(false)
		}
	case path == "/queries" && r.Method == http.MethodPost:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasPrefix(fmt.Sprint(body["sql"]), "DELETE") {
			status = http.StatusBadRequest
			payload = map[string]any{"code": "invalid_request", "message": "read only"}
		} else {
			id := fmt.Sprint(m.nextID)
			m.nextID++
			payload = map[string]any{"id": id, "name": body["name"]}
		}
	case strings.HasPrefix(path, "/queries/") && strings.HasSuffix(path, "/execute"):
		payload = queryPayload(false)
	case strings.HasPrefix(path, "/queries/") && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	case path == "/mounts" || path == "/sqls":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		id := fmt.Sprint(m.nextID)
		m.nextID++
		view := map[string]any{"id": id, "name": body["name"], "sql": body["sql"], "sql_text": body["sql_text"]}
		m.mounts[id] = view
		payload = view
	case strings.HasPrefix(path, "/mounts/") && strings.HasSuffix(path, "/query"):
		payload = queryPayload(false)
	case r.Method == http.MethodDelete:
		payload = map[string]any{"code": 0, "message": "ok"}
	default:
		status = http.StatusNotFound
		payload = map[string]any{"code": "NOT_FOUND"}
	}
	if m.legacy && status >= 400 {
		w.WriteHeader(status)
		payload = map[string]any{"code": 0, "message": "ok", "data": payload}
	} else if m.legacy {
		payload = map[string]any{"code": 0, "message": "ok", "data": payload}
	}
	if status != http.StatusNoContent {
		w.WriteHeader(status)
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func queryPayload(legacy bool) any {
	if legacy {
		return map[string]any{"columns": []string{"answer"}, "rows": []any{map[string]any{"answer": 7}}}
	}
	return map[string]any{"columns": []any{map[string]any{"field": "answer"}}, "rows": []any{map[string]any{"answer": 7}}, "truncated": false}
}

func TestHTTPTargetsRunBuiltinSuiteAgainstMockContracts(t *testing.T) {
	goTabServer := httptest.NewServer(newMockProduct(false))
	defer goTabServer.Close()
	legacyServer := httptest.NewServer(newMockProduct(true))
	defer legacyServer.Close()
	goTab, err := NewGoTabTarget(goTabServer.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := NewLegacyTarget(legacyServer.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	suite, err := LoadSuite("../../schema/parity/v1/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	shared := Variables{"RUN_ID": "test", "SQLITE_PATH": "/tmp/fixture.db", "ADMIN_PASSWORD": "secret", "DS_PASSWORD": "ds-secret"}
	report, err := (Runner{Targets: []Target{goTab, legacy}, Shared: shared}).Run(t.Context(), suite)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed {
		raw, _ := json.MarshalIndent(report, "", "  ")
		t.Fatalf("suite failed: %s", raw)
	}
}

func TestHTTPTargetDetectsCredentialLeak(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":1,"name":"leak","driver":"sqlite","enabled":true,"password":"ds-secret"}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[{"name":"leak","password":"ds-secret"}]}`))
	}))
	defer server.Close()
	target, err := NewGoTabTarget(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	observation, err := target.Execute(t.Context(), Case{ID: "datasource-list", Slice: "datasource", Operation: "list", Input: map[string]any{"name": "leak"}, Secrets: []string{"ds-secret"}}, Variables{})
	if err != nil {
		t.Fatal(err)
	}
	if !observation.CredentialLeak {
		t.Fatal("credential leak not detected")
	}
}
