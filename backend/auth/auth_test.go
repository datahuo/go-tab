package auth_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/app"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/mount"
	mountbuiltins "github.com/go-tab/go-tab/backend/mount/engines/builtins"
	"github.com/go-tab/go-tab/backend/product"
	querymodule "github.com/go-tab/go-tab/backend/query"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type fixture struct {
	db      *gorm.DB
	engine  *gin.Engine
	service *auth.Service
}

func setup(t *testing.T) fixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	if err := auth.SyncPermissions(db); err != nil {
		t.Fatal(err)
	}
	service, err := auth.NewService(db, auth.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.BootstrapAdmin("admin", "correct-horse-battery"); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external.db")
	ext, err := database.OpenSQLite(external)
	if err != nil {
		t.Fatal(err)
	}
	if err := ext.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY, name TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := ext.Exec("INSERT INTO records VALUES (1, 'alpha')").Error; err != nil {
		t.Fatal(err)
	}
	extSQL, _ := ext.DB()
	_ = extSQL.Close()
	for i, name := range []string{"source-one", "source-two"} {
		if err := db.Create(&datasource.DataSource{Name: name, Driver: "sqlite", DSN: external, Enabled: true}).Error; err != nil {
			t.Fatal(err)
		}
		_ = i
	}
	drivers, _ := datasourcebuiltins.NewRegistry()
	queries, err := querymodule.NewModule(db, querymodule.ServiceOptions{DriverRegistry: drivers})
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"query-one", "query-two"} {
		if _, err := queries.Service().Create(querymodule.WriteRequest{Name: name, DataSourceID: uint(i + 1), SQL: "SELECT * FROM records"}); err != nil {
			t.Fatal(err)
		}
	}
	sources, _ := datasource.NewModule(db, datasource.ServiceOptions{DriverRegistry: drivers, SourceUsage: queries.Service().SourceUsage})
	engines, _ := mountbuiltins.NewRegistry()
	mounts, _ := mount.NewModule(db, mount.ServiceOptions{EngineRegistry: engines})
	authModule, _ := auth.NewModule(db, auth.Options{})
	application, err := app.New(app.Options{Engine: gin.New(), Middleware: []gin.HandlerFunc{authModule.Middleware("/api/auth/login")}, Modules: []app.Module{authModule, sources, queries, mounts}})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{db: db, engine: application.Engine, service: service}
}

func request(t *testing.T, engine *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	return response
}

