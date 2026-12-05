package auth

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Module struct{ service *Service }

func NewModule(db *gorm.DB, options Options) (*Module, error) {
	service, err := NewService(db, options)
	if err != nil {
		return nil, err
	}
	return &Module{service: service}, nil
}
func (m *Module) Name() string                              { return "auth" }
func (m *Module) Service() *Service                         { return m.service }
func (m *Module) Middleware(skip ...string) gin.HandlerFunc { return m.service.Guard(skip...) }

func (m *Module) RegisterRoutes(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("Gin 引擎未初始化")
	}
	api := engine.Group("/api")
	api.POST("/auth/login", m.login)
	api.POST("/auth/logout", m.logout)
	api.GET("/auth/me", m.me)
	managed := api.Group("", Require("auth.manage", ""))
	managed.GET("/auth/permissions", m.permissions)
	managed.GET("/auth/users", m.users)
	managed.POST("/auth/users", m.createUser)
	managed.PUT("/auth/users/:id", m.updateUser)
	managed.GET("/auth/roles", m.roles)
	managed.POST("/auth/roles", m.createRole)
	managed.PUT("/auth/roles/:id", m.updateRole)
	return nil
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type roleRequest struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Permissions []struct {
		PermissionID uint   `json:"permission_id"`
		ResourceType string `json:"resource_type"`
		ResourceID   uint   `json:"resource_id"`
	} `json:"permissions"`
}
type userView struct {
	User
	RoleIDs []uint `json:"role_ids"`
}

type userRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	Enabled     *bool  `json:"enabled"`
	RoleIDs     []uint `json:"role_ids"`
}

