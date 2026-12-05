package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// ReadOnlyExecutor 在单个连接上执行只读回调。
type ReadOnlyExecutor func(ctx context.Context, db *gorm.DB, callback func(*gorm.DB) error) error

// SQLiteReadOnly 为产品元数据库回调启用 SQLite query_only，并在结束后恢复。
func SQLiteReadOnly(ctx context.Context, db *gorm.DB, callback func(*gorm.DB) error) (queryErr error) {
	if db == nil {
		return errors.New("数据库未初始化")
	}
	return db.WithContext(ctx).Connection(func(tx *gorm.DB) error {
		tx = tx.Session(&gorm.Session{NewDB: true})
		if err := tx.Exec("PRAGMA query_only = ON").Error; err != nil {
			return fmt.Errorf("启用只读查询失败: %w", err)
		}
		defer func() {
			resetCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if resetErr := tx.Session(&gorm.Session{NewDB: true}).WithContext(resetCtx).Exec("PRAGMA query_only = OFF").Error; resetErr != nil {
				queryErr = errors.Join(queryErr, fmt.Errorf("恢复数据库写入失败: %w", resetErr))
			}
		}()
		return callback(tx)
	})
}
