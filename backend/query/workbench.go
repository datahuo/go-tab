package query

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"gorm.io/gorm"
)

// Session 保存用户标签的草稿；结果集不落库，刷新后由用户重新执行。
type Session struct {
	ID           uint      `gorm:"column:id;primaryKey" json:"id"`
	UserID       uint      `gorm:"column:user_id;not null;uniqueIndex:idx_query_sessions_user,priority:1;index:idx_query_sessions_order" json:"user_id"`
	Title        string    `gorm:"column:title;size:120;not null" json:"title"`
	SQL          string    `gorm:"column:sql;type:text;not null" json:"sql"`
	DataSourceID uint      `gorm:"column:data_source_id;not null" json:"data_source_id"`
	Params       string    `gorm:"column:params;type:text;not null;default:'{}'" json:"-"`
	FavoriteID   uint      `gorm:"column:favorite_id;not null;default:0" json:"favorite_id"`
	Position     int       `gorm:"column:position;not null;uniqueIndex:idx_query_sessions_user,priority:2" json:"position"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (Session) TableName() string { return "query_sessions" }

// History 的 kind 为 favorite 或 history；SQL 只向所属用户返回。
type History struct {
	ID           uint      `gorm:"column:id;primaryKey" json:"id"`
	UserID       uint      `gorm:"column:user_id;not null;index:idx_query_histories_user_kind,priority:1;index:idx_query_histories_user_time,priority:1" json:"user_id"`
	Kind         string    `gorm:"column:kind;size:16;not null;index:idx_query_histories_user_kind,priority:2" json:"kind"`
	Title        string    `gorm:"column:title;size:120;not null" json:"title"`
	SQL          string    `gorm:"column:sql;type:text;not null" json:"sql"`
	DataSourceID uint      `gorm:"column:data_source_id;not null" json:"data_source_id"`
	Params       string    `gorm:"column:params;type:text;not null;default:'{}'" json:"-"`
	QueryID      uint      `gorm:"column:query_id;not null;default:0" json:"query_id"`
	ExecutedAt   time.Time `gorm:"column:executed_at;not null;index:idx_query_histories_user_time,priority:2" json:"executed_at"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
}

func (History) TableName() string { return "query_histories" }

type Recent struct {
	ID           uint      `gorm:"column:id;primaryKey" json:"id"`
	UserID       uint      `gorm:"column:user_id;not null;index:idx_query_recents_user_time,priority:1" json:"user_id"`
	Title        string    `gorm:"column:title;size:120;not null" json:"title"`
	SQL          string    `gorm:"column:sql;type:text;not null" json:"sql"`
	DataSourceID uint      `gorm:"column:data_source_id;not null" json:"data_source_id"`
	Params       string    `gorm:"column:params;type:text;not null;default:'{}'" json:"-"`
	ExecutedAt   time.Time `gorm:"column:executed_at;not null;index:idx_query_recents_user_time,priority:2" json:"executed_at"`
}

func (Recent) TableName() string { return "query_recents" }