func login(t *testing.T, f fixture, username, password string) string {
	t.Helper()
	response := request(t, f.engine, http.MethodPost, "/api/auth/login", "", gin.H{"username": username, "password": password})
	if response.Code != http.StatusOK {
		t.Fatalf("login %s: %d %s", username, response.Code, response.Body.String())
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Token
}

func createUserWithGrants(t *testing.T, f fixture, username string, grants []auth.Grant) string {
	t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte("viewer-password-123"), bcrypt.MinCost)
	user := auth.User{Username: username, DisplayName: username, PasswordHash: string(hash), Enabled: true}
	if err := f.db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	role := auth.Role{Code: username, Name: username}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&auth.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	for _, grant := range grants {
		var permission auth.Permission
		if err := f.db.Where("code = ?", grant.Code).First(&permission).Error; err != nil {
			t.Fatal(err)
		}
		if err := f.db.Create(&auth.RolePermission{RoleID: role.ID, PermissionID: permission.ID, ResourceType: grant.ResourceType, ResourceID: grant.ResourceID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return login(t, f, username, "viewer-password-123")
}

func TestAuthenticationBoundaries(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/", "/assets/app.js", "/mounts"} {
		if response := request(t, f.engine, http.MethodGet, path, "", nil); response.Code == http.StatusUnauthorized {
			t.Fatalf("SPA path %s was blocked by authentication: %s", path, response.Body.String())
		}
	}
	for _, path := range []string{"/api/data-sources", "/api/queries", "/api/mounts", "/api/auth/users", "/api/auth/me"} {
		response := request(t, f.engine, http.MethodGet, path, "", nil)
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "unauthorized") {
			t.Fatalf("anonymous %s = %d %s", path, response.Code, response.Body.String())
		}
	}
	if response := request(t, f.engine, http.MethodGet, "/api/queries", "forged-token-that-is-long-enough", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("forged token = %d %s", response.Code, response.Body.String())
	}
	for _, credentials := range []gin.H{{"username": "missing", "password": "wrong-password"}, {"username": "admin", "password": "wrong-password"}} {
		response := request(t, f.engine, http.MethodPost, "/api/auth/login", "", credentials)
		if response.Code != http.StatusUnauthorized || response.Body.String() != `{"code":"invalid_credentials","message":"用户名或密码错误"}` {
			t.Fatalf("bad login = %d %s", response.Code, response.Body.String())
		}
	}
	token := login(t, f, "admin", "correct-horse-battery")
	if response := request(t, f.engine, http.MethodGet, "/api/auth/me", token, nil); response.Code != 200 || strings.Contains(response.Body.String(), "password") {
		t.Fatalf("me = %d %s", response.Code, response.Body.String())
	}
	if response := request(t, f.engine, http.MethodPost, "/api/auth/logout", token, nil); response.Code != 204 {
		t.Fatal(response.Body.String())
	}
	if response := request(t, f.engine, http.MethodGet, "/api/queries", token, nil); response.Code != 401 {
		t.Fatalf("revoked token = %d", response.Code)
	}
	expired := login(t, f, "admin", "correct-horse-battery")
	if err := f.db.Exec("UPDATE sessions SET expires_at = 0 WHERE revoked_at IS NULL").Error; err != nil {
		t.Fatal(err)
	}
	var session auth.Session
	if err := f.db.Where("token_hash = ?", auth.TokenHash(expired)).First(&session).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Authenticate(expired); err == nil {
		t.Fatal("expired session accepted")
	}
	var user auth.User
	if err := f.db.Where("username = ?", "admin").First(&user).Error; err != nil {
		t.Fatal(err)
	}
	user.Enabled = false
	if err := f.db.Save(&user).Error; err != nil {
		t.Fatal(err)
	}
	if response := request(t, f.engine, http.MethodPost, "/api/auth/login", "", gin.H{"username": "admin", "password": "correct-horse-battery"}); response.Code != http.StatusForbidden {
		t.Fatalf("disabled login = %d %s", response.Code, response.Body.String())
	}
}

func TestRolePermissionsAndResourceBoundaries(t *testing.T) {
	f := setup(t)
	var grants []auth.Grant
	for _, code := range []string{"datasource.read", "query.read", "mount.read"} {
		grants = append(grants, auth.Grant{Code: code})
	}
	viewer := createUserWithGrants(t, f, "viewer", grants)
	for _, test := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/queries", nil},
		{http.MethodGet, "/api/data-sources", nil},
		{http.MethodGet, "/api/mounts", nil},
	} {
		if response := request(t, f.engine, test.method, test.path, viewer, test.body); response.Code != 200 {
			t.Fatalf("viewer %s = %d %s", test.path, response.Code, response.Body.String())
		}
	}
	for _, test := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/queries", gin.H{"name": "x", "data_source_id": 1, "sql": "SELECT 1"}},
		{http.MethodPost, "/api/queries/1/execute", gin.H{"params": gin.H{}}},
		{http.MethodDelete, "/api/data-sources/1", nil},
		{http.MethodPost, "/api/auth/users", gin.H{}},
		{http.MethodGet, "/api/auth/users", nil},
		{http.MethodGet, "/api/auth/roles", nil},
	} {
		response := request(t, f.engine, test.method, test.path, viewer, test.body)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "forbidden") {
			t.Fatalf("viewer %s %s = %d %s", test.method, test.path, response.Code, response.Body.String())
		}
	}
	admin := login(t, f, "admin", "correct-horse-battery")
	roleBody := gin.H{"code": "query-one-reader", "name": "查询一读取", "permissions": []gin.H{
		{"permission_id": permissionID(t, f, "query.read"), "resource_type": "query", "resource_id": 1},
		{"permission_id": permissionID(t, f, "query.execute"), "resource_type": "query", "resource_id": 1},
		{"permission_id": permissionID(t, f, "datasource.read"), "resource_type": "datasource", "resource_id": 1},
	}}
	if response := request(t, f.engine, http.MethodPost, "/api/auth/roles", admin, roleBody); response.Code != 201 {
		t.Fatalf("create role = %d %s", response.Code, response.Body.String())
	}
	var role auth.Role
	if err := f.db.Where("code = ?", "query-one-reader").First(&role).Error; err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("scoped-password-123"), bcrypt.MinCost)
	user := auth.User{Username: "scoped", DisplayName: "scoped", PasswordHash: string(hash), Enabled: true}
	if err := f.db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&auth.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	scoped := login(t, f, "scoped", "scoped-password-123")
	if response := request(t, f.engine, http.MethodGet, "/api/queries", scoped, nil); response.Code != 200 || strings.Contains(response.Body.String(), "query-two") || !strings.Contains(response.Body.String(), "query-one") {
		t.Fatalf("scoped list = %d %s", response.Code, response.Body.String())
	}
	if response := request(t, f.engine, http.MethodGet, "/api/data-sources", scoped, nil); response.Code != 200 || strings.Contains(response.Body.String(), "source-two") || !strings.Contains(response.Body.String(), "source-one") {
		t.Fatalf("scoped sources = %d %s", response.Code, response.Body.String())
	}
	if response := request(t, f.engine, http.MethodPost, "/api/queries/1/execute", scoped, gin.H{"params": gin.H{}}); response.Code != 200 {
		t.Fatalf("scoped execute = %d %s", response.Code, response.Body.String())
	}
	for _, path := range []string{"/api/queries/2", "/api/data-sources/2"} {
		if response := request(t, f.engine, http.MethodGet, path, scoped, nil); response.Code != 403 {
			t.Fatalf("cross-scope %s = %d %s", path, response.Code, response.Body.String())
		}
	}
	if response := request(t, f.engine, http.MethodPost, "/api/queries/2/execute", scoped, gin.H{"params": gin.H{}}); response.Code != 403 {
		t.Fatalf("cross-scope execute = %d %s", response.Code, response.Body.String())
	}
}

