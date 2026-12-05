package database

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Report 是数据库与目标版本域的只读比对结果。
type Report struct {
	Namespace       Namespace
	CurrentVersion  int
	ExpectedVersion int
	MissingTables   []string
	MissingColumns  []string
	MissingIndexes  []string
}

// Ready 报告数据库是否与目标版本域完全一致。
func (r Report) Ready() bool {
	return r.CurrentVersion == r.ExpectedVersion &&
		len(r.MissingTables) == 0 &&
		len(r.MissingColumns) == 0 &&
		len(r.MissingIndexes) == 0
}

// BusinessStructureMatches 报告业务表结构是否一致，忽略当前命名空间的台账。
func (r Report) BusinessStructureMatches() bool {
	ledger := LedgerTable(r.Namespace)
	for _, table := range r.MissingTables {
		if table != ledger {
			return false
		}
	}
	return len(r.MissingColumns) == 0 && len(r.MissingIndexes) == 0
}

// Migrate 按显式步骤迁移指定版本域。所有步骤与版本记录在同一事务内完成，
// 提交前再次校验；任一步失败都会回滚本次调用的全部变更。
func Migrate(db *gorm.DB, set Set) error {
	normalized, err := Normalize(db, set)
	if err != nil {
		return err
	}
	set = normalized
	if len(set.Models) > 0 && len(set.Steps) == 0 {
		return fmt.Errorf("schema 命名空间 %q 包含业务模型，必须声明显式迁移步骤", set.Namespace)
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if !tx.Migrator().HasTable(ledgerModel(set.Namespace)) {
			if err := tx.Migrator().CreateTable(ledgerModel(set.Namespace)); err != nil {
				return fmt.Errorf("创建 %s 失败: %w", LedgerTable(set.Namespace), err)
			}
		}
		current, err := currentVersion(tx, set.Namespace)
		if err != nil {
			return err
		}
		if current > set.Version {
			return fmt.Errorf("schema 命名空间 %q 的数据库版本 %d 高于程序版本 %d", set.Namespace, current, set.Version)
		}

		if len(set.Steps) == 0 {
			if err := recordVersion(tx, set.Namespace, set.Version, "explicit migrate"); err != nil {
				return err
			}
		} else {
			for _, step := range set.Steps {
				if step.Version <= current {
					// 0.1.x 只记录最终版本；为旧库补齐历史台账，但不重放已应用步骤。
					if err := recordVersion(tx, set.Namespace, step.Version, step.Name); err != nil {
						return err
					}
					continue
				}
				if step.Version != current+1 {
					return fmt.Errorf("schema 命名空间 %q 的版本台账不连续：当前 %d，下一步 %d", set.Namespace, current, step.Version)
				}
				if len(step.Models) > 0 {
					if err := tx.Migrator().CreateTable(step.Models...); err != nil {
						return fmt.Errorf("执行迁移 %d %s 失败: %w", step.Version, step.Name, err)
					}
				}
				for _, sql := range step.SQL {
					if strings.TrimSpace(sql) == "" {
						return fmt.Errorf("迁移 %d %s 包含空 SQL", step.Version, step.Name)
					}
					if err := tx.Exec(sql).Error; err != nil {
						return fmt.Errorf("执行迁移 %d %s SQL 失败: %w", step.Version, step.Name, err)
					}
				}
				if step.After != nil {
					if err := step.After(tx); err != nil {
						return fmt.Errorf("执行迁移 %d %s 后续处理失败: %w", step.Version, step.Name, err)
					}
				}
				if err := recordVersion(tx, set.Namespace, step.Version, step.Name); err != nil {
					return err
				}
				current = step.Version
			}
		}
		if set.Finalize != nil {
			if err := set.Finalize(tx); err != nil {
				return fmt.Errorf("执行 schema 命名空间 %q 的提交前处理失败: %w", set.Namespace, err)
			}
		}
		return Verify(tx, set)
	})
}

