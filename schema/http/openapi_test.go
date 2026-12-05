package http_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

func TestOpenAPIContractAndReferences(t *testing.T) {
	data, err := os.ReadFile("go-tab.openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatalf("OpenAPI YAML 无效: %v", err)
	}
	if document["openapi"] != "3.1.0" {
		t.Fatalf("unexpected OpenAPI version: %v", document["openapi"])
	}
	version, err := os.ReadFile(filepath.Join("..", "..", "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	info, _ := document["info"].(map[string]any)
	if info["version"] != strings.TrimSpace(string(version)) {
		t.Fatalf("OpenAPI version = %v, VERSION = %s", info["version"], version)
	}
	paths, _ := document["paths"].(map[string]any)
	for _, required := range []string{
		"/api/catalogs/tree",
		"/api/catalogs/tables",
		"/api/catalogs/objects",
		"/api/query-workbench/sessions",
		"/api/query-workbench/execute",
		"/api/query-workbench/history",
		"/api/query-workbench/history/{id}",
		"/api/query-workbench/favorites",
		"/api/query-workbench/recents",
		"/api/query-workbench/stats",
		"/api/boards",
		"/api/boards/{boardID}",
		"/api/boards/{boardID}/widgets/{widgetID}/execute",
		"/api/boards/{boardID}/widgets/{widgetID}/draft",
		"/api/health",
		"/api/metrics",
		"/api/operations/releases",
		"/api/operations/releases/{id}/withdraw",
		"/api/operations/audit-events",
		"/api/pro/saved-views",
		"/api/pro/saved-views/{id}",
		"/api/workspace/visits",
		"/api/devtools/runtime",
		"/api/devtools/schema/tables",
		"/api/devtools/schema/tables/{table}/columns",
	} {
		if _, ok := paths[required]; !ok {
			t.Fatalf("OpenAPI 缺少看板路径 %s", required)
		}
	}
	if len(paths) != 46 {
		t.Fatalf("OpenAPI paths = %d, want 46", len(paths))
	}
	references := 0
	walk(t, document, document, "", &references)
	if references == 0 {
		t.Fatal("OpenAPI 不包含内部引用")
	}
}

func walk(t *testing.T, root, value any, location string, references *int) {
	t.Helper()
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			next := location + "/" + key
			if key == "$ref" {
				ref, ok := child.(string)
				if !ok || !strings.HasPrefix(ref, "#/") {
					t.Fatalf("%s 不是本地引用: %v", next, child)
				}
				current := root
				for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
					part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
					node, ok := current.(map[string]any)
					if !ok {
						t.Fatalf("%s 无法解析引用 %s", next, ref)
					}
					current, ok = node[part]
					if !ok {
						t.Fatalf("%s 引用不存在: %s", next, ref)
					}
				}
				*references++
			}
			walk(t, root, child, next, references)
		}
	case []any:
		for _, child := range typed {
			walk(t, root, child, location, references)
		}
	}
}