// ExecutionStat 不保存用户、SQL、参数或数据源身份，仅累计匿名执行指标。
type ExecutionStat struct {
	ID          uint      `gorm:"column:id;primaryKey" json:"id"`
	Day         string    `gorm:"column:day;size:10;not null;uniqueIndex:idx_query_stats_day" json:"day"`
	Successes   int64     `gorm:"column:successes;not null;default:0" json:"successes"`
	Failures    int64     `gorm:"column:failures;not null;default:0" json:"failures"`
	TotalMillis int64     `gorm:"column:total_millis;not null;default:0" json:"total_millis"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (ExecutionStat) TableName() string { return "query_execution_stats" }

type WorkbenchSchemaSet struct{}

func WorkbenchModels() []interface{} {
	return []interface{}{&Session{}, &History{}, &Recent{}, &ExecutionStat{}}
}

func WorkbenchSet() database.Set {
	models := WorkbenchModels()
	return database.Set{Namespace: database.Core, Version: 7, Models: models,
		Steps: []database.MigrationStep{{Version: 7, Name: "create query workbench tables", Models: models}}}
}

type SessionView struct {
	ID           uint           `json:"id"`
	Title        string         `json:"title"`
	SQL          string         `json:"sql"`
	DataSourceID uint           `json:"data_source_id"`
	Params       map[string]any `json:"params"`
	FavoriteID   uint           `json:"favorite_id"`
	Position     int            `json:"position"`
}

type HistoryView struct {
	ID           uint           `json:"id"`
	Kind         string         `json:"kind"`
	Title        string         `json:"title"`
	SQL          string         `json:"sql"`
	DataSourceID uint           `json:"data_source_id"`
	Params       map[string]any `json:"params"`
	QueryID      uint           `json:"query_id"`
	ExecutedAt   time.Time      `json:"executed_at"`
}

type RecentView struct {
	ID           uint           `json:"id"`
	Title        string         `json:"title"`
	SQL          string         `json:"sql"`
	DataSourceID uint           `json:"data_source_id"`
	Params       map[string]any `json:"params"`
	ExecutedAt   time.Time      `json:"executed_at"`
}

type WorkbenchRequest struct {
	Title        string         `json:"title"`
	SQL          string         `json:"sql"`
	DataSourceID uint           `json:"data_source_id"`
	Params       map[string]any `json:"params"`
	FavoriteID   uint           `json:"favorite_id"`
	QueryID      uint           `json:"query_id"`
}

type SessionsRequest struct {
	Items []SessionView `json:"items"`
}

func encodeParams(values map[string]any) (string, error) {
	if values == nil {
		values = map[string]any{}
	}
	data, err := json.Marshal(values)
	return string(data), err
}

func decodeParams(raw string) map[string]any {
	var values map[string]any
	if json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return map[string]any{}
	}
	return values
}

func sessionView(model Session) SessionView {
	return SessionView{ID: model.ID, Title: model.Title, SQL: model.SQL, DataSourceID: model.DataSourceID,
		Params: decodeParams(model.Params), FavoriteID: model.FavoriteID, Position: model.Position}
}

func historyView(model History) HistoryView {
	return HistoryView{ID: model.ID, Kind: model.Kind, Title: model.Title, SQL: model.SQL,
		DataSourceID: model.DataSourceID, Params: decodeParams(model.Params), QueryID: model.QueryID, ExecutedAt: model.ExecutedAt}
}

func recentView(model Recent) RecentView {
	return RecentView{ID: model.ID, Title: model.Title, SQL: model.SQL, DataSourceID: model.DataSourceID,
		Params: decodeParams(model.Params), ExecutedAt: model.ExecutedAt}
}

func normalizeWorkbenchRequest(request WorkbenchRequest) (WorkbenchRequest, error) {
	request.Title = strings.TrimSpace(request.Title)
	if request.Title == "" {
		request.Title = "临时查询"
	}
	if len([]rune(request.Title)) > 120 || request.DataSourceID == 0 {
		return WorkbenchRequest{}, invalid("标签标题或数据源无效")
	}
	if len(request.SQL) > 200000 || len(request.Params) > 100 {
		return WorkbenchRequest{}, invalid("SQL 或参数超过工作台上限")
	}
	_, err := encodeParams(request.Params)
	return request, err
}

func (s *Service) SaveSessions(userID uint, items []SessionView) error {
	if userID == 0 || len(items) > 20 {
		return invalid("会话用户无效或标签超过 20 个")
	}
	return s.silent().Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&Session{}).Error; err != nil {
			return errors.New("保存查询标签失败")
		}
		for position, item := range items {
			title := strings.TrimSpace(item.Title)
			if title == "" {
				title = "临时查询"
			}
			if len([]rune(title)) > 120 || len(item.SQL) > 200000 || len(item.Params) > 100 {
				return invalid("标签标题、SQL 或参数超过工作台上限")
			}
			params, err := encodeParams(item.Params)
			if err != nil {
				return err
			}
			if err := tx.Create(&Session{UserID: userID, Title: title, SQL: item.SQL,
				DataSourceID: item.DataSourceID, Params: params, FavoriteID: item.FavoriteID, Position: position}).Error; err != nil {
				return errors.New("保存查询标签失败")
			}
		}
		return nil
	})
}

func (s *Service) ListSessions(userID uint) ([]SessionView, error) {
	var models []Session
	if err := s.silent().Where("user_id = ?", userID).Order("position").Find(&models).Error; err != nil {
		return nil, errors.New("读取查询标签失败")
	}
	items := make([]SessionView, 0, len(models))
	for _, model := range models {
		items = append(items, sessionView(model))
	}
	return items, nil
}

func (s *Service) ExecuteWorkbench(ctx context.Context, userID uint, request WorkbenchRequest) (Result, HistoryView, RecentView, error) {
	started := time.Now()
	request, err := normalizeWorkbenchRequest(request)
	var result Result
	if err == nil {
		result, err = s.ExecuteTemporary(ctx, request.DataSourceID, request.SQL, request.Params)
	}
	elapsed := time.Since(started).Milliseconds()
	s.recordStat(context.WithoutCancel(ctx), err == nil, elapsed)
	if err != nil {
		return Result{}, HistoryView{}, RecentView{}, err
	}
	params, _ := encodeParams(request.Params)
	now := time.Now().UTC()
	history := History{UserID: userID, Kind: "history", Title: request.Title, SQL: request.SQL,
		DataSourceID: request.DataSourceID, Params: params, QueryID: request.QueryID, ExecutedAt: now}
	if err := s.silent().Create(&history).Error; err != nil {
		return Result{}, HistoryView{}, RecentView{}, errors.New("保存查询历史失败")
	}
	recent := Recent{UserID: userID, Title: request.Title, SQL: request.SQL, DataSourceID: request.DataSourceID, Params: params, ExecutedAt: now}
	if err := s.silent().Create(&recent).Error; err != nil {
		return Result{}, HistoryView{}, RecentView{}, errors.New("保存最近执行失败")
	}
	var ids []uint
	if err := s.silent().Model(&Recent{}).Where("user_id = ?", userID).Order("executed_at DESC, id DESC").Pluck("id", &ids).Error; err != nil {
		return Result{}, HistoryView{}, RecentView{}, errors.New("读取最近执行失败")
	}
	if len(ids) > 20 {
		if err := s.silent().Where("id IN ?", ids[20:]).Delete(&Recent{}).Error; err != nil {
			return Result{}, HistoryView{}, RecentView{}, errors.New("清理最近执行失败")
		}
	}
	return result, historyView(history), recentView(recent), nil
}

func (s *Service) recordStat(ctx context.Context, success bool, millis int64) {
	day := time.Now().UTC().Format("2006-01-02")
	column := "failures"
	if success {
		column = "successes"
	}
	// 固定列名来自本函数白名单，不接收调用方字符串。
	statement := fmt.Sprintf("INSERT INTO query_execution_stats (day, successes, failures, total_millis, updated_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT(day) DO UPDATE SET %s = query_execution_stats.%s + 1, total_millis = query_execution_stats.total_millis + excluded.total_millis, updated_at = excluded.updated_at", column, column)
	successes, failures := int64(0), int64(1)
	if success {
		successes, failures = 1, 0
	}
	_ = s.silent().WithContext(ctx).Exec(statement, day, successes, failures, millis, time.Now().UTC()).Error
}

func (s *Service) AddFavorite(userID uint, request WorkbenchRequest) (HistoryView, error) {
	request, err := normalizeWorkbenchRequest(request)
	if err != nil {
		return HistoryView{}, err
	}
	params, _ := encodeParams(request.Params)
	model := History{UserID: userID, Kind: "favorite", Title: request.Title, SQL: request.SQL,
		DataSourceID: request.DataSourceID, Params: params, QueryID: request.QueryID, ExecutedAt: time.Now().UTC()}
	if err := s.silent().Create(&model).Error; err != nil {
		return HistoryView{}, errors.New("保存查询收藏失败")
	}
	return historyView(model), nil
}

func (s *Service) ListHistory(userID uint, kind string) ([]HistoryView, error) {
	query := s.silent().Where("user_id = ?", userID)
	if kind != "" && kind != "all" {
		if kind != "favorite" && kind != "history" {
			return nil, invalid("历史类型无效")
		}
		query = query.Where("kind = ?", kind)
	}
	var models []History
	if err := query.Order("executed_at DESC, id DESC").Limit(200).Find(&models).Error; err != nil {
		return nil, errors.New("读取查询历史失败")
	}
	items := make([]HistoryView, 0, len(models))
	for _, model := range models {
		items = append(items, historyView(model))
	}
	return items, nil
}

func (s *Service) DeleteHistory(userID, id uint, all bool) error {
	query := s.silent().Where("user_id = ?", userID)
	if !all {
		if id == 0 {
			return invalid("历史 ID 无效")
		}
		query = query.Where("id = ?", id)
	} else {
		query = query.Where("kind = ?", "history")
	}
	result := query.Delete(&History{})
	if result.Error != nil {
		return errors.New("删除查询历史失败")
	}
	if !all && result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) ListRecents(userID uint) ([]RecentView, error) {
	var models []Recent
	if err := s.silent().Where("user_id = ?", userID).Order("executed_at DESC, id DESC").Limit(20).Find(&models).Error; err != nil {
		return nil, errors.New("读取最近执行失败")
	}
	items := make([]RecentView, 0, len(models))
	for _, model := range models {
		items = append(items, recentView(model))
	}
	return items, nil
}

func (s *Service) Stats(ctx context.Context) ([]ExecutionStat, error) {
	var items []ExecutionStat
	if err := s.silent().WithContext(ctx).Order("day DESC").Limit(30).Find(&items).Error; err != nil {
		return nil, fmt.Errorf("读取查询统计失败")
	}
	return items, nil
}
