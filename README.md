# go-tab

go-tab 是 BI 报表平台的公开核心仓，提供专业版与交付版可依赖的扩展契约和基础设施。

当前 `0.1.0` 是首个核心版本，包含：

- `backend/app`：产品模块、迁移模块和 Gin 应用装配契约；
- `backend/database`：`core` / `pro` / `customer` 独立数据库迁移命名空间；
- `backend/routes`：外部管理路由域注册与确定性排序。

本版本不包含客户看板、业务 SQL、菜单种子、真实数据、环境配置或原有仓库历史。完整前端和管理台将按允许清单逐步审计后迁入。

## 快速开始

```bash
go test ./...
go vet ./...
```

## 模块装配

```go
package main

import (
	"log"
	"net/http"

	"github.com/go-tab/go-tab/backend/app"
	"github.com/gin-gonic/gin"
)

func main() {
	application, err := app.New(app.Options{
		Engine: gin.New(),
		CoreRoutes: func(engine *gin.Engine) error {
			engine.GET("/healthz", func(c *gin.Context) {
				c.Status(http.StatusOK)
			})
			return nil
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := application.Engine.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

## 数据库命名空间

`core` 继续使用 `schema_migrations`；`pro` 和 `customer` 分别使用 `schema_migrations_pro` 与 `schema_migrations_customer`。各命名空间独立记录版本，产品增量不会抬升或覆盖核心版本。

## 外部管理路由

产品包可在 `init()` 中调用 `routes.RegisterAdminRouteDomain`，把管理 API 接入核心受保护路由注册表。核心路由域使用 `0–999` 的顺序段，外部域从 `1000` 起编排。

## 许可证

公开发行版采用 **GPL-3.0-only**。需要商业授权的闭源组合或交付场景，请与项目维护者另行签订商业许可协议。完整条款见 [LICENSE](LICENSE)。
