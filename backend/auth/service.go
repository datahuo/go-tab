package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var (
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	ErrDisabled           = errors.New("用户已停用")
	ErrSessionInvalid     = errors.New("会话无效或已过期")
	ErrConflict           = errors.New("记录已存在")
	ErrNotFound           = errors.New("记录不存在")
)

type Options struct {
	SessionTTL time.Duration
	Now        func() time.Time
}

type Service struct {
	db         *gorm.DB
	sessionTTL time.Duration
	now        func() time.Time
}

type Identity struct {
	UserID      uint     `json:"user_id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
	Grants      []Grant  `json:"-"`
}

type Grant struct {
	Code         string `json:"code"`
	ResourceType string `json:"resource_type"`
	ResourceID   uint   `json:"resource_id"`
}

func (i Identity) Has(code string) bool {
	for _, grant := range i.Grants {
		if grant.Code == code && grant.ResourceType == "" {
			return true
		}
	}
	return false
}
func (i Identity) HasAny(code string) bool {
	for _, grant := range i.Grants {
		if grant.Code == code {
			return true
		}
	}
	return false
}
func (i Identity) Allowed(code, resourceType string, resourceID uint) bool {
	if resourceType == "" || resourceID == 0 {
		return i.Has(code)
	}
	for _, grant := range i.Grants {
		if grant.Code == code && (grant.ResourceType == "" || grant.ResourceType == resourceType && grant.ResourceID == resourceID) {
			return true
		}
	}
	return false
}

func NewService(db *gorm.DB, options Options) (*Service, error) {
	if db == nil {
		return nil, errors.New("认证数据库未初始化")
	}
	if options.SessionTTL == 0 {
		options.SessionTTL = 12 * time.Hour
	}
	if options.SessionTTL < time.Minute || options.SessionTTL > 7*24*time.Hour {
		return nil, errors.New("会话有效期必须在 1 分钟到 7 天之间")
	}
	if options.Now == nil {
		options.Now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{db: db, sessionTTL: options.SessionTTL, now: options.Now}, nil
}

func (s *Service) silent() *gorm.DB {
	return s.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

// SyncPermissions 只补充权限目录，不改动用户或角色授权。additional 用于可选增量模块。
func SyncPermissions(db *gorm.DB, additional ...Permission) error {
	permissions := append([]Permission(nil), PermissionCatalog...)
	permissions = append(permissions, additional...)
	for _, permission := range permissions {
		result := db.Where("code = ?", permission.Code).FirstOrCreate(&permission)
		if result.Error != nil {
			return errors.New("初始化权限目录失败")
		}
	}
	return nil
}

// SyncAdminPermissions 确保既有内置管理员获得新增权限目录，不修改其他角色授权。
func SyncAdminPermissions(db *gorm.DB, additional ...Permission) error {
	if err := SyncPermissions(db, additional...); err != nil {
		return err
	}
	var admin Role
	if err := db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}).Where("code = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return errors.New("读取管理员角色失败")
	}
	var permissions []Permission
	if err := db.Order("code").Find(&permissions).Error; err != nil {
		return errors.New("读取权限目录失败")
	}
	for _, permission := range permissions {
		result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&RolePermission{RoleID: admin.ID, PermissionID: permission.ID})
		if result.Error != nil {
			return errors.New("同步管理员权限失败")
		}
	}
	return nil
}

func ValidatePassword(password string) error {
	if len(password) < 12 || len(password) > 128 {
		return errors.New("密码长度必须为 12–128 个字符")
	}
	return nil
}

func (s *Service) BootstrapAdmin(username, password string) error {
	if err := SyncPermissions(s.db); err != nil {
		return err
	}
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" || len(username) > 80 {
		return errors.New("管理员用户名无效")
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	var count int64
	if err := s.silent().Model(&User{}).Count(&count).Error; err != nil {
		return errors.New("检查用户失败")
	}
	if count != 0 {
		return errors.New("系统已存在用户，不能重复初始化管理员")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("生成密码哈希失败")
	}
	return s.silent().Transaction(func(tx *gorm.DB) error {
		admin := Role{Code: "admin", Name: "管理员", Description: "完整管理权限"}
		if err := tx.Create(&admin).Error; err != nil {
			return errors.New("创建管理员角色失败")
		}
		user := User{Username: username, DisplayName: "管理员", PasswordHash: string(hash), Enabled: true}
		if err := tx.Create(&user).Error; err != nil {
			return errors.New("创建管理员失败")
		}
		if err := tx.Create(&UserRole{UserID: user.ID, RoleID: admin.ID}).Error; err != nil {
			return errors.New("分配管理员角色失败")
		}
		var permissions []Permission
		if err := tx.Find(&permissions).Error; err != nil {
			return errors.New("读取权限目录失败")
		}
		for _, permission := range permissions {
			if err := tx.Create(&RolePermission{RoleID: admin.ID, PermissionID: permission.ID}).Error; err != nil {
				return errors.New("分配管理员权限失败")
			}
		}
		return nil
	})
}

// ResetAdminPassword 重置已存在管理员的口令并吊销其全部会话，供本地运维 CLI 使用；
// 不提供 API 入口，避免成为远程攻击面。仅限拥有 admin 角色的用户。
func (s *Service) ResetAdminPassword(username, password string) error {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return errors.New("用户名不能为空")
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	var user User
	if err := s.silent().Where("username = ?", username).First(&user).Error; err != nil {
		return errors.New("用户不存在")
	}
	var adminCount int64
	if err := s.silent().Model(&UserRole{}).
		Joins("JOIN roles ON roles.id = user_roles.role_id").
		Where("user_roles.user_id = ? AND roles.code = ?", user.ID, "admin").
		Count(&adminCount).Error; err != nil {
		return errors.New("读取用户角色失败")
	}
	if adminCount == 0 {
		return errors.New("只能重置管理员角色的用户口令")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("生成密码哈希失败")
	}
	return s.silent().Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&User{}).Where("id = ?", user.ID).Update("password_hash", string(hash)).Error; err != nil {
			return errors.New("重置口令失败")
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&Session{}).Error; err != nil {
			return errors.New("吊销旧会话失败")
		}
		return nil
	})
}

func (s *Service) Login(username, password string) (string, Identity, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	var user User
	if err := s.silent().Where("username = ?", username).First(&user).Error; err != nil {
		// 对不存在的用户执行同等成本哈希，避免明显的时间差。
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"), []byte(password))
		return "", Identity{}, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return "", Identity{}, ErrInvalidCredentials
	}
	if !user.Enabled {
		return "", Identity{}, ErrDisabled
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", Identity{}, errors.New("生成会话失败")
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	session := Session{UserID: user.ID, TokenHash: TokenHash(token), ExpiresAt: s.now().Add(s.sessionTTL).Unix()}
	if err := s.silent().Create(&session).Error; err != nil {
		return "", Identity{}, errors.New("保存会话失败")
	}
	identity, err := s.Identity(user.ID)
	if err != nil {
		return "", Identity{}, err
	}
	return token, identity, nil
}

func (s *Service) Authenticate(token string) (Identity, error) {
	if len(token) < 32 || len(token) > 256 {
		return Identity{}, ErrSessionInvalid
	}
	var session Session
	if err := s.silent().Where("token_hash = ? AND revoked_at IS NULL", TokenHash(token)).First(&session).Error; err != nil {
		return Identity{}, ErrSessionInvalid
	}
	// 过期时间使用 Unix 秒，避免 SQLite 时间序列化的时区差异。
	if session.ExpiresAt <= s.now().Unix() {
		return Identity{}, ErrSessionInvalid
	}
	var user User
	if err := s.silent().First(&user, session.UserID).Error; err != nil || !user.Enabled {
		return Identity{}, ErrSessionInvalid
	}
	return s.Identity(user.ID)
}

func (s *Service) Logout(token string) error {
	result := s.silent().Model(&Session{}).Where("token_hash = ? AND revoked_at IS NULL", TokenHash(token)).Update("revoked_at", s.now())
	if result.Error != nil {
		return errors.New("吊销会话失败")
	}
	return nil
}

func (s *Service) Identity(userID uint) (Identity, error) {
	var user User
	if err := s.silent().First(&user, userID).Error; err != nil {
		return Identity{}, ErrNotFound
	}
	identity := Identity{UserID: user.ID, Username: user.Username, DisplayName: user.DisplayName}
	var roles []Role
	if err := s.silent().Joins("JOIN user_roles ON user_roles.role_id = roles.id").Where("user_roles.user_id = ?", user.ID).Order("roles.code").Find(&roles).Error; err != nil {
		return Identity{}, errors.New("读取角色失败")
	}
	for _, role := range roles {
		identity.Roles = append(identity.Roles, role.Code)
		var rows []Grant
		if err := s.silent().Table("role_permissions").Select("permissions.code, role_permissions.resource_type, role_permissions.resource_id").
			Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").Where("role_permissions.role_id = ?", role.ID).Scan(&rows).Error; err != nil {
			return Identity{}, errors.New("读取权限失败")
		}
		identity.Grants = append(identity.Grants, rows...)
	}
	return identity, nil
}

func SchemaSet() database.Set {
	models := []interface{}{
		&User{}, &Role{}, &Permission{}, &UserRole{}, &RolePermission{}, &Session{},
	}
	return database.Set{
		Namespace: database.Core,
		Version:   4,
		Models:    models,
		Steps: []database.MigrationStep{
			{Version: 1, Name: "prepare authentication schema"},
			{Version: 2, Name: "prepare authentication schema"},
			{Version: 3, Name: "prepare authentication schema"},
			{Version: 4, Name: "create authentication tables", Models: models},
		},
		Finalize: func(db *gorm.DB) error { return SyncPermissions(db) },
	}
}

func unique(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var coded interface{ Code() int }
	return errors.As(err, &coded) && coded.Code() == 2067 || strings.Contains(strings.ToLower(err.Error()), "unique constraint failed")
}

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
