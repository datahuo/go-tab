package auth

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const ContextIdentity = "go_tab_identity"

func Current(c *gin.Context) (Identity, bool) {
	identity, ok := c.Get(ContextIdentity)
	if !ok {
		return Identity{}, false
	}
	value, ok := identity.(Identity)
	return value, ok
}

func (s *Service) Guard(skip ...string) gin.HandlerFunc {
	public := make(map[string]bool, len(skip))
	for _, path := range skip {
		public[path] = true
	}
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		// 认证只保护 API；SPA 页面和静态资源必须可加载，登录页才能正常显示。
		if path != "/api" && !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		if public[c.FullPath()] {
			c.Next()
			return
		}
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			abortError(c, http.StatusUnauthorized, "unauthorized", "请先登录")
			return
		}
		identity, err := s.Authenticate(strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))
		if err != nil {
			abortError(c, http.StatusUnauthorized, "unauthorized", "会话无效或已过期")
			return
		}
		c.Set(ContextIdentity, identity)
		c.Next()
	}
}

func Require(code, resourceType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, ok := Current(c)
		if !ok {
			abortError(c, http.StatusUnauthorized, "unauthorized", "请先登录")
			return
		}
		var resourceID uint
		if raw := c.Param("id"); raw != "" {
			value, err := strconv.ParseUint(raw, 10, 64)
			if err != nil || value == 0 || value > uint64(^uint(0)>>1) {
				abortError(c, http.StatusBadRequest, "invalid_request", "资源 ID 无效")
				return
			}
			resourceID = uint(value)
		}
		if !identity.Allowed(code, resourceType, resourceID) {
			abortError(c, http.StatusForbidden, "forbidden", "没有执行该操作的权限")
			return
		}
		c.Next()
	}
}

func RequireAny(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, ok := Current(c)
		if !ok || !identity.HasAny(code) {
			abortError(c, http.StatusForbidden, "forbidden", "没有执行该操作的权限")
			return
		}
		c.Next()
	}
}

func abortError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}
