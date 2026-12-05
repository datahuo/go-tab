// Package pro 装配专业版示例私有内容包；真实客户内容应位于独立 pro/private 仓。
package pro

import (
	"embed"

	"github.com/go-tab/go-tab/backend/board"
)

//go:embed operations/*.yaml
var content embed.FS

// Packages 返回仅在 pro 授权装配时加载的内容包。
func Packages() ([]board.Package, error) {
	pkg, err := board.LoadPackageFS(content, "operations")
	if err != nil {
		return nil, err
	}
	return []board.Package{pkg}, nil
}
