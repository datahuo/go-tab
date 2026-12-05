package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

const (
	maxCatalogObjects      = 5000
	maxCatalogColumns      = 1000
	maxCatalogIndexes      = 100
	maxCatalogTotalColumns = 100000
	maxCatalogTotalIndexes = 100000
)

// ReadCatalog 从 information_schema 读取当前数据库的表、视图、列、主键、索引和注释。
func (Driver) ReadCatalog(ctx context.Context, dsn string) (drivercontract.Catalog, error) {
	config, err := mysql.ParseDSN(dsn)
	if err != nil || config.DBName == "" {
		return drivercontract.Catalog{}, errors.New("MySQL 连接配置无效")
	}
	session, err := (Driver{}).OpenReadOnly(ctx, dsn)
	if err != nil {
		return drivercontract.Catalog{}, err
	}
	defer func() { _ = session.Close() }()
	objects, err := readMySQLObjects(ctx, session, config.DBName)
	if err != nil {
		return drivercontract.Catalog{}, err
	}
	if err := readMySQLColumns(ctx, session, config.DBName, objects); err != nil {
		return drivercontract.Catalog{}, err
	}
	if err := readMySQLIndexes(ctx, session, config.DBName, objects); err != nil {
		return drivercontract.Catalog{}, err
	}
	return drivercontract.Catalog{Schemas: []drivercontract.CatalogSchema{{Name: config.DBName, Objects: objects}}}, nil
}

type objectKey struct {
	name string
	kind string
}

func readMySQLObjects(ctx context.Context, session drivercontract.ReadOnlySession, schema string) ([]drivercontract.CatalogObject, error) {
	rows, err := session.QueryContext(ctx, `SELECT table_name, table_type, table_comment FROM information_schema.tables WHERE table_schema = ? ORDER BY table_name LIMIT ?`, schema, maxCatalogObjects+1)
	if err != nil {
		return nil, errors.New("读取 MySQL 目录失败")
	}
	defer func() { _ = rows.Close() }()
	objects := make([]drivercontract.CatalogObject, 0)
	positions := make(map[objectKey]int)
	for rows.Next() {
		var name, tableType, comment string
		if err := rows.Scan(&name, &tableType, &comment); err != nil {
			return nil, errors.New("解析 MySQL 目录失败")
		}
		kind := "table"
		if strings.EqualFold(tableType, "VIEW") {
			kind = "view"
		}
		key := objectKey{name: name, kind: kind}
		if _, exists := positions[key]; exists {
			continue
		}
		positions[key] = len(objects)
		objects = append(objects, drivercontract.CatalogObject{Name: name, Type: kind, Comment: comment, Columns: []drivercontract.CatalogColumn{}, Indexes: []drivercontract.CatalogIndex{}})
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("读取 MySQL 目录失败")
	}
	if len(objects) > maxCatalogObjects {
		return nil, fmt.Errorf("%w: MySQL 目录对象", drivercontract.ErrCatalogTooLarge)
	}
	return objects, nil
}

func readMySQLColumns(ctx context.Context, session drivercontract.ReadOnlySession, schema string, objects []drivercontract.CatalogObject) error {
	rows, err := session.QueryContext(ctx, `SELECT table_name, column_name, column_type, is_nullable, column_key, column_comment, column_default FROM information_schema.columns WHERE table_schema = ? ORDER BY table_name, ordinal_position LIMIT ?`, schema, maxCatalogTotalColumns+1)
	if err != nil {
		return errors.New("读取 MySQL 列信息失败")
	}
	defer func() { _ = rows.Close() }()
	positions := make(map[objectKey]int, len(objects))
	for i := range objects {
		positions[objectKey{name: objects[i].Name, kind: objects[i].Type}] = i
	}
	total := 0
	for rows.Next() {
		var table, name, columnType, nullable, key, comment string
		var defaultValue sql.NullString
		if err := rows.Scan(&table, &name, &columnType, &nullable, &key, &comment, &defaultValue); err != nil {
			return errors.New("解析 MySQL 列信息失败")
		}
		index, exists := positions[objectKey{name: table, kind: "table"}]
		if !exists {
			index, exists = positions[objectKey{name: table, kind: "view"}]
		}
		if !exists {
			continue
		}
		if len(objects[index].Columns) >= maxCatalogColumns || total >= maxCatalogTotalColumns {
			return fmt.Errorf("%w: MySQL 目录列", drivercontract.ErrCatalogTooLarge)
		}
		column := drivercontract.CatalogColumn{Name: name, Type: columnType, Nullable: strings.EqualFold(nullable, "YES"), PrimaryKey: key == "PRI", Comment: comment}
		if defaultValue.Valid {
			value := defaultValue.String
			column.Default = &value
		}
		objects[index].Columns = append(objects[index].Columns, column)
		total++
	}
	if err := rows.Err(); err != nil {
		return errors.New("读取 MySQL 列信息失败")
	}
	return nil
}

type indexKey struct {
	table string
	name  string
}

func readMySQLIndexes(ctx context.Context, session drivercontract.ReadOnlySession, schema string, objects []drivercontract.CatalogObject) error {
	rows, err := session.QueryContext(ctx, `SELECT table_name, index_name, non_unique, seq_in_index, column_name FROM information_schema.statistics WHERE table_schema = ? ORDER BY table_name, index_name, seq_in_index LIMIT ?`, schema, maxCatalogTotalIndexes+1)
	if err != nil {
		return errors.New("读取 MySQL 索引失败")
	}
	defer func() { _ = rows.Close() }()
	positions := make(map[objectKey]int, len(objects))
	for i := range objects {
		if objects[i].Type == "table" {
			positions[objectKey{name: objects[i].Name, kind: "table"}] = i
		}
	}
	indexes := make(map[indexKey]drivercontract.CatalogIndex)
	indexCounts := make(map[string]int)
	total := 0
	for rows.Next() {
		var table, name string
		var nonUnique bool
		var sequence int
		var column sql.NullString
		if err := rows.Scan(&table, &name, &nonUnique, &sequence, &column); err != nil {
			return errors.New("解析 MySQL 索引失败")
		}
		if _, exists := positions[objectKey{name: table, kind: "table"}]; !exists {
			continue
		}
		key := indexKey{table: table, name: name}
		index, exists := indexes[key]
		if !exists {
			if indexCounts[table] >= maxCatalogIndexes || total >= maxCatalogTotalIndexes {
				return fmt.Errorf("%w: MySQL 目录索引", drivercontract.ErrCatalogTooLarge)
			}
			index = drivercontract.CatalogIndex{Name: name, Unique: !nonUnique, Columns: []string{}}
			indexes[key] = index
			indexCounts[table]++
		}
		if column.Valid {
			index.Columns = append(index.Columns, column.String)
			indexes[key] = index
		}
		total++
	}
	if err := rows.Err(); err != nil {
		return errors.New("读取 MySQL 索引失败")
	}
	for key, index := range indexes {
		objectIndex := positions[objectKey{name: key.table, kind: "table"}]
		objects[objectIndex].Indexes = append(objects[objectIndex].Indexes, index)
	}
	for i := range objects {
		sort.Slice(objects[i].Indexes, func(a, b int) bool { return objects[i].Indexes[a].Name < objects[i].Indexes[b].Name })
	}
	return nil
}

var _ drivercontract.CatalogDriver = Driver{}
