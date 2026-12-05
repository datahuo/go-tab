package operations

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	ErrInvalidRelease = errors.New("发布版本无效")
	ErrConflict       = errors.New("发布状态冲突")
	ErrNotFound       = errors.New("记录不存在")
)

type Service struct {
	db  *gorm.DB
	now func() time.Time
}

type Actor struct {
	ID       uint
	Username string
}

func NewService(db *gorm.DB, now func() time.Time) (*Service, error) {
	if db == nil {
		return nil, errors.New("运维数据库未初始化")
	}
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{db: db, now: now}, nil
}

func (s *Service) silent() *gorm.DB {
	return s.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

func SchemaSet() database.Set {
	models := []interface{}{&Release{}, &AuditEvent{}}
	steps := []database.MigrationStep{
		{Version: 1, Name: "prepare operations schema"},
		{Version: 2, Name: "prepare operations schema"},
		{Version: 3, Name: "prepare operations schema"},
		{Version: 4, Name: "prepare operations schema"},
		{Version: 5, Name: "create releases and audit events", Models: models},
	}
	return database.Set{Namespace: database.Core, Version: 5, Models: models, Steps: steps}
}

func (s *Service) Releases() ([]Release, error) {
	var items []Release
	err := s.silent().Order("id DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *Service) ActiveRelease() (*Release, error) {
	var item Release
	err := s.silent().Where("status = ?", ReleaseActive).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Service) Publish(actor Actor, request ReleaseRequest) (*Release, error) {
	version := strings.TrimSpace(request.Version)
	if len(version) == 0 || len(version) > 80 || strings.ContainsAny(version, "\r\n\t") {
		return nil, ErrInvalidRelease
	}
	if actor.ID == 0 {
		return nil, errors.New("发布必须由已认证用户执行")
	}
	if len(request.RequestID) > 64 {
		return nil, ErrInvalidRelease
	}
	if len(request.Notes) > 2000 {
		return nil, ErrInvalidRelease
	}
	var item Release
	err := s.silent().Transaction(func(tx *gorm.DB) error {
		var activeCount int64
		if err := tx.Model(&Release{}).Where("status = ?", ReleaseActive).Count(&activeCount).Error; err != nil {
			return err
		}
		if activeCount != 0 {
			return ErrConflict
		}
		item = Release{Version: version, Notes: strings.TrimSpace(request.Notes), Status: ReleaseActive, CreatedBy: actor.ID, CreatedAt: s.now().UTC()}
		if err := tx.Create(&item).Error; err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return ErrConflict
			}
			return err
		}
		return recordEvent(tx, s.now(), request.RequestID, actor, "release.publish", "release", item.ID, OperationSucceeded, httpStatusOK)
	})
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Service) Withdraw(actor Actor, id uint, requestID string) (*Release, error) {
	if id == 0 || actor.ID == 0 || len(requestID) > 64 {
		return nil, ErrInvalidRelease
	}
	var item Release
	err := s.silent().Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&item, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if item.Status != ReleaseActive {
			return ErrConflict
		}
		now := s.now().UTC()
		result := tx.Model(&Release{}).Where("id = ? AND status = ?", id, ReleaseActive).Updates(map[string]any{
			"status": ReleaseRolledBack, "rolled_back_by": actor.ID, "rolled_back_at": now,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrConflict
		}
		item.Status = ReleaseRolledBack
		item.RolledBackBy = &actor.ID
		item.RolledBackAt = &now
		return recordEvent(tx, now, requestID, actor, "release.withdraw", "release", item.ID, OperationSucceeded, httpStatusOK)
	})
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Service) AuditEvents(limit int) ([]AuditEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var items []AuditEvent
	err := s.silent().Order("id DESC").Limit(limit).Find(&items).Error
	return items, err
}

// Record 记录中间件观测到的关键操作；审计写入失败不会改变原请求结果。
func (s *Service) Record(requestID string, actorID uint, actorName, action, resourceType string, resourceID uint, outcome string, statusCode int) error {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || len(requestID) > 64 || len(action) == 0 || len(action) > 120 {
		return errors.New("审计字段无效")
	}
	if len(resourceType) > 32 || len(actorName) > 80 {
		return errors.New("审计字段无效")
	}
	if outcome != OperationSucceeded && outcome != OperationFailed {
		return errors.New("审计结果无效")
	}
	return recordEvent(s.silent(), s.now().UTC(), requestID, Actor{ID: actorID, Username: actorName}, action, resourceType, resourceID, outcome, statusCode)
}

func recordEvent(db *gorm.DB, now time.Time, requestID string, actor Actor, action, resourceType string, resourceID uint, outcome string, statusCode int) error {
	event := AuditEvent{RequestID: requestID, ActorID: actor.ID, ActorName: actor.Username, Action: action,
		ResourceType: resourceType, ResourceID: resourceID, Outcome: outcome, StatusCode: statusCode, CreatedAt: now}
	if err := db.Create(&event).Error; err != nil {
		return fmt.Errorf("写入审计事件失败: %w", err)
	}
	return nil
}

const httpStatusOK = 200
