package parity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// HTTPTarget 通过公开 API 执行契约用例。两个产品使用各自的适配器，不共享源码。
type HTTPTarget struct {
	name   string
	base   string
	legacy bool
	token  string
	client *http.Client
}

// NewGoTabTarget 创建 go-tab HTTP 适配器，baseURL 应指向 /api。
func NewGoTabTarget(baseURL, token string) (*HTTPTarget, error) {
	return newHTTPTarget(TargetGoTab, baseURL, token, false)
}

// NewLegacyTarget 创建 go-table1 HTTP 适配器，baseURL 应指向 /go-table1/v2/api。
func NewLegacyTarget(baseURL, token string) (*HTTPTarget, error) {
	return newHTTPTarget(TargetLegacy, baseURL, token, true)
}

func newHTTPTarget(name, baseURL, token string, legacy bool) (*HTTPTarget, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("%s API 地址不能为空", name)
	}
	return &HTTPTarget{
		name:   name,
		base:   baseURL,
		legacy: legacy,
		token:  strings.TrimSpace(token),
		client: &http.Client{Timeout: 15 * time.Second},
	}, nil
}

func (t *HTTPTarget) Name() string { return t.name }

// Execute 将中性用例映射为当前产品的公开 API 调用。
func (t *HTTPTarget) Execute(ctx context.Context, test Case, variables Variables) (Observation, error) {
	target := *t
	if token := variables["auth-login-valid.token"]; token != "" {
		target.token = token
	}
	if test.Slice == "auth" && test.Operation == "me" && !boolInput(test.Input, "authenticated") {
		target.token = ""
	}
	switch test.Slice + "/" + test.Operation {
	case "auth/login":
		return target.login(ctx, test)
	case "auth/me":
		return target.me(ctx)
	case "datasource/create":
		return target.createDataSource(ctx, test)
	case "datasource/list":
		return target.listDataSources(ctx, test)
	case "datasource/test":
		return target.testDataSource(ctx, test, variables)
	case "datasource/delete":
		return target.deleteResource(ctx, "datasource", variables)
	case "query/execute":
		return target.executeQuery(ctx, test, variables)
	case "mount/create":
		return target.createMount(ctx, test)
	case "mount/query":
		return target.queryMount(ctx, test, variables)
	case "mount/delete":
		return target.deleteResource(ctx, "mount", variables)
	default:
		return Observation{}, fmt.Errorf("适配器不支持操作：%s/%s", test.Slice, test.Operation)
	}
}

