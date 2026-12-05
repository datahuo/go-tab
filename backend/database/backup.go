package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// BackupSQLite 使用 SQLite VACUUM INTO 创建一致性备份，并校验完整性与外键。
func BackupSQLite(sourcePath, outputPath string) error {
	sourcePath = strings.TrimSpace(sourcePath)
	outputPath = strings.TrimSpace(outputPath)
	if sourcePath == "" || sourcePath == ":memory:" {
		return errors.New("备份需要文件型 SQLite 数据库")
	}
	if outputPath == "" || outputPath == ":memory:" {
		return errors.New("备份输出路径不能为空")
	}
	if err := requireRegularFile(sourcePath); err != nil {
		return err
	}
	if _, err := os.Stat(outputPath); err == nil {
		return fmt.Errorf("备份输出已存在：%s", outputPath)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		return fmt.Errorf("创建备份目录失败: %w", err)
	}

	db, err := OpenSQLite(sourcePath)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	if err := db.Exec("VACUUM INTO ?", outputPath).Error; err != nil {
		return fmt.Errorf("创建 SQLite 备份失败: %w", err)
	}
	if err := os.Chmod(outputPath, 0o600); err != nil {
		_ = os.Remove(outputPath)
		return fmt.Errorf("设置备份文件权限失败: %w", err)
	}
	if err := validateSQLiteFile(outputPath); err != nil {
		_ = os.Remove(outputPath)
		return fmt.Errorf("备份校验失败: %w", err)
	}
	return nil
}

// RestoreSQLite 将已校验的备份恢复到一个尚不存在的目标路径，绝不覆盖现有数据库。
func RestoreSQLite(inputPath, targetPath string) error {
	inputPath = strings.TrimSpace(inputPath)
	targetPath = strings.TrimSpace(targetPath)
	if inputPath == "" || inputPath == ":memory:" {
		return errors.New("恢复需要文件型 SQLite 备份")
	}
	if targetPath == "" || targetPath == ":memory:" {
		return errors.New("恢复目标路径不能为空")
	}
	if err := requireRegularFile(inputPath); err != nil {
		return err
	}
	if _, err := os.Stat(targetPath); err == nil {
		return fmt.Errorf("恢复目标已存在：%s", targetPath)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := validateSQLiteFile(inputPath); err != nil {
		return fmt.Errorf("恢复源校验失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return fmt.Errorf("创建恢复目录失败: %w", err)
	}

	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	temporary, err := os.CreateTemp(filepath.Dir(targetPath), ".go-tab-restore-*")
	if err != nil {
		return fmt.Errorf("创建恢复临时文件失败: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if _, err := io.Copy(temporary, input); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("复制恢复文件失败: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("同步恢复文件失败: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭恢复文件失败: %w", err)
	}
	if err := validateSQLiteFile(temporaryPath); err != nil {
		return fmt.Errorf("恢复文件校验失败: %w", err)
	}
	if _, err := os.Stat(targetPath); err == nil {
		return fmt.Errorf("恢复目标已存在：%s", targetPath)
	} else if !os.IsNotExist(err) {
		return err
	}
	// 硬链接在同一目录内原子发布，并且目标已存在时会失败，避免覆盖竞态。
	if err := os.Link(temporaryPath, targetPath); err != nil {
		return fmt.Errorf("发布恢复数据库失败: %w", err)
	}
	if err := os.Chmod(targetPath, 0o600); err != nil {
		return fmt.Errorf("设置恢复文件权限失败: %w", err)
	}
	return nil
}

func requireRegularFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("不是普通文件：%s", path)
	}
	return nil
}

func validateSQLiteFile(path string) error {
	db, err := OpenSQLite(path)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()

	rows, err := sqlDB.QueryContext(context.Background(), "PRAGMA integrity_check")
	if err != nil {
		return err
	}
	integrityOK := false
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			_ = rows.Close()
			return err
		}
		if result == "ok" {
			integrityOK = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !integrityOK {
		return errors.New("SQLite integrity_check 未通过")
	}

	foreignKeys, err := sqlDB.QueryContext(context.Background(), "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer func() { _ = foreignKeys.Close() }()
	if foreignKeys.Next() {
		return errors.New("SQLite 存在外键冲突")
	}
	return foreignKeys.Err()
}
