package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

const (
	maxCatalogObjects = 5000
	maxCatalogColumns = 1000
	maxCatalogIndexes = 100
)

// ReadCatalog 通过 PRAGMA 读取当前文件中的表、视图、列和索引。
func (Driver) ReadCatalog(ctx context.Context, dsn string) (drivercontract.Catalog, error) {
	session, err := (Driver{}).OpenReadOnly(ctx, dsn)
	if err != nil {
		return drivercontract.Catalog{}, err
	}
	defer func() { _ = session.Close() }()

	rows, err := session.QueryContext(ctx, `SELECT name, type FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY type, name LIMIT ?`, maxCatalogObjects+1)
	if err != nil {
		return drivercontract.Catalog{}, errors.New("读取 SQLite 目录失败")
	}
	objects, err := scanCatalogObjects(rows)
	if err != nil {
		return drivercontract.Catalog{}, err
	}
	if len(objects) > maxCatalogObjects {
		return drivercontract.Catalog{}, fmt.Errorf("%w: SQLite 目录对象", drivercontract.ErrCatalogTooLarge)
	}
	for i := range objects {
		if err := readSQLiteObject(ctx, session, &objects[i]); err != nil {
			return drivercontract.Catalog{}, err
		}
	}
	return drivercontract.Catalog{Schemas: []drivercontract.CatalogSchema{{Name: "main", Objects: objects}}}, nil
}

type catalogRow struct {
	name string
	kind string
}

func scanCatalogObjects(rows *sql.Rows) ([]drivercontract.CatalogObject, error) {
	defer func() { _ = rows.Close() }()
	items := make([]drivercontract.CatalogObject, 0)
	for rows.Next() {
		var row catalogRow
		if err := rows.Scan(&row.name, &row.kind); err != nil {
			return nil, errors.New("解析 SQLite 目录失败")
		}
		items = append(items, drivercontract.CatalogObject{Name: row.name, Type: row.kind, Columns: []drivercontract.CatalogColumn{}, Indexes: []drivercontract.CatalogIndex{}})
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("读取 SQLite 目录失败")
	}
	return items, nil
}

func readSQLiteObject(ctx context.Context, session drivercontract.ReadOnlySession, object *drivercontract.CatalogObject) error {
	quoted := quoteSQLiteIdentifier(object.Name)
	rows, err := session.QueryContext(ctx, "PRAGMA table_info("+quoted+")")
	if err != nil {
		return errors.New("读取 SQLite 列信息失败")
	}
	columns, err := scanSQLiteColumns(rows)
	if err != nil {
		return err
	}
	if len(columns) > maxCatalogColumns {
		return fmt.Errorf("%w: SQLite 对象列", drivercontract.ErrCatalogTooLarge)
	}
	object.Columns = columns
	if object.Type == "view" {
		return nil
	}
	rows, err = session.QueryContext(ctx, "PRAGMA index_list("+quoted+")")
	if err != nil {
		return errors.New("读取 SQLite 索引失败")
	}
	type indexHeader struct {
		name   string
		unique bool
	}
	headers := make([]indexHeader, 0, maxCatalogIndexes+1)
	for rows.Next() {
		var seq, partial int
		var origin string
		var header indexHeader
		if err := rows.Scan(&seq, &header.name, &header.unique, &origin, &partial); err != nil {
			_ = rows.Close()
			return errors.New("解析 SQLite 索引失败")
		}
		if strings.HasPrefix(header.name, "sqlite_autoindex_") {
			continue
		}
		headers = append(headers, header)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return errors.New("读取 SQLite 索引失败")
	}
	if len(headers) > maxCatalogIndexes {
		return fmt.Errorf("%w: SQLite 对象索引", drivercontract.ErrCatalogTooLarge)
	}
	sort.Slice(headers, func(i, j int) bool { return headers[i].name < headers[j].name })
	for _, header := range headers {
		indexRows, err := session.QueryContext(ctx, "PRAGMA index_info("+quoteSQLiteIdentifier(header.name)+")")
		if err != nil {
			return errors.New("读取 SQLite 索引列失败")
		}
		index := drivercontract.CatalogIndex{Name: header.name, Unique: header.unique, Columns: []string{}}
		for indexRows.Next() {
			var seqno, cid int
			var name sql.NullString
			if err := indexRows.Scan(&seqno, &cid, &name); err != nil {
				_ = indexRows.Close()
				return errors.New("解析 SQLite 索引列失败")
			}
			if name.Valid {
				index.Columns = append(index.Columns, name.String)
			}
		}
		err = indexRows.Err()
		_ = indexRows.Close()
		if err != nil {
			return errors.New("读取 SQLite 索引列失败")
		}
		object.Indexes = append(object.Indexes, index)
	}
	return nil
}

func scanSQLiteColumns(rows *sql.Rows) ([]drivercontract.CatalogColumn, error) {
	defer func() { _ = rows.Close() }()
	columns := make([]drivercontract.CatalogColumn, 0)
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return nil, errors.New("解析 SQLite 列信息失败")
		}
		column := drivercontract.CatalogColumn{Name: name, Type: columnType, Nullable: notNull == 0, PrimaryKey: pk > 0}
		if defaultValue.Valid {
			value := defaultValue.String
			column.Default = &value
		}
		columns = append(columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("读取 SQLite 列信息失败")
	}
	return columns, nil
}

func quoteSQLiteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

var _ drivercontract.CatalogDriver = Driver{}