func (m *Module) login(c *gin.Context) {
	var request loginRequest
	if c.ShouldBindJSON(&request) != nil {
		writeAuthError(c, &ValidationError{Message: "请求 JSON 无效"}, http.StatusBadRequest, "invalid_request")
		return
	}
	token, identity, err := m.service.Login(request.Username, request.Password)
	if err != nil {
		status, code := http.StatusUnauthorized, "invalid_credentials"
		if errors.Is(err, ErrDisabled) {
			status, code = http.StatusForbidden, "user_disabled"
		}
		writeAuthError(c, err, status, code)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "identity": identityView(identity)})
}
func (m *Module) logout(c *gin.Context) {
	header := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
	if err := m.service.Logout(header); err != nil {
		writeAuthError(c, err, http.StatusInternalServerError, "internal_error")
		return
	}
	c.Status(http.StatusNoContent)
}
func (m *Module) me(c *gin.Context) {
	identity, _ := Current(c)
	c.JSON(http.StatusOK, identityView(identity))
}
func (m *Module) permissions(c *gin.Context) {
	var items []Permission
	if err := m.service.silent().Order("code").Find(&items).Error; err != nil {
		writeAuthError(c, err, http.StatusInternalServerError, "internal_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
func (m *Module) users(c *gin.Context) {
	var items []User
	if err := m.service.silent().Order("username").Find(&items).Error; err != nil {
		writeAuthError(c, err, http.StatusInternalServerError, "internal_error")
		return
	}
	views := make([]userView, 0, len(items))
	for _, user := range items {
		roleIDs, err := m.service.userRoleIDs(user.ID)
		if err != nil {
			writeAuthError(c, err, http.StatusInternalServerError, "internal_error")
			return
		}
		views = append(views, userView{User: user, RoleIDs: roleIDs})
	}
	c.JSON(http.StatusOK, gin.H{"items": views})
}
func (m *Module) createUser(c *gin.Context) {
	var request userRequest
	if c.ShouldBindJSON(&request) != nil {
		writeAuthError(c, &ValidationError{Message: "请求 JSON 无效"}, http.StatusBadRequest, "invalid_request")
		return
	}
	view, err := m.service.createUser(request)
	if err != nil {
		writeAuthError(c, err, http.StatusBadRequest, "invalid_request")
		return
	}
	c.JSON(http.StatusCreated, userView{User: view, RoleIDs: request.RoleIDs})
}
func (m *Module) updateUser(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request userRequest
	if c.ShouldBindJSON(&request) != nil {
		writeAuthError(c, &ValidationError{Message: "请求 JSON 无效"}, http.StatusBadRequest, "invalid_request")
		return
	}
	identity, _ := Current(c)
	view, err := m.service.updateUser(identity.UserID, id, request)
	if err != nil {
		status, code := http.StatusBadRequest, "invalid_request"
		if errors.Is(err, ErrNotFound) {
			status, code = http.StatusNotFound, "not_found"
		}
		if errors.Is(err, ErrConflict) {
			status, code = http.StatusConflict, "conflict"
		}
		writeAuthError(c, err, status, code)
		return
	}
	c.JSON(http.StatusOK, userView{User: view, RoleIDs: request.RoleIDs})
}
func (m *Module) roles(c *gin.Context) {
	var items []Role
	if err := m.service.silent().Order("code").Find(&items).Error; err != nil {
		writeAuthError(c, err, http.StatusInternalServerError, "internal_error")
		return
	}
	for i := range items {
		if err := m.service.silent().Where("role_id = ?", items[i].ID).Find(&items[i].Permissions).Error; err != nil {
			writeAuthError(c, err, http.StatusInternalServerError, "internal_error")
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
func (m *Module) createRole(c *gin.Context) {
	var request roleRequest
	if c.ShouldBindJSON(&request) != nil {
		writeAuthError(c, &ValidationError{Message: "请求 JSON 无效"}, http.StatusBadRequest, "invalid_request")
		return
	}
	role, err := m.service.saveRole(0, request)
	if err != nil {
		status, code := http.StatusBadRequest, "invalid_request"
		if errors.Is(err, ErrConflict) {
			status, code = http.StatusConflict, "conflict"
		}
		writeAuthError(c, err, status, code)
		return
	}
	c.JSON(http.StatusCreated, role)
}
func (m *Module) updateRole(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var request roleRequest
	if c.ShouldBindJSON(&request) != nil {
		writeAuthError(c, &ValidationError{Message: "请求 JSON 无效"}, http.StatusBadRequest, "invalid_request")
		return
	}
	role, err := m.service.saveRole(id, request)
	if err != nil {
		status, code := http.StatusBadRequest, "invalid_request"
		if errors.Is(err, ErrNotFound) {
			status, code = http.StatusNotFound, "not_found"
		}
		if errors.Is(err, ErrConflict) {
			status, code = http.StatusConflict, "conflict"
		}
		writeAuthError(c, err, status, code)
		return
	}
	c.JSON(http.StatusOK, role)
}

func (s *Service) createUser(request userRequest) (User, error) {
	username := strings.ToLower(strings.TrimSpace(request.Username))
	if username == "" || len(username) > 80 || strings.TrimSpace(request.DisplayName) == "" {
		return User{}, &ValidationError{Message: "用户名和显示名称不能为空"}
	}
	if err := ValidatePassword(request.Password); err != nil {
		return User{}, err
	}
	if err := s.validateRoles(request.RoleIDs); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, errors.New("生成密码哈希失败")
	}
	user := User{Username: username, DisplayName: strings.TrimSpace(request.DisplayName), PasswordHash: string(hash), Enabled: request.Enabled == nil || *request.Enabled}
	err = s.silent().Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			if unique(err) {
				return ErrConflict
			}
			return errors.New("创建用户失败")
		}
		return replaceUserRoles(tx, user.ID, request.RoleIDs)
	})
	return user, err
}
func (s *Service) updateUser(actorID, id uint, request userRequest) (User, error) {
	var user User
	if err := s.silent().First(&user, id).Error; err != nil {
		return User{}, ErrNotFound
	}
	username := strings.ToLower(strings.TrimSpace(request.Username))
	if username == "" || len(username) > 80 || strings.TrimSpace(request.DisplayName) == "" {
		return User{}, &ValidationError{Message: "用户名和显示名称不能为空"}
	}
	if err := s.validateRoles(request.RoleIDs); err != nil {
		return User{}, err
	}
	if actorID == id {
		enabled := request.Enabled == nil || *request.Enabled
		manages, err := s.rolesManage(request.RoleIDs)
		if err != nil {
			return User{}, err
		}
		if !enabled || !manages {
			managers, err := s.managerCount()
			if err != nil {
				return User{}, errors.New("检查管理员数量失败")
			}
			if managers <= 1 {
				return User{}, &ValidationError{Message: "不能停用或移除最后一个管理员"}
			}
		}
	}
	updates := map[string]any{"username": username, "display_name": strings.TrimSpace(request.DisplayName), "enabled": request.Enabled == nil || *request.Enabled}
	if request.Password != "" {
		if err := ValidatePassword(request.Password); err != nil {
			return User{}, err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
		if err != nil {
			return User{}, errors.New("生成密码哈希失败")
		}
		updates["password_hash"] = string(hash)
		if err := s.silent().Model(&Session{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", s.now()).Error; err != nil {
			return User{}, errors.New("吊销会话失败")
		}
	}
	err := s.silent().Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&User{}).Where("id = ?", id).Updates(updates)
		if result.Error != nil {
			if unique(result.Error) {
				return ErrConflict
			}
			return errors.New("更新用户失败")
		}
		return replaceUserRoles(tx, id, request.RoleIDs)
	})
	if err == nil {
		user.Username, user.DisplayName = username, updates["display_name"].(string)
		user.Enabled = updates["enabled"].(bool)
	}
	return user, err
}
func (s *Service) rolesManage(ids []uint) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	var count int64
	err := s.silent().Table("role_permissions").
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("permissions.code = ? AND role_permissions.role_id IN ?", "auth.manage", ids).Count(&count).Error
	return count > 0, err
}

func (s *Service) managerCount() (int64, error) {
	var count int64
	err := s.silent().Table("users").
		Joins("JOIN user_roles ON user_roles.user_id = users.id").
		Joins("JOIN role_permissions ON role_permissions.role_id = user_roles.role_id").
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("users.enabled = ? AND permissions.code = ?", true, "auth.manage").
		Distinct("users.id").Count(&count).Error
	return count, err
}

