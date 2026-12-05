package workspace

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const RecentVisitLimit = 20

type Options struct {
	Now func() time.Time
}

type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB, options Options) (*Service, error) {
	if db == nil {
		return nil, errors.New("工作台数据库未初始化")
	}
	if options.Now == nil {
		options.Now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{db: db, now: options.Now}, nil
}

func (s *Service) silent() *gorm.DB {
	return s.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

func (s *Service) List(userID uint) ([]WorkspaceVisit, error) {
	if userID == 0 {
		return nil, errors.New("用户无效")
	}
	items := make([]WorkspaceVisit, 0, RecentVisitLimit)
	err := s.silent().Where("user_id = ?", userID).
		Order("last_visited_at DESC, id DESC").Limit(RecentVisitLimit).Find(&items).Error
	return items, err
}

// Record 原子更新最近访问并淘汰该用户超出上限的记录。
func (s *Service) Record(userID uint, request RecordRequest) (WorkspaceVisit, error) {
	if userID == 0 {
		return WorkspaceVisit{}, errors.New("用户无效")
	}
	path, title, err := validateVisit(request)
	if err != nil {
		return WorkspaceVisit{}, err
	}
	now := s.now().UTC()
	visit := WorkspaceVisit{UserID: userID, Path: path, Title: title, LastVisitedAt: now}
	err = s.silent().Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "path"}},
			DoUpdates: clause.AssignmentColumns([]string{"title", "last_visited_at", "updated_at"}),
		}).Create(&visit).Error; err != nil {
			return errors.New("保存最近访问失败")
		}
		var stale []WorkspaceVisit
		if err := tx.Where("user_id = ?", userID).
			Order("last_visited_at DESC, id DESC").Offset(RecentVisitLimit).Find(&stale).Error; err != nil {
			return errors.New("读取最近访问失败")
		}
		for _, item := range stale {
			if err := tx.Delete(&WorkspaceVisit{}, item.ID).Error; err != nil {
				return errors.New("清理最近访问失败")
			}
		}
		return nil
	})
	return visit, err
}

func (s *Service) Clear(userID uint) error {
	if userID == 0 {
		return errors.New("用户无效")
	}
	if err := s.silent().Where("user_id = ?", userID).Delete(&WorkspaceVisit{}).Error; err != nil {
		return errors.New("清空最近访问失败")
	}
	return nil
}
