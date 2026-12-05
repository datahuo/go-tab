package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

func validateFrontend(root string) error {
	info, err := os.Stat(filepath.Join(root, "index.html"))
	if err != nil {
		return fmt.Errorf("前端构建产物不存在，请先构建 frontend：%w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("前端 index.html 不是普通文件")
	}
	return nil
}

func spaHandler(root string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Status(http.StatusMethodNotAllowed)
			return
		}
		if c.Request.URL.Path == "/api" || strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "接口不存在"})
			return
		}

		clean := filepath.Clean(strings.TrimPrefix(c.Request.URL.Path, "/"))
		if clean == "." {
			clean = "index.html"
			c.Header("Cache-Control", "no-cache")
		}
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
			c.Status(http.StatusBadRequest)
			return
		}
		candidate := filepath.Join(root, filepath.FromSlash(clean))
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() {
			c.File(candidate)
			return
		}

		acceptsHTML := strings.Contains(c.Request.Header.Get("Accept"), "text/html")
		if filepath.Ext(clean) == "" || acceptsHTML {
			c.Header("Cache-Control", "no-cache")
			c.File(filepath.Join(root, "index.html"))
			return
		}
		c.Status(http.StatusNotFound)
	}
}
