# 0.2.3 pro 模块与私有内容包契约

## 边界

`go-tab pro` 是同一产品入口显式装配的增量，不是独立 Go module、Go `plugin` 热加载或跨仓源码依赖。核心包不 import pro；只有 `backend/cmd/server` 同时装配 core 与可选 pro。真实客户内容应位于独立 pro/private 仓，本仓只包含无业务秘密的示例内容包。

当前最小切片：

- `backend/pro`：专业版保存视图 API 与独立迁移。
- `pro_saved_views`：规范化专业版表，主键 `id`，审计时间 `created_at` / `updated_at`。
- `schema_migrations_pro`：独立 pro 版本域，当前 v1。
- `backend/board/content/pro/operations`：私有 `pro-operations` 示例内容包。
- `GO_TAB_PRO_ENTITLEMENT`：部署侧显式授权开关。

core 仍为 v5。pro 迁移不修改 core 台账，不删除未知 customer/pro 表，也不自动降级或清理增量数据。

## 授权开关

只有命令显式传入 `-pro` 时才读取授权：

```json
{
  "product": "go-tab-pro",
  "features": ["pro.saved_views", "pro.boards"],
  "expires_at": "2027-12-31T00:00:00Z"
}
```

- 产品必须精确为 `go-tab-pro`。
- 功能列表不能为空；`migrate-pro` 要求 `pro.saved_views`，私有内容包要求 `pro.boards`，`serve -pro` 要求两者。
- `expires_at` 必须存在且晚于当前时间。
- JSON 损坏、产品错误、功能缺失、过期均 fail-closed，拒绝迁移或启动。
- 未传 `-pro` 时不读取授权，即使环境变量损坏也保持开源行为。
- 该 JSON 是部署配置，不是密码学许可证，不提供签名、密钥或防篡改保证；生产授权真实性由部署与分发流程负责。不得把客户数据、密码、令牌或 DSN 放入授权配置。

## 升级与关闭

已有开源 core v5 或更高版本数据库原地升级：

```bash
go run ./backend/cmd/server backup -db data/go_tab.db -output data/go_tab.db.bak
export GO_TAB_PRO_ENTITLEMENT='<有效授权 JSON>'
go run ./backend/cmd/server migrate-pro -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate-pro -db data/go_tab.db
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package pro-operations -pro -dry-run
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package pro-operations -pro
go run ./backend/cmd/server serve -db data/go_tab.db -frontend frontend/dist -addr 127.0.0.1:8080 -pro
```

`migrate-pro` 先验证 core 结构（当前产品为 core v6），再在单事务中创建 pro 表、同步权限与 pro 台账，提交前验证 pro，提交后再次验证 core。重复执行幂等；数据库 pro 版本高于程序时拒绝。

关闭增量只需移除 `-pro` 并重启：

- `/api/pro/saved-views` 不注册。
- `/api/boards` 不包含 `pro-operations`，私有组件不可执行。
- pro 表、台账、已安装内容数据和权限目录保留，避免破坏数据兼容。
- core（当前为 v6）与全部开源路由保持不变。

程序回滚使用上一开源二进制；若需数据库回滚，先停止服务，恢复迁移前备份到新目标，再由部署流程替换。不得直接删除 pro 表或权限目录作为常规关闭流程。

## API 与权限

| 方法 | 路径 | 权限 | 主要边界 |
| --- | --- | --- | --- |
| GET | `/api/pro/saved-views` | `pro.saved_views.read` | 按 ID 排序 |
| POST | `/api/pro/saved-views` | `pro.saved_views.write` | 名称唯一；config 必须为 JSON 对象 |
| DELETE | `/api/pro/saved-views/:id` | `pro.saved_views.write` | 不存在返回 404 |
| GET | `/api/boards` | 身份与 manifest 权限 | pro 看板要求 `pro.board.read` |
| POST | `/api/boards/:id/widgets/:widget/execute` | `pro.board.read` 与查询执行权限 | 复用只读查询安全边界 |

匿名请求返回 401，已认证但无权限返回 403。名称冲突返回 409，非法 JSON/ID 返回 400，内部错误不泄漏数据库细节。内置 admin 在 pro 迁移时获得新增权限；其他角色不自动扩大授权。

## 验证证据

- `backend/pro/entitlement_test.go`：空配置、损坏、错误产品、空功能、缺失/过期时间、功能缺失。
- `backend/pro/schema_test.go`：core v5 原地升级 pro v1、core 台账不变、重复迁移、权限目录与 admin 授权、高版本拒绝。
- `backend/pro/module_test.go`：匿名/越权、CRUD、重复名称、非法 config、内部错误脱敏。
- `backend/board/content/pro/registry_test.go`：私有 manifest、查询命名与注册表契约。
- `backend/cmd/server/pro_test.go`：CLI dry-run/apply/repeat、内容安装、默认关闭、损坏授权 fail-closed、关闭后恢复开源装配。

CI 的 `pro-runtime` job 运行上述测试及 pro race 回归。完整浏览器/API 验收记录见替换台账。