func (t *HTTPTarget) login(ctx context.Context, test Case) (Observation, error) {
	body := map[string]any{
		"username": stringInput(test.Input, "username"),
		"password": stringInput(test.Input, "password"),
	}
	status, raw, err := t.do(ctx, http.MethodPost, "/auth/login", body, false)
	if err != nil {
		return Observation{}, err
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	payload, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	data, ok := t.objectData(payload)
	if !ok {
		return Observation{}, fmt.Errorf("登录响应缺少 data 对象")
	}
	observation.Identity = "authenticated"
	observation.Outputs["token"] = stringValue(data["token"])
	if observation.Outputs["token"] == "" {
		return Observation{}, fmt.Errorf("登录响应缺少 token")
	}
	return observation, nil
}

func (t *HTTPTarget) me(ctx context.Context) (Observation, error) {
	status, raw, err := t.do(ctx, http.MethodGet, "/auth/me", nil, true)
	if err != nil {
		return Observation{}, err
	}
	if status == http.StatusUnauthorized {
		return Observation{Outcome: "unauthenticated", Identity: "unauthenticated", Outputs: map[string]string{}}, nil
	}
	if status < 200 || status >= 300 {
		return Observation{Outcome: outcomeForStatus(status, "auth", "me", raw), Outputs: map[string]string{}}, nil
	}
	payload, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	data, ok := t.objectData(payload)
	if !ok {
		return Observation{}, fmt.Errorf("登录态响应缺少 data 对象")
	}
	identity := "unauthenticated"
	if user, ok := data["user"].(map[string]any); ok && len(user) > 0 {
		identity = "authenticated"
	}
	if t.legacy {
		if stringValue(data["source"]) == "anonymous" || stringValue(data["username"]) == "anonymous" {
			identity = "unauthenticated"
		}
	} else {
		identity = "authenticated"
	}
	if identity == "unauthenticated" {
		return Observation{Outcome: "unauthenticated", Identity: identity, Outputs: map[string]string{}}, nil
	}
	return Observation{Outcome: "success", Identity: identity, Outputs: map[string]string{}}, nil
}

func (t *HTTPTarget) createDataSource(ctx context.Context, test Case) (Observation, error) {
	var body map[string]any
	if t.legacy {
		body = mapInput(test.Input, "legacy")
		if body == nil {
			body = map[string]any{}
		}
		body["name"] = stringInput(test.Input, "name")
		body["description"] = stringInput(test.Input, "description")
		body["type"] = stringInput(test.Input, "driver")
		body["password"] = stringInput(test.Input, "password")
	} else {
		body = map[string]any{
			"name":        stringInput(test.Input, "name"),
			"description": stringInput(test.Input, "description"),
			"driver":      stringInput(test.Input, "driver"),
			"dsn":         stringInput(test.Input, "dsn"),
			"enabled":     boolInput(test.Input, "enabled"),
		}
	}
	path := "/data-sources"
	if t.legacy {
		path = "/datasources"
	}
	status, raw, err := t.do(ctx, http.MethodPost, path, body, true)
	if err != nil {
		return Observation{}, err
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), CredentialLeak: leaksSecret(raw, test.Secrets), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	payload, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	data, ok := t.objectData(payload)
	if !ok {
		return Observation{}, fmt.Errorf("数据源响应缺少 data 对象")
	}
	observation.Name = stringValue(data["name"])
	observation.Driver = firstString(data["driver"], data["type"])
	observation.Enabled = parseEnabled(data)
	observation.Outputs["id"] = firstString(data["id"])
	if observation.Outputs["id"] == "" {
		return Observation{}, fmt.Errorf("数据源创建响应缺少 ID")
	}
	return observation, nil
}

func (t *HTTPTarget) listDataSources(ctx context.Context, test Case) (Observation, error) {
	path := "/data-sources"
	if t.legacy {
		path = "/datasources"
	}
	status, raw, err := t.do(ctx, http.MethodGet, path, nil, true)
	if err != nil {
		return Observation{}, err
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), CredentialLeak: leaksSecret(raw, test.Secrets), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	payload, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	data := t.data(payload)
	var items []any
	if !t.legacy {
		if object, ok := data.(map[string]any); ok {
			items, _ = object["items"].([]any)
		}
	} else {
		items, _ = data.([]any)
	}
	expectedName := stringInput(test.Input, "name")
	for _, item := range items {
		entry, _ := item.(map[string]any)
		if stringValue(entry["name"]) == expectedName {
			observation.Contains = true
			break
		}
	}
	return observation, nil
}

func (t *HTTPTarget) testDataSource(ctx context.Context, test Case, variables Variables) (Observation, error) {
	id := variables["datasource-create.id"]
	if id == "" {
		return Observation{}, fmt.Errorf("缺少前置数据源 ID")
	}
	path := "/data-sources/" + id + "/test"
	var body any = nil
	if t.legacy {
		path = "/datasources/test"
		body = map[string]any{"id": jsonNumber(id)}
	}
	status, raw, err := t.do(ctx, http.MethodPost, path, body, true)
	if err != nil {
		return Observation{}, err
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	observation.Status = "ok"
	return observation, nil
}

func (t *HTTPTarget) executeQuery(ctx context.Context, test Case, variables Variables) (Observation, error) {
	if t.legacy {
		body := map[string]any{
			"sql":           stringInput(test.Input, "sql"),
			"datasource_id": jsonNumber(variables["datasource-create.id"]),
			"para":          mapInput(test.Input, "params"),
		}
		status, raw, err := t.do(ctx, http.MethodPost, "/query", body, true)
		if err != nil {
			return Observation{}, err
		}
		observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}
		if status < 200 || status >= 300 {
			return observation, nil
		}
		payload, err := decodeObject(raw)
		if err != nil {
			return Observation{}, err
		}
		if t.legacy {
			applyLegacyQueryResult(&observation, t.data(payload))
		} else {
			applyQueryResult(&observation, t.data(payload))
		}
		return observation, nil
	}

	createBody := map[string]any{
		"name":           stringInput(test.Input, "name"),
		"description":    "parity shadow query",
		"data_source_id": jsonNumber(variables["datasource-create.id"]),
		"sql":            stringInput(test.Input, "sql"),
		"param_schema":   mapInput(test.Input, "param_schema"),
		"enabled":        true,
	}
	status, raw, err := t.do(ctx, http.MethodPost, "/queries", createBody, true)
	if err != nil {
		return Observation{}, err
	}
	if status < 200 || status >= 300 {
		return Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}, nil
	}
	created, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	id := firstString(created["id"])
	if id == "" {
		return Observation{}, fmt.Errorf("查询创建响应缺少 ID")
	}
	executeBody := map[string]any{"params": mapInput(test.Input, "params")}
	status, raw, err = t.do(ctx, http.MethodPost, "/queries/"+id+"/execute", executeBody, true)
	cleanupStatus, _, cleanupErr := t.do(context.WithoutCancel(ctx), http.MethodDelete, "/queries/"+id, nil, true)
	if err != nil {
		return Observation{}, err
	}
	if cleanupErr != nil {
		return Observation{}, cleanupErr
	}
	if cleanupStatus < 200 || cleanupStatus >= 300 {
		return Observation{}, fmt.Errorf("清理影子查询失败：HTTP %d", cleanupStatus)
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	result, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	applyQueryResult(&observation, result)
	return observation, nil
}

func (t *HTTPTarget) createMount(ctx context.Context, test Case) (Observation, error) {
	var body map[string]any
	if t.legacy {
		body = mapInput(test.Input, "legacy")
		if body == nil {
			body = map[string]any{}
		}
		body["name"] = stringInput(test.Input, "name")
		body["description"] = stringInput(test.Input, "description")
		body["sql_text"] = stringInput(test.Input, "sql")
		body["params"] = mapInput(test.Input, "params")
		body["active"] = 1
	} else {
		body = map[string]any{
			"name":        stringInput(test.Input, "name"),
			"description": stringInput(test.Input, "description"),
			"engine":      stringInput(test.Input, "engine"),
			"sql":         stringInput(test.Input, "sql"),
			"params":      mapInput(test.Input, "params"),
			"config":      mapInput(test.Input, "config"),
		}
	}
	path := "/mounts"
	if t.legacy {
		path = "/sqls"
	}
	status, raw, err := t.do(ctx, http.MethodPost, path, body, true)
	if err != nil {
		return Observation{}, err
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	payload, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	data, ok := t.objectData(payload)
	if !ok {
		return Observation{}, fmt.Errorf("挂载响应缺少 data 对象")
	}
	observation.Name = stringValue(data["name"])
	observation.HasSQL = boolPtr(firstString(data["sql"], data["sql_text"]) != "")
	observation.Outputs["id"] = firstString(data["id"])
	observation.Outputs["sql"] = firstString(data["sql"], data["sql_text"])
	if observation.Outputs["id"] == "" {
		return Observation{}, fmt.Errorf("挂载创建响应缺少 ID")
	}
	return observation, nil
}

func (t *HTTPTarget) queryMount(ctx context.Context, test Case, variables Variables) (Observation, error) {
	params := mapInput(test.Input, "params")
	var status int
	var raw []byte
	var err error
	if t.legacy {
		body := map[string]any{
			"sql":           variables["mount-create.sql"],
			"datasource_id": jsonNumber(variables["datasource-create.id"]),
			"para":          params,
		}
		status, raw, err = t.do(ctx, http.MethodPost, "/query", body, true)
	} else {
		id := variables["mount-create.id"]
		if id == "" {
			return Observation{}, fmt.Errorf("缺少前置挂载 ID")
		}
		status, raw, err = t.do(ctx, http.MethodPost, "/mounts/"+id+"/query", map[string]any{"params": params}, true)
	}
	if err != nil {
		return Observation{}, err
	}
	observation := Observation{Outcome: outcomeForStatus(status, test.Slice, test.Operation, raw), Outputs: map[string]string{}}
	if status < 200 || status >= 300 {
		return observation, nil
	}
	payload, err := decodeObject(raw)
	if err != nil {
		return Observation{}, err
	}
	var data any = payload
	if t.legacy {
		data = t.data(payload)
	}
	if t.legacy {
		applyLegacyQueryResult(&observation, data)
	} else {
		applyQueryResult(&observation, data)
	}
	return observation, nil
}

func (t *HTTPTarget) deleteResource(ctx context.Context, slice string, variables Variables) (Observation, error) {
	resource := slice
	if slice == "mount" {
		resource = "mounts"
	} else if t.legacy {
		resource = "datasources"
	} else {
		resource = "data-sources"
	}
	id := variables[slice+"-create.id"]
	if id == "" {
		return Observation{}, fmt.Errorf("缺少前置 %s ID", slice)
	}
	path := "/" + resource + "/" + id
	if t.legacy && slice == "mount" {
		path = "/sqls/" + id
	}
	status, raw, err := t.do(ctx, http.MethodDelete, path, nil, true)
	if err != nil {
		return Observation{}, err
	}
	return Observation{Outcome: outcomeForStatus(status, slice, "delete", raw), Outputs: map[string]string{}}, nil
}

func (t *HTTPTarget) do(ctx context.Context, method, path string, body any, authenticated bool) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, t.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if authenticated && t.token != "" {
		request.Header.Set("Authorization", "Bearer "+t.token)
	}
	response, err := t.client.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("请求 %s %s 失败: %w", t.name, path, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("读取 %s 响应失败: %w", t.name, err)
	}
	return response.StatusCode, raw, nil
}

func (t *HTTPTarget) data(payload map[string]any) any {
	if !t.legacy {
		return payload
	}
	return payload["data"]
}

func (t *HTTPTarget) objectData(payload map[string]any) (map[string]any, bool) {
	data, _ := t.data(payload).(map[string]any)
	return data, data != nil
}

func outcomeForStatus(status int, slice, operation string, raw []byte) string {
	if status >= 200 && status < 300 {
		return "success"
	}
	switch status {
	case http.StatusUnauthorized:
		if slice == "auth" && operation == "login" {
			return "invalid_credentials"
		}
		return "unauthenticated"
	case http.StatusForbidden:
		if slice == "auth" && operation == "login" && strings.Contains(strings.ToUpper(string(raw)), "DISABLED") {
			return "user_disabled"
		}
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusBadGateway:
		return "connection_failed"
	case http.StatusBadRequest:
		if slice == "query" && operation == "execute" {
			return "query_rejected"
		}
		if slice == "datasource" && operation == "test" {
			return "connection_failed"
		}
		return "invalid_request"
	default:
		if status >= 500 {
			return "internal_error"
		}
		return "unexpected_status"
	}
}

func applyLegacyQueryResult(observation *Observation, data any) {
	if rows, ok := data.([]any); ok {
		observation.Rows = parseRows(rows)
		columnSet := make(map[string]struct{})
		for _, row := range observation.Rows {
			for column := range row {
				columnSet[column] = struct{}{}
			}
		}
		observation.Columns = make([]string, 0, len(columnSet))
		for column := range columnSet {
			observation.Columns = append(observation.Columns, column)
		}
		sort.Strings(observation.Columns)
		observation.Truncated = boolPtr(false)
		return
	}
	applyQueryResult(observation, data)
}

func applyQueryResult(observation *Observation, data any) {
	result, _ := data.(map[string]any)
	if result == nil {
		return
	}
	observation.Columns = parseColumns(result["columns"])
	observation.Rows = parseRows(result["rows"])
	truncated := false
	if value, ok := result["truncated"].(bool); ok {
		truncated = value
	}
	observation.Truncated = boolPtr(truncated)
}

func parseColumns(value any) []string {
	items, _ := value.([]any)
	columns := make([]string, 0, len(items))
	for _, item := range items {
		switch typed := item.(type) {
		case string:
			columns = append(columns, typed)
		case map[string]any:
			columns = append(columns, firstString(typed["field"], typed["name"]))
		}
	}
	return columns
}

func parseRows(value any) []map[string]any {
	items, _ := value.([]any)
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if row, ok := item.(map[string]any); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

func parseEnabled(data map[string]any) *bool {
	if value, ok := data["enabled"].(bool); ok {
		return boolPtr(value)
	}
	if value, ok := data["active"].(float64); ok {
		return boolPtr(value == 1)
	}
	return nil
}

func leaksSecret(raw []byte, secrets []string) bool {
	for _, secret := range secrets {
		if strings.TrimSpace(secret) != "" && bytes.Contains(raw, []byte(secret)) {
			return true
		}
	}
	return false
}

func decodeObject(raw []byte) (map[string]any, error) {
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("响应不是 JSON 对象")
	}
	return value, nil
}

func stringInput(input map[string]any, key string) string {
	value, _ := input[key].(string)
	return value
}

func boolInput(input map[string]any, key string) bool {
	value, _ := input[key].(bool)
	return value
}

func mapInput(input map[string]any, key string) map[string]any {
	value, _ := input[key].(map[string]any)
	if value == nil {
		return map[string]any{}
	}
	return value
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return fmt.Sprintf("%.0f", typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

func firstString(values ...any) string {
	for _, value := range values {
		if text := stringValue(value); text != "" {
			return text
		}
	}
	return ""
}

func jsonNumber(value string) any {
	if value == "" {
		return 0
	}
	return json.Number(value)
}
