package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/datasource"
)

var (
	ErrNotFound = errors.New("目录对象不存在")
	ErrTooLarge = errors.New("目录结果超过上限")
)

type ServiceOptions struct {
	Sources  *datasource.Service
	Registry *datasource.DriverRegistry
	Timeout  time.Duration
}

type Service struct {
	sources  *datasource.Service
	registry *datasource.DriverRegistry
	timeout  time.Duration
}

func NewService(options ServiceOptions) (*Service, error) {
	if options.Sources == nil || options.Registry == nil {
		return nil, errors.New("目录服务依赖数据源服务与驱动注册表")
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Service{sources: options.Sources, registry: options.Registry, timeout: timeout}, nil
}

type ObjectSummary struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type SchemaSummary struct {
	Name    string          `json:"name"`
	Objects []ObjectSummary `json:"objects"`
}

type Tree struct {
	DataSourceID uint            `json:"data_source_id"`
	Name         string          `json:"name"`
	Driver       string          `json:"driver"`
	Schemas      []SchemaSummary `json:"schemas"`
}

type Object struct {
	DataSourceID uint                       `json:"data_source_id"`
	Schema       string                     `json:"schema"`
	Name         string                     `json:"name"`
	Type         string                     `json:"type"`
	Comment      string                     `json:"comment"`
	Columns      []datasource.CatalogColumn `json:"columns"`
	Indexes      []datasource.CatalogIndex  `json:"indexes"`
}

func (s *Service) Tree(ctx context.Context, sourceID uint) (Tree, error) {
	source, snapshot, err := s.read(ctx, sourceID)
	if err != nil {
		return Tree{}, err
	}
	result := Tree{DataSourceID: source.ID, Name: source.Name, Driver: source.Driver, Schemas: make([]SchemaSummary, 0, len(snapshot.Schemas))}
	for _, schema := range snapshot.Schemas {
		item := SchemaSummary{Name: schema.Name, Objects: make([]ObjectSummary, 0, len(schema.Objects))}
		for _, object := range schema.Objects {
			item.Objects = append(item.Objects, ObjectSummary{Name: object.Name, Type: object.Type})
		}
		result.Schemas = append(result.Schemas, item)
	}
	return result, nil
}

func (s *Service) Tables(ctx context.Context, sourceID uint, schemaName string) ([]ObjectSummary, error) {
	_, snapshot, err := s.read(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	schema, err := findSchema(snapshot, schemaName)
	if err != nil {
		return nil, err
	}
	items := make([]ObjectSummary, 0, len(schema.Objects))
	for _, object := range schema.Objects {
		items = append(items, ObjectSummary{Name: object.Name, Type: object.Type})
	}
	return items, nil
}

func (s *Service) Object(ctx context.Context, sourceID uint, schemaName, objectName, objectType string) (Object, error) {
	_, snapshot, err := s.read(ctx, sourceID)
	if err != nil {
		return Object{}, err
	}
	schema, err := findSchema(snapshot, schemaName)
	if err != nil {
		return Object{}, err
	}
	for _, object := range schema.Objects {
		if object.Name == objectName && (objectType == "" || object.Type == objectType) {
			return Object{
				DataSourceID: sourceID, Schema: schema.Name, Name: object.Name, Type: object.Type,
				Comment: object.Comment, Columns: nonNilColumns(object.Columns), Indexes: nonNilIndexes(object.Indexes),
			}, nil
		}
	}
	return Object{}, ErrNotFound
}

func (s *Service) read(ctx context.Context, sourceID uint) (datasource.View, datasource.Catalog, error) {
	if sourceID == 0 {
		return datasource.View{}, datasource.Catalog{}, invalid("数据源 ID 无效")
	}
	sourceModel, err := s.sources.Source(sourceID)
	if err != nil {
		return datasource.View{}, datasource.Catalog{}, err
	}
	if !sourceModel.Enabled {
		return datasource.View{}, datasource.Catalog{}, invalid("数据源已停用")
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	source, err := s.sources.Get(sourceID)
	if err != nil {
		return datasource.View{}, datasource.Catalog{}, err
	}
	snapshot, err := s.registry.ReadCatalog(ctx, sourceModel.Driver, sourceModel.DSN)
	if err != nil {
		if ctx.Err() != nil {
			return datasource.View{}, datasource.Catalog{}, fmt.Errorf("读取数据目录被取消: %w", ctx.Err())
		}
		var validation *datasource.ValidationError
		if errors.As(err, &validation) {
			return datasource.View{}, datasource.Catalog{}, err
		}
		if errors.Is(err, datasource.ErrConnectionFailed) || errors.Is(err, datasource.ErrCatalogTooLarge) {
			return datasource.View{}, datasource.Catalog{}, err
		}
		return datasource.View{}, datasource.Catalog{}, datasource.ErrConnectionFailed
	}
	if err := validateSnapshot(snapshot); err != nil {
		return datasource.View{}, datasource.Catalog{}, err
	}
	return source, snapshot, nil
}

func findSchema(snapshot datasource.Catalog, name string) (datasource.CatalogSchema, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return datasource.CatalogSchema{}, invalid("Schema 不能为空")
	}
	for _, schema := range snapshot.Schemas {
		if schema.Name == name {
			return schema, nil
		}
	}
	return datasource.CatalogSchema{}, ErrNotFound
}

func validateSnapshot(snapshot datasource.Catalog) error {
	if len(snapshot.Schemas) > 100 {
		return ErrTooLarge
	}
	seenSchemas := make(map[string]bool)
	objects := 0
	for _, schema := range snapshot.Schemas {
		if schema.Name == "" || len(schema.Name) > 128 || seenSchemas[schema.Name] {
			return invalid("目录 Schema 名称无效或重复")
		}
		seenSchemas[schema.Name] = true
		objects += len(schema.Objects)
		if objects > 5000 {
			return ErrTooLarge
		}
		for _, object := range schema.Objects {
			if object.Name == "" || len(object.Name) > 128 || (object.Type != "table" && object.Type != "view") {
				return invalid("目录对象元数据无效")
			}
			if len(object.Columns) > 1000 || len(object.Indexes) > 100 {
				return ErrTooLarge
			}
		}
	}
	return nil
}

func nonNilColumns(items []datasource.CatalogColumn) []datasource.CatalogColumn {
	if items == nil {
		return []datasource.CatalogColumn{}
	}
	return items
}

func nonNilIndexes(items []datasource.CatalogIndex) []datasource.CatalogIndex {
	if items == nil {
		return []datasource.CatalogIndex{}
	}
	return items
}

func invalid(format string, args ...any) error {
	return datasource.InvalidRequest(format, args...)
}