// Inspect 只读比对指定版本域，不修改数据库。
func Inspect(db *gorm.DB, set Set) (Report, error) {
	normalized, err := Normalize(db, set)
	if err != nil {
		return Report{}, err
	}
	set = normalized

	report := Report{Namespace: set.Namespace, ExpectedVersion: set.Version}
	ledger := LedgerTable(set.Namespace)
	if !db.Migrator().HasTable(ledgerModel(set.Namespace)) {
		report.MissingTables = append(report.MissingTables, ledger)
	} else {
		var versions []int
		if err := db.Table(ledger).Order("version").Pluck("version", &versions).Error; err != nil {
			return report, fmt.Errorf("读取 %s 失败: %w", ledger, err)
		}
		if len(versions) > 0 {
			report.CurrentVersion = versions[len(versions)-1]
		}
	}

	for _, model := range set.Models {
		statement := &gorm.Statement{DB: db}
		if err := statement.Parse(model); err != nil {
			return report, fmt.Errorf("解析数据模型失败: %w", err)
		}
		table := statement.Schema.Table
		if !db.Migrator().HasTable(model) {
			report.MissingTables = append(report.MissingTables, table)
			continue
		}
		for _, field := range statement.Schema.Fields {
			if field.DBName == "" || field.IgnoreMigration {
				continue
			}
			if !db.Migrator().HasColumn(model, field.DBName) {
				report.MissingColumns = append(report.MissingColumns, table+"."+field.DBName)
			}
		}
		for _, index := range statement.Schema.ParseIndexes() {
			if !db.Migrator().HasIndex(model, index.Name) {
				report.MissingIndexes = append(report.MissingIndexes, table+"."+index.Name)
			}
		}
	}

	sort.Strings(report.MissingTables)
	sort.Strings(report.MissingColumns)
	sort.Strings(report.MissingIndexes)
	return report, nil
}

// Baseline 为业务结构已一致的版本域补建台账，不修改业务表。
func Baseline(db *gorm.DB, set Set) error {
	normalized, err := Normalize(db, set)
	if err != nil {
		return err
	}
	set = normalized

	return db.Transaction(func(tx *gorm.DB) error {
		report, err := Inspect(tx, set)
		if err != nil {
			return err
		}
		if !report.BusinessStructureMatches() {
			return fmt.Errorf("拒绝建立版本基线：业务表结构与代码不一致：%s", report.String())
		}
		if !tx.Migrator().HasTable(ledgerModel(set.Namespace)) {
			if err := tx.Migrator().CreateTable(ledgerModel(set.Namespace)); err != nil {
				return fmt.Errorf("创建 %s 失败: %w", LedgerTable(set.Namespace), err)
			}
		}
		if len(set.Steps) == 0 {
			if err := recordVersion(tx, set.Namespace, set.Version, "baseline"); err != nil {
				return err
			}
		} else {
			for _, step := range set.Steps {
				if err := recordVersion(tx, set.Namespace, step.Version, step.Name); err != nil {
					return err
				}
			}
		}
		if set.Finalize != nil {
			if err := set.Finalize(tx); err != nil {
				return fmt.Errorf("执行 schema 命名空间 %q 的提交前处理失败: %w", set.Namespace, err)
			}
		}
		return Verify(tx, set)
	})
}

// Verify 只读校验指定版本域，不修改数据库。
func Verify(db *gorm.DB, set Set) error {
	report, err := Inspect(db, set)
	if err != nil {
		return err
	}
	if report.Ready() {
		return nil
	}
	return errors.New(report.String())
}

// String 返回可操作的 Schema 差异说明。
func (r Report) String() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "schema 命名空间：%s\n", r.Namespace)
	fmt.Fprintf(&builder, "schema 版本：数据库=%d，程序要求=%d\n", r.CurrentVersion, r.ExpectedVersion)
	if len(r.MissingTables) > 0 {
		fmt.Fprintf(&builder, "缺失表：%s\n", strings.Join(r.MissingTables, ", "))
	}
	if len(r.MissingColumns) > 0 {
		fmt.Fprintf(&builder, "缺失列：%s\n", strings.Join(r.MissingColumns, ", "))
	}
	if len(r.MissingIndexes) > 0 {
		fmt.Fprintf(&builder, "缺失索引：%s\n", strings.Join(r.MissingIndexes, ", "))
	}
	if r.Ready() {
		builder.WriteString("数据库结构已与代码模型一致。\n")
	}
	return builder.String()
}

func currentVersion(db *gorm.DB, namespace Namespace) (int, error) {
	table := LedgerTable(namespace)
	var versions []int
	if err := db.Table(table).Order("version").Pluck("version", &versions).Error; err != nil {
		return 0, fmt.Errorf("读取 %s 失败: %w", table, err)
	}
	if len(versions) == 0 {
		return 0, nil
	}
	return versions[len(versions)-1], nil
}

func recordVersion(db *gorm.DB, namespace Namespace, version int, description string) error {
	table := LedgerTable(namespace)
	return db.Table(table).Clauses(clause.OnConflict{DoNothing: true}).Create(&Migration{
		Version:     version,
		AppliedAt:   time.Now().UTC(),
		Description: description,
	}).Error
}
