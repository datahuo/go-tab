package devtools

import "errors"

var (
	// ErrInvalidTable 表示表名不合法或为空。
	ErrInvalidTable = errors.New("表名无效")
	// ErrTableNotFound 表示指定的表在元数据库中不存在。
	ErrTableNotFound = errors.New("表不存在")
)