func TestIdentityUsesEmptyArraysForUnassignedAccess(t *testing.T) {
	f := setup(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("unassigned-password-123"), bcrypt.MinCost)
	user := auth.User{Username: "unassigned", DisplayName: "unassigned", PasswordHash: string(hash), Enabled: true}
	if err := f.db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	scopedToken := createUserWithGrants(t, f, "role-without-grants", nil)

	for _, test := range []struct {
		name     string
		username string
		password string
		token    string
		roles    []string
	}{
		{name: "no roles", username: "unassigned", password: "unassigned-password-123", roles: []string{}},
		{name: "role without grants", username: "role-without-grants", password: "viewer-password-123", token: scopedToken, roles: []string{"role-without-grants"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			type identityContract struct {
				Roles        []string `json:"roles"`
				Capabilities []string `json:"capabilities"`
			}
			assertIdentity := func(t *testing.T, data []byte, wantRoles []string) {
				t.Helper()
				var identity identityContract
				if err := json.Unmarshal(data, &identity); err != nil {
					t.Fatal(err)
				}
				if identity.Roles == nil || !reflect.DeepEqual(identity.Roles, wantRoles) {
					t.Fatalf("roles = %#v, want %#v", identity.Roles, wantRoles)
				}
				if identity.Capabilities == nil || len(identity.Capabilities) != 0 {
					t.Fatalf("capabilities = %#v, want empty array", identity.Capabilities)
				}
			}

			response := request(t, f.engine, http.MethodPost, "/api/auth/login", "", gin.H{"username": test.username, "password": test.password})
			if response.Code != http.StatusOK {
				t.Fatalf("login = %d %s", response.Code, response.Body.String())
			}
			var loginResult struct {
				Token    string           `json:"token"`
				Identity identityContract `json:"identity"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &loginResult); err != nil {
				t.Fatal(err)
			}
			if loginResult.Identity.Roles == nil || !reflect.DeepEqual(loginResult.Identity.Roles, test.roles) {
				t.Fatalf("login roles = %#v, want %#v", loginResult.Identity.Roles, test.roles)
			}
			if loginResult.Identity.Capabilities == nil || len(loginResult.Identity.Capabilities) != 0 {
				t.Fatalf("login capabilities = %#v, want empty array", loginResult.Identity.Capabilities)
			}

			token := loginResult.Token
			if test.token != "" {
				token = test.token
			}
			response = request(t, f.engine, http.MethodGet, "/api/auth/me", token, nil)
			if response.Code != http.StatusOK {
				t.Fatalf("me = %d %s", response.Code, response.Body.String())
			}
			assertIdentity(t, response.Body.Bytes(), test.roles)
		})
	}
}

func permissionID(t *testing.T, f fixture, code string) uint {
	t.Helper()
	var permission auth.Permission
	if err := f.db.Where("code = ?", code).First(&permission).Error; err != nil {
		t.Fatal(err)
	}
	return permission.ID
}

func TestLastAdministratorAndBuiltinRoleProtection(t *testing.T) {
	f := setup(t)
	token := login(t, f, "admin", "correct-horse-battery")
	var admin auth.User
	if err := f.db.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	var adminRole auth.Role
	if err := f.db.Where("code = ?", "admin").First(&adminRole).Error; err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/auth/users/" + strconv.Itoa(int(admin.ID)), gin.H{"username": "admin", "display_name": "管理员", "enabled": false, "role_ids": []uint{adminRole.ID}}},
		{http.MethodPut, "/api/auth/users/" + strconv.Itoa(int(admin.ID)), gin.H{"username": "admin", "display_name": "管理员", "enabled": true, "role_ids": []uint{}}},
		{http.MethodPut, "/api/auth/roles/" + strconv.Itoa(int(adminRole.ID)), gin.H{"code": "admin", "name": "管理员", "permissions": []any{}}},
	} {
		response := request(t, f.engine, test.method, test.path, token, test.body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s %s = %d %s", test.method, test.path, response.Code, response.Body.String())
		}
	}
	if err := f.db.First(&admin, admin.ID).Error; err != nil || !admin.Enabled {
		t.Fatalf("administrator was disabled: %+v, %v", admin, err)
	}
	var roleCount int64
	if err := f.db.Model(&auth.UserRole{}).Where("user_id = ?", admin.ID).Count(&roleCount).Error; err != nil || roleCount != 1 {
		t.Fatalf("administrator roles changed: %d, %v", roleCount, err)
	}
	var sessionCount int64
	if err := f.db.Model(&auth.Session{}).Where("user_id = ?", admin.ID).Count(&sessionCount).Error; err != nil || sessionCount != 1 {
		t.Fatalf("administrator session changed: %d, %v", sessionCount, err)
	}
}

func TestResetAdminPasswordRevokesSessionsAndRejectsNonAdmin(t *testing.T) {
	f := setup(t)
	oldToken := login(t, f, "admin", "correct-horse-battery")

	if err := f.service.ResetAdminPassword("admin", "short"); err == nil {
		t.Fatal("expected weak password rejection")
	}
	if err := f.service.ResetAdminPassword("ghost", "rotated-horse-battery"); err == nil {
		t.Fatal("expected unknown user rejection")
	}

	viewerRole := auth.Role{Code: "reader", Name: "只读"}
	if err := f.db.Create(&viewerRole).Error; err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse-battery"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	viewer := auth.User{Username: "reader", DisplayName: "只读", PasswordHash: string(hash), Enabled: true}
	if err := f.db.Create(&viewer).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&auth.UserRole{UserID: viewer.ID, RoleID: viewerRole.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.service.ResetAdminPassword("reader", "rotated-horse-battery"); err == nil {
		t.Fatal("expected non-admin rejection")
	}

	if err := f.service.ResetAdminPassword(" ADMIN ", "rotated-horse-battery"); err != nil {
		t.Fatalf("reset admin password: %v", err)
	}
	if _, _, err := f.service.Login("admin", "correct-horse-battery"); err == nil {
		t.Fatal("old password still accepted after reset")
	}
	if _, err := f.service.Authenticate(oldToken); err == nil {
		t.Fatal("old session still valid after reset")
	}
	newToken, _, err := f.service.Login("admin", "rotated-horse-battery")
	if err != nil || newToken == "" {
		t.Fatalf("login with rotated password: %q, %v", newToken, err)
	}
	var sessionCount int64
	if err := f.db.Model(&auth.Session{}).Where("user_id != ?", 0).Count(&sessionCount).Error; err != nil || sessionCount != 1 {
		t.Fatalf("expected only the new session to remain: %d, %v", sessionCount, err)
	}
}

func TestAuthSchemaAndPasswordRedaction(t *testing.T) {
	f := setup(t)
	for _, test := range []struct {
		model   interface{}
		table   string
		columns []string
	}{
		{&auth.User{}, "users", []string{"id", "username", "display_name", "password_hash", "enabled", "created_at", "updated_at"}},
		{&auth.Role{}, "roles", []string{"id", "code", "name", "description", "created_at", "updated_at"}},
		{&auth.Permission{}, "permissions", []string{"id", "code", "name", "description"}},
		{&auth.UserRole{}, "user_roles", []string{"user_id", "role_id"}},
		{&auth.RolePermission{}, "role_permissions", []string{"role_id", "permission_id", "resource_type", "resource_id"}},
		{&auth.Session{}, "sessions", []string{"id", "user_id", "token_hash", "expires_at", "revoked_at", "created_at"}},
	} {
		if !f.db.Migrator().HasTable(test.table) {
			t.Fatalf("missing table %s", test.table)
		}
		columns, err := f.db.Migrator().ColumnTypes(test.model)
		if err != nil {
			t.Fatal(err)
		}
		if len(columns) != len(test.columns) {
			t.Fatalf("%s columns = %d, want %d", test.table, len(columns), len(test.columns))
		}
		for i, column := range columns {
			if column.Name() != test.columns[i] {
				t.Fatalf("%s column %d = %s, want %s", test.table, i, column.Name(), test.columns[i])
			}
		}
	}
	var user auth.User
	if err := f.db.Where("username = ?", "admin").First(&user).Error; err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(user)
	if bytes.Contains(data, []byte("password_hash")) || bytes.Contains(data, []byte(user.PasswordHash)) {
		t.Fatalf("password leaked: %s", data)
	}
	response := request(t, f.engine, http.MethodPost, "/api/auth/login", "", gin.H{"username": "admin", "password": "correct-horse-battery"})
	if strings.Contains(response.Body.String(), user.PasswordHash) || strings.Contains(response.Body.String(), "correct-horse-battery") {
		t.Fatal("login leaked credentials")
	}
}
