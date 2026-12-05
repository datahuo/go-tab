package query_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	querymodule "github.com/go-tab/go-tab/backend/query"
)

func TestWorkbenchExecutionHistoryAndUserIsolation(t *testing.T) {
	_, service, _ := setup(t)
	request := querymodule.WorkbenchRequest{Title: "标签一", DataSourceID: 1, SQL: "SELECT id, name FROM records WHERE id >= :id ORDER BY id", Params: map[string]any{"id": float64(2)}}
	result, history, recent, err := service.ExecuteWorkbench(context.Background(), 7, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 2 || result.Truncated != true || history.ID == 0 || recent.ID == 0 {
		t.Fatalf("unexpected response result=%+v history=%+v recent=%+v", result, history, recent)
	}
	if _, _, _, err := service.ExecuteWorkbench(context.Background(), 7, querymodule.WorkbenchRequest{DataSourceID: 1, SQL: "DELETE FROM records"}); err == nil {
		t.Fatal("write SQL should be rejected")
	}
	items, err := service.ListHistory(7, "history")
	if err != nil || len(items) != 1 {
		t.Fatalf("successful history only: %+v %v", items, err)
	}
	other, _ := service.ListHistory(8, "all")
	if len(other) != 0 {
		t.Fatalf("other user leaked history: %+v", other)
	}
	if err := service.DeleteHistory(8, history.ID, false); err == nil {
		t.Fatal("other user must not delete history")
	}
	favorite, err := service.AddFavorite(7, request)
	if err != nil || favorite.Kind != "favorite" {
		t.Fatalf("favorite=%+v err=%v", favorite, err)
	}
	if err := service.DeleteHistory(7, 0, true); err != nil {
		t.Fatal(err)
	}
	items, _ = service.ListHistory(7, "all")
	if len(items) != 1 || items[0].ID != favorite.ID {
		t.Fatalf("clear history must preserve favorites: %+v", items)
	}
	stats, err := service.Stats(context.Background())
	if err != nil || len(stats) != 1 || stats[0].Successes != 1 || stats[0].Failures != 1 {
		t.Fatalf("anonymous stats=%+v err=%v", stats, err)
	}
}

func TestWorkbenchTrailingLineComment(t *testing.T) {
	_, service, _ := setup(t)
	result, _, _, err := service.ExecuteWorkbench(context.Background(), 7, querymodule.WorkbenchRequest{
		DataSourceID: 1, SQL: "SELECT 'A AND B' AS literal -- keep AND comment",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 1 || result.Rows[0]["literal"] != "A AND B" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestWorkbenchSessionsAreScopedAndOrdered(t *testing.T) {
	_, service, _ := setup(t)
	items := []querymodule.SessionView{
		{ID: 1, Title: "first", SQL: "SELECT 1", DataSourceID: 0, Position: 0},
		{ID: 2, Title: "second", SQL: "SELECT 2", DataSourceID: 1, Position: 1, Params: map[string]any{"id": float64(2)}},
	}
	if err := service.SaveSessions(1, items); err != nil {
		t.Fatal(err)
	}
	saved, err := service.ListSessions(1)
	if err != nil || len(saved) != 2 || saved[0].Title != "first" || saved[1].Params["id"] != float64(2) {
		t.Fatalf("sessions=%+v err=%v", saved, err)
	}
	other, _ := service.ListSessions(2)
	if len(other) != 0 {
		t.Fatalf("other user sessions leaked: %+v", other)
	}
	if err := service.SaveSessions(1, items[:1]); err != nil {
		t.Fatal(err)
	}
	saved, _ = service.ListSessions(1)
	if len(saved) != 1 {
		t.Fatalf("closed tab was not removed: %+v", saved)
	}
}

func TestWorkbenchAPIResourceAuthorizationAndNoSQLLogging(t *testing.T) {
	db, _, dsn := setup(t)
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(auth.ContextIdentity, auth.Identity{UserID: 3, Grants: []auth.Grant{{Code: "query.execute", ResourceType: "datasource", ResourceID: 1}}})
		c.Next()
	})
	module, err := querymodule.NewModule(db, querymodule.ServiceOptions{DriverRegistry: mustRegistry(t), MaxRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	body := `{"title":"safe marker","data_source_id":1,"sql":"SELECT id FROM records WHERE id = :id","params":{"id":1}}`
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/query-workbench/execute", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(response, request)
	if response.Code != 200 || strings.Contains(response.Body.String(), dsn) {
		t.Fatalf("response=%d %s", response.Code, response.Body.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil || decoded["result"] == nil {
		t.Fatalf("invalid response: %v %s", err, response.Body.String())
	}
	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/query-workbench/execute", strings.NewReader(strings.Replace(body, `"data_source_id":1`, `"data_source_id":2`, 1)))
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-source execution status=%d body=%s", response.Code, response.Body.String())
	}
}
