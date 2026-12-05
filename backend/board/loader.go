package board

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

func LoadPackageFS(fsys fs.FS, dir string) (Package, error) {
	var pkg Package
	manifestData, err := fs.ReadFile(fsys, path.Join(dir, "manifest.yaml"))
	if err != nil {
		return Package{}, fmt.Errorf("读取看板 manifest 失败: %w", err)
	}
	if err := yaml.Unmarshal(manifestData, &pkg.Manifest); err != nil {
		return Package{}, fmt.Errorf("解析看板 manifest 失败: %w", err)
	}
	queryData, err := fs.ReadFile(fsys, path.Join(dir, "queries.yaml"))
	if err != nil {
		return Package{}, fmt.Errorf("读取看板内容查询失败: %w", err)
	}
	var queryDocument struct {
		DataSource SeedDataSource `yaml:"data_source"`
		Queries    []SeedQuery    `yaml:"queries"`
	}
	if err := yaml.Unmarshal(queryData, &queryDocument); err != nil {
		return Package{}, fmt.Errorf("解析看板内容查询失败: %w", err)
	}
	pkg.DataSource = queryDocument.DataSource
	pkg.Queries = queryDocument.Queries
	return normalizePackage(pkg)
}

func LoadPackagesFS(fsys fs.FS, root string) ([]Package, error) {
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return nil, fmt.Errorf("读取内容包目录失败: %w", err)
	}
	packages := make([]Package, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pkg, err := LoadPackageFS(fsys, path.Join(root, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("加载内容包 %s: %w", entry.Name(), err)
		}
		packages = append(packages, pkg)
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("内容包目录 %s 为空", root)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].Manifest.ID < packages[j].Manifest.ID })
	return packages, nil
}

func IsYAML(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".yaml")
}
