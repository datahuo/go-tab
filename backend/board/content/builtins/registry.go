// Package builtins 装配开源产品内置的演示看板内容包。
package builtins

import (
	"embed"

	"github.com/go-tab/go-tab/backend/board"
)

//go:embed demo/*.yaml
var content embed.FS

func Packages() ([]board.Package, error) {
	pkg, err := board.LoadPackageFS(content, "demo")
	if err != nil {
		return nil, err
	}
	return []board.Package{pkg}, nil
}

func NewRegistry() (*board.Registry, error) {
	packages, err := Packages()
	if err != nil {
		return nil, err
	}
	return board.NewRegistry(packages...)
}
