// Package builtins 装配开源产品内置的数据源驱动。
package builtins

import (
	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/datasource/drivers/mysql"
	"github.com/go-tab/go-tab/backend/datasource/drivers/sqlite"
)

func NewRegistry() (*datasource.DriverRegistry, error) {
	return datasource.NewDriverRegistry(sqlite.New(), mysql.New())
}