func (s *Service) userRoleIDs(userID uint) ([]uint, error) {
	var ids []uint
	err := s.silent().Model(&UserRole{}).Where("user_id = ?", userID).Order("role_id").Pluck("role_id", &ids).Error
	if ids == nil {
		ids = []uint{}
	}
	return ids, err
}

func (s *Service) validateRoles(ids []uint) error {
	seen := map[uint]bool{}
	for _, id := range ids {
		if id == 0 || seen[id] {
			return &ValidationError{Message: "角色 ID 无效或重复"}
		}
		seen[id] = true
		var count int64
		if err := s.silent().Model(&Role{}).Where("id = ?", id).Count(&count).Error; err != nil || count == 0 {
			return &ValidationError{Message: "角色不存在"}
		}
	}
	return nil
}
func replaceUserRoles(tx *gorm.DB, userID uint, ids []uint) error {
	if err := tx.Where("user_id = ?", userID).Delete(&UserRole{}).Error; err != nil {
		return errors.New("更新用户角色失败")
	}
	for _, id := range ids {
		if err := tx.Create(&UserRole{UserID: userID, RoleID: id}).Error; err != nil {
			return errors.New("更新用户角色失败")
		}
	}
	return nil
}
func (s *Service) saveRole(id uint, request roleRequest) (Role, error) {
	code := strings.ToLower(strings.TrimSpace(request.Code))
	if code == "" || len(code) > 80 || strings.TrimSpace(request.Name) == "" {
		return Role{}, &ValidationError{Message: "角色代码和名称不能为空"}
	}
	var permissionIDs []uint
	for _, grant := range request.Permissions {
		if grant.PermissionID == 0 {
			return Role{}, &ValidationError{Message: "权限 ID 无效"}
		}
		switch grant.ResourceType {
		case "":
			if grant.ResourceID != 0 {
				return Role{}, &ValidationError{Message: "域级权限不能指定资源 ID"}
			}
		case "datasource", "query", "mount":
			if grant.ResourceID == 0 {
				return Role{}, &ValidationError{Message: "资源权限必须指定资源 ID"}
			}
		default:
			return Role{}, &ValidationError{Message: "资源类型无效"}
		}
		permissionIDs = append(permissionIDs, grant.PermissionID)
	}
	var count int64
	query := s.silent().Model(&Permission{}).Where("id IN ?", permissionIDs)
	if err := query.Count(&count).Error; err != nil || count != int64(len(permissionIDs)) {
		return Role{}, &ValidationError{Message: "权限不存在或重复"}
	}
	if id != 0 {
		var existing Role
		if err := s.silent().First(&existing, id).Error; err != nil {
			return Role{}, ErrNotFound
		}
		if existing.Code == "admin" {
			return Role{}, &ValidationError{Message: "系统内置管理员角色不可修改"}
		}
	}
	role := Role{ID: id, Code: code, Name: strings.TrimSpace(request.Name), Description: strings.TrimSpace(request.Description)}
	err := s.silent().Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			if err := tx.Create(&role).Error; err != nil {
				if unique(err) {
					return ErrConflict
				}
				return errors.New("创建角色失败")
			}
		} else {
			if err := tx.First(&Role{}, id).Error; err != nil {
				return ErrNotFound
			}
			if err := tx.Model(&Role{}).Where("id = ?", id).Updates(map[string]any{"name": role.Name, "description": role.Description}).Error; err != nil {
				return errors.New("更新角色失败")
			}
		}
		if err := tx.Where("role_id = ?", role.ID).Delete(&RolePermission{}).Error; err != nil {
			return errors.New("更新角色权限失败")
		}
		for _, grant := range request.Permissions {
			if err := tx.Create(&RolePermission{RoleID: role.ID, PermissionID: grant.PermissionID, ResourceType: grant.ResourceType, ResourceID: grant.ResourceID}).Error; err != nil {
				return errors.New("更新角色权限失败")
			}
		}
		return nil
	})
	return role, err
}
func identityView(identity Identity) gin.H {
	roles := append([]string{}, identity.Roles...)
	return gin.H{"user_id": identity.UserID, "username": identity.Username, "display_name": identity.DisplayName, "roles": roles, "capabilities": capabilityCodes(identity)}
}
func capabilityCodes(identity Identity) []string {
	seen := map[string]bool{}
	codes := make([]string, 0, len(identity.Grants))
	for _, grant := range identity.Grants {
		if !seen[grant.Code] {
			seen[grant.Code] = true
			codes = append(codes, grant.Code)
		}
	}
	return codes
}
func pathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || id > uint64(^uint(0)>>1) {
		writeAuthError(c, &ValidationError{Message: "资源 ID 无效"}, http.StatusBadRequest, "invalid_request")
		return 0, false
	}
	return uint(id), true
}
func writeAuthError(c *gin.Context, err error, status int, code string) {
	var validation *ValidationError
	message := "服务暂时无法完成该操作"
	if errors.As(err, &validation) || errors.Is(err, ErrInvalidCredentials) || errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrDisabled) {
		message = err.Error()
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}
