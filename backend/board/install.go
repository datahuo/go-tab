package board

import (
	"errors"
	"fmt"
	"strings"

	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/query"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type InstallPlan struct {
	PackageID  string
	Version    int
	DataSource string
	Missing    []string
	Mismatched []string
	Ready      bool
}

func InspectInstall(db *gorm.DB, pkg Package) (InstallPlan, error) {
	if db == nil {
		return InstallPlan{}, errors.New("数据库未初始化")
	}
	pkg, err := normalizePackage(pkg)
	if err != nil {
		return InstallPlan{}, err
	}
	plan := InstallPlan{PackageID: pkg.Manifest.ID, Version: pkg.Manifest.Version, DataSource: pkg.DataSource.Name, Missing: []string{}, Mismatched: []string{}}
	silent := db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	var source datasource.DataSource
	err = silent.Where("name = ?", pkg.DataSource.Name).First(&source).Error
	sourceMissing := errors.Is(err, gorm.ErrRecordNotFound)
	if sourceMissing {
		plan.Missing = append(plan.Missing, "data_source:"+pkg.DataSource.Name)
	} else if err != nil {
		return InstallPlan{}, fmt.Errorf("读取内容数据源失败: %w", err)
	} else if source.Driver != "sqlite" || !source.Enabled || source.DSN == "" || source.Description != pkg.DataSource.Description {
		plan.Mismatched = append(plan.Mismatched, "data_source:"+pkg.DataSource.Name)
	}
	for _, seed := range pkg.Queries {
		var definition query.Definition
		err := silent.Where("name = ?", seed.Name).First(&definition).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			plan.Missing = append(plan.Missing, "query:"+seed.Name)
			continue
		}
		if err != nil {
			return InstallPlan{}, fmt.Errorf("读取内容查询失败: %w", err)
		}
		if sourceMissing || !definition.Enabled || definition.SQL != seed.SQL || definition.DataSourceID != source.ID || definition.Description != seed.Description || !query.SameParameterSchema(definition.ParamSchema, seed.ParamSchema) {
			plan.Mismatched = append(plan.Mismatched, "query:"+seed.Name)
		}
	}
	plan.Ready = len(plan.Missing) == 0 && len(plan.Mismatched) == 0
	return plan, nil
}

func ApplyInstall(db *gorm.DB, pkg Package) (InstallPlan, error) {
	if db == nil {
		return InstallPlan{}, errors.New("数据库未初始化")
	}
	plan, err := InspectInstall(db, pkg)
	if err != nil {
		return InstallPlan{}, err
	}
	if len(plan.Mismatched) > 0 {
		return plan, fmt.Errorf("内容包与现有数据冲突：%s", strings.Join(plan.Mismatched, ", "))
	}
	if plan.Ready {
		return plan, nil
	}
	dsn, err := sqliteDatabasePath(db)
	if err != nil {
		return InstallPlan{}, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		silent := tx.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
		var source datasource.DataSource
		err := silent.Where("name = ?", pkg.DataSource.Name).First(&source).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			source = datasource.DataSource{Name: pkg.DataSource.Name, Description: pkg.DataSource.Description, Driver: "sqlite", DSN: dsn, Enabled: true}
			if err := silent.Create(&source).Error; err != nil {
				return fmt.Errorf("创建内容数据源失败: %w", err)
			}
		} else if err != nil {
			return fmt.Errorf("读取内容数据源失败: %w", err)
		}
		for _, seed := range pkg.Queries {
			var count int64
			if err := silent.Model(&query.Definition{}).Where("name = ?", seed.Name).Count(&count).Error; err != nil {
				return fmt.Errorf("检查内容查询失败: %w", err)
			}
			if count != 0 {
				continue
			}
			schema, err := query.MarshalParameterSchema(seed.ParamSchema)
			if err != nil {
				return fmt.Errorf("序列化内容查询参数失败: %w", err)
			}
			definition := query.Definition{Name: seed.Name, Description: seed.Description, DataSourceID: source.ID, SQL: seed.SQL, ParamSchema: string(schema), Enabled: true}
			if err := silent.Create(&definition).Error; err != nil {
				return fmt.Errorf("创建内容查询失败: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return InstallPlan{}, err
	}
	return InspectInstall(db, pkg)
}

func sqliteDatabasePath(db *gorm.DB) (string, error) {
	var rows []struct {
		Name string `gorm:"column:name"`
		File string `gorm:"column:file"`
	}
	if err := db.Raw("PRAGMA database_list").Scan(&rows).Error; err != nil {
		return "", fmt.Errorf("读取 SQLite 数据库路径失败: %w", err)
	}
	for _, row := range rows {
		if row.Name == "main" && row.File != "" {
			return row.File, nil
		}
	}
	return "", errors.New("内容包安装需要文件型 SQLite 数据库，不支持 :memory:")
}
