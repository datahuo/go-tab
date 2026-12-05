# go-table1 → go-tab 替换台账

## 状态口径

```text
候选 → 契约已定 → 已实现 → 双仓对照 → 已验收 → 已切换 → 旧实现已退役
```

“已实现”只表示 go-tab 中存在可测试实现，不表示已经替代 go-table1。每个切片必须完成参照审计、契约定义、同一脱敏案例对照、只读/影子验证、开关切换、观察期与回滚验证，才能退役旧实现。

## 产品功能对齐台账（2026-11-30 基线）

本台账按 go-table1 的真实管理入口逐项跟踪产品能力，不再把注册制、迁移、发行等基础设施进度当作功能完成度。状态口径：`缺失 / 部分实现 / 已实现待对照 / 双仓对照通过 / 已验收`。

| # | 功能入口 | go-table1 参照 | go-tab 现状 | 迁移 | 状态 |
| --- | --- | --- | --- | --- | --- |
| 1 | 个人工作台 | `AdminConsole/Workspace` | 登录落地、功能搜索、权限过滤、最近访问与清空；个人空间入口为后续阶段占位 | core v6 | 已实现待对照 |
| 2 | 数据源管理 | `AdminConsole/Datasources`、`handlers/datasources` | 有 SQLite/MySQL 结构化连接、CRUD、连接测试、只读驱动、单选工具栏和深链；目录见第 3 项 | core v2 | 已实现待对照 |
| 3 | 数据目录 | `AdminConsole/Data`、`service/datasources/catalog*` | MySQL/SQLite Schema、表/视图、列、主键、索引和注释；目录页面、资源授权、超时/上限、深链恢复；真实 MySQL 与双视口浏览器验收通过 | 无需新表，core v6 | 已实现待对照 |
| 4 | 查询工作台 | `AdminConsole/Query`、`handlers/queryapi` | 仅有持久化查询表单，无多标签、临时执行、收藏和最近执行 | core v3 | 部分实现 |
| 5 | SQL 管理 | `AdminConsole/SQLs`、`handlers/sqlsnippets` | 无 Topic、版本、生命周期、调用统计 | 待 core v8 | 缺失 |
| 6 | 个人空间 | `AdminConsole/PersonalSpace`、`handlers/personalspace` | 无文件、电子表格或发布能力 | 待 core v10 | 缺失 |
| 7 | 页面台账 | `AdminConsole/System/PageRegistry`、`handlers/boardpages` | 仅有 manifest 看板列表，无页面版本台账 | 待 core v9 | 缺失 |
| 8 | 页面发布 | `AdminConsole/System/PagePublish`、`handlers/pagepublish` | 仅有发布状态记录，无页面快照、直接访问和分享策略 | core v5 | 部分实现 |
| 9 | 看板/分享/嵌入 | `AdminConsole/Embed`、`handlers/publishapi` | 有演示 manifest 运行页；无匿名分享、嵌入和版本化发布页 | 待 core v9 | 部分实现 |
| 10 | 大屏管理 | `AdminConsole/System/ScreenManager`、`handlers/screendesigns` | 无大屏实例、布局和投屏预览 | 待 core v11 | 缺失 |
| 11 | 主题管理 | `AdminConsole/System/Themes` | 仅前端内置主题切换，无管理页和看板主题命名空间 | 待 core v11 | 部分实现 |
| 12 | 首页配置 | `AdminConsole/System/HomeConfig` | 无首页模块配置 | 待 core v11 | 缺失 |
| 13 | 菜单可见性 | `AdminConsole/System/MenuVisibility` | 仅有权限过滤，无角色/用户可见性配置 | 待 core v12 | 缺失 |
| 14 | 页面导航 | `AdminConsole/System/PageMenus`、`handlers/pagemenus` | 仅有构建期 definition，无数据库导航映射 | 待 core v12 | 缺失 |
| 15 | 组织管理 | `AdminConsole/System/Org` | 无组织和部门模型 | 待 core v12 | 缺失 |
| 16 | 用户授权 | `AdminConsole/System/UserGrants` | 仅角色授权，无独立用户资源授权页 | core v4 | 部分实现 |
| 17 | 角色授权 | `AdminConsole/System/RoleGrants` | 有 JSON 授权表单，无可视化矩阵 | core v4 | 部分实现 |
| 18 | 访问策略 | `AdminConsole/System/AuthPolicies` | 无页面、分享和发布策略管理 | 待 core v12 | 缺失 |
| 19 | 数据策略 | `AdminConsole/System/DataPolicies` | 无数据范围和 SQL 路由策略 | 待 core v12 | 缺失 |
| 20 | 审计运维 | `AdminConsole/System/Audit` | 有审计 API 和指标，无操作/访问/慢 SQL/页面访问页面 | core v5 | 部分实现 |
| 21 | 接口测试 | `AdminConsole/ApiTester` | 无接口测试页 | 无独立表 | 缺失 |
| 22 | 路由代理 | `AdminConsole/System/RouteProxies`、`handlers/routeproxy` | 无代理配置与 SSRF 防护 | 待 core v13 | 缺失 |
| 23 | 组件模板 | `AdminConsole/System/AssembledWidgets` | 有引擎定义，无可复用组件模板管理 | 待 core v13 | 缺失 |
| 24 | 开发者工具 | `AdminConsole/DevTools` | 有运行时信息、Schema 表/视图清单与列定义只读诊断页 | 无独立表 | 已实现待对照 |
| 25 | 外部服务 | `AdminConsole/System/Assistant`、`handlers/externalproxy` | 通用外部服务接线：配置驱动的发现（`config/external_services.d/*.yaml`）、健康检查与入口列表；不代理请求、不内嵌特定业务助手；共享密钥永不离开服务端 | 无独立表 | 已实现待对照 |

## 当前切片

| 切片 | go-table1 参照 | go-tab 目标 | 数据库/API 映射 | 当前状态 | 验收证据 | 切换与回滚 |
| --- | --- | --- | --- | --- | --- | --- |
| 应用与迁移骨架 | `packages/backend/app`、`routes`、`database` | `backend/app`、`backend/routes`、`backend/database`、`backend/cmd/server` | core 使用 `schema_migrations`；pro/customer 台账独立；0.2.0 起 core v1–v4 显式步骤，0.2.1 增加 v5；单事务、提交前校验与备份恢复 | 已实现 | 独立 migrate/serve；命名空间、旧库升级、失败回滚、备份恢复与 CLI 测试 | 两仓独立运行；回滚为上一 go-tab 二进制和迁移前备份 |
| DataMount | `packages/backend/models/models.go` 的 `SQLSnippet`；`handlers/sqlsnippets`；`service/sqlsnippets` | `backend/mount`；`schema/http/go-tab.openapi.yaml`；`frontend/src/components` | **无直接表映射**。`SQLSnippet` 的 `sql_text` 仅对应 `data_mounts.sql` 的查询语义；`params`/`meta` 需显式转换；`api_route`、数据源、版本、缓存、生命周期、权限均未迁移 | 双仓对照 | DataMount schema、CRUD、只读查询、参数绑定、迁移保留测试；0.2.2 真实双仓 `mount-create`/`mount-query`/`mount-delete` 对照通过 | 不得直接切换现有 SQLSnippet 路由；保留 go-table1。切换台账默认 legacy，未进入观察期；回滚删除本次验收数据 |
| 表格引擎扩展点 | go-table1 的 Antd Table 与 VTable 适配分散在业务组件和配置中；`AdminConsole/SQLs/components/SqlTable.tsx` 仅是管理列表，不是挂载渲染器 | `backend/mount/enginecontract`、`mount/engines`；`frontend/src/engines/*/definition.tsx` | 仅共享 `columns`；Antd 与 VTable 私有配置严格隔离 | 已实现 | 注册表查重/排序/隔离、双引擎默认值和非法键、自定义引擎、前端构建与浏览器回归 | 由产品入口注册表控制装配；关闭扩展即恢复开源 builtins。旧业务组件不删除 |
| 数据源管理 | go-table1 `models.DataSource`、数据源 handlers/services、管理台数据源页面 | `backend/datasource`、`drivers/sqlite`、`drivers/mysql`、`frontend/src/pages/DataSourcesPage.tsx` | 新建规范化 `data_sources` 表；结构化连接由服务端构造 DSN，凭据仅服务端保存，API 与日志脱敏；MySQL 只读事务与 SQLite query_only | 已实现待对照 | 驱动注册表、结构化连接/密码保留、SQLite 回归、MySQL 8.4 真实集成、CRUD/API 脱敏、桌面与移动浏览器验收；go-table1 双仓行为对照未完成 | 两仓独立运行；切换台账默认 legacy，未进入观察期；回滚使用上一 go-tab 二进制与迁移前备份，不迁移真实凭据 |
| 持久化查询 | go-table1 SQLSnippet 查询、参数与数据源关联能力 | `backend/query`、`frontend/src/pages/QueriesPage.tsx` | 新建规范化 `query_definitions` 表，通过 `data_source_id` 显式关联；权限码与资源级授权由认证切片提供，缓存与内容版本不在本切片 | 双仓对照 | 参数/只读/超时/截断/重复列/引用保护测试，v1→v3 迁移，OpenAPI 与浏览器验收；0.2.2 真实双仓 SELECT 对照通过，写 SQL 边界已显式声明非等价 | 两仓独立运行；查询切片不得仅凭当前用例标记完全等价或切换；回滚使用上一 go-tab 二进制与迁移前备份，不迁移业务 SQL 或真实数据 |
| 认证与权限 | go-table1 用户、会话、角色与路由鉴权能力 | `backend/auth`、`frontend/src/AuthGate.tsx`、`frontend/src/pages/AdminPage.tsx` | 新建 `users`、`roles`、`permissions`、`user_roles`、`role_permissions`、`sessions`；权限码与资源级授权为 go-tab 新契约，不直接映射旧表 | 双仓对照 | 匿名/伪造令牌、会话过期/吊销、viewer 越权、资源列表过滤、跨资源 403、管理员保护、初始化幂等、凭据脱敏与浏览器验收；0.2.2 真实双仓登录成功/失败、匿名 me、已认证 me 对照通过 | 两仓独立运行；切换台账默认 legacy，未进入观察期；回滚使用上一 go-tab 二进制与迁移前备份，不迁移真实用户、密码或凭据 |
| 管理 Shell | go-table1 管理页 manifest、静态菜单与主题 | `frontend/src/shell`、`frontend/src/App.tsx`、`frontend/src/pages/*/definition.tsx` | 仅前端构建期注册契约，不改变数据库和 HTTP API；客户内容仍只进入私有内容包 | 已实现 | 页面/主题自动发现、查重/排序、权限过滤、生命周期、离开守卫、临时新增页面探针、构建与浏览器验收；双仓对照未完成 | 回滚到 0.1.4 前端与二进制；不迁移数据，不删除 go-table1 旧 Shell |
| 看板内容包 | go-table1 Boards 与 bindings | `backend/board`、`backend/board/content/builtins/demo`、`frontend/src/pages/boards` | 客户看板、SQL、指标、种子和 bindings 只进入私有内容包；演示内容显式安装到规范化数据源与查询表，安装行为不修改 core schema（当前产品为 v6） | 已实现 | manifest/binding 校验、内容安装 dry-run/apply/repeat/conflict、权限与只读执行测试、OpenAPI 0.1.6、桌面与 390×844 浏览器验收；双仓对照未完成 | 两仓独立运行；回滚到 0.1.5 二进制与迁移前备份，不迁移客户内容，不删除 go-table1 旧看板 |
| pro 保存视图与私有内容包 | 无直接旧仓映射；属于商业增量边界 | `backend/pro`、`backend/board/content/pro`、`docs/pro-module.md` | 独立 `pro_saved_views` 与 `schema_migrations_pro` v1；权限目录补充 `pro.saved_views.read/write`、`pro.board.read`；core 最低 v5，当前为 v6 | 已实现 | 授权 fail-closed、core 原地升级、幂等、权限与 CRUD、内容包注册、开启/关闭真实浏览器验收 | 移除 `-pro` 即恢复开源路由与内容包；增量数据保留；数据库回滚使用迁移前备份 |
| 1.0.0 发行与安全升级 | go-table1 保留为遗留交付和实验参照，不作为新功能真源 | `scripts/release.sh`、`scripts/verify-release.sh`、`backend/cmd/server/upgrade.go`、`docs/release-matrix.md`、`docs/retirement-checklist.md` | 五平台纯 Go 归档、SHA-256、版本注入；core/pro 独立迁移与升级前一致性备份 | 已实现 | 五平台构建与校验、发行二进制 migrate/content/bootstrap/serve/login/API smoke、legacy v4 升级恢复回滚、发行包浏览器验收 | 程序回滚使用上一二进制；数据库回滚恢复到新目标；go-table1 旧源码不删除，角色收敛为遗留与实验参照 |
| 确定性迁移与备份恢复 | go-table1 `packages/backend/database` 的迁移与回滚实践 | `backend/database`、`backend/product/schema.go`、`backend/cmd/server`、`docs/migration-compatibility.md` | core 当前为 v6；v1–v4 改为显式步骤，v5 新增发布/审计表，v6 新增工作台最近访问；旧最终版本台账补齐但不重放；pro/customer 与未知表隔离；备份恢复为 CLI 契约 | 已实现 | 新库、v1/v2/v3/v4/v5 升级、最终版本旧库、未知表、重复迁移、更高版本拒绝、SQL/After/Finalize 失败回滚、备份恢复与完整性校验测试 | 升级前 backup；失败事务自动回滚；程序回滚使用上一二进制；数据库回滚恢复到新目标后再由部署流程替换 |
| 发布、审计与可观测性 | go-table1 的发布状态、审计与运行观测实践 | `backend/operations`、`backend/observability`、`backend/logging`、`frontend/src/api/client.ts` | 新增 core v5 `releases`、`audit_events` 与 `ops.manage`；发布/撤回状态与审计同事务；HTTP 日志、健康与指标不改变业务表 | 已实现 | 发布冲突、重复撤回、越权、审计原子性/脱敏、request id、panic recovery、健康降级、指标和旧管理员权限补齐测试；真实服务 API 与浏览器登录验收；双仓对照未完成 | 业务撤回调用 withdraw API；程序回滚使用 0.2.0 二进制与迁移前备份，v5 表可保留；不迁移 go-table1 审计数据或凭据 |
| 开发者工具 | go-table1 `AdminConsole/DevTools` 的环境与 Schema 诊断 | `backend/devtools`、`frontend/src/pages/devtools`、`schema/http/go-tab.openapi.yaml` | 无新表；复用 core schema 与 `ops.manage`；只读诊断：运行时信息、sqlite_master 表/视图清单与 PRAGMA 列定义；所有写操作仍走 CLI，不提供绕过权限或只读边界的后门 | 已实现待对照 | `NewService` 参数校验、Runtime 不含凭据、Tables 排除 sqlite_* 与行数估算、Columns 安全标识符校验与 SQL 注入拦截、匿名 401/非 ops 403、OpenAPI 契约与引用、前端 Shell 注册与构建；双仓对照未完成 | 两仓独立运行；切换台账默认 legacy，未进入观察期；回滚删除本次实现，不涉及数据迁移 |
| 外部服务 | go-table1 `handlers/externalproxy` 的配置加载与健康检查、`AdminConsole/System/Assistant` 的助手入口 | `backend/externalsvc`、`frontend/src/pages/externalservices`、`schema/http/go-tab.openapi.yaml`、`config/external_services.example.yaml` | 无新表；配置驱动（`EXTERNAL_SERVICES_CONFIG` 或 `config/external_services.d/*.yaml`）；只做发现、健康检查与入口跳转；不代理请求（反向代理与 SSRF 防护留给 #22 独立切片）；不内嵌任何特定业务助手；共享密钥 `token` 字段 `json:"-"`，永不序列化；未配置时返回空列表、不影响其他模块 | 已实现待对照 | `LoadEnabled` 空配置/单文件/目录/禁用跳过/重名拒绝/非法名拒绝/非法 URL 拒绝、`Service` 令牌剥离、`Health` 成功/503/不存在、匿名 401/非 ops 403、OpenAPI 契约与引用（46 路径）、前端 Shell 注册与构建；双仓对照未完成 | 两仓独立运行；切换台账默认 legacy，未进入观察期；回滚删除本次实现与配置，不涉及数据迁移 |

## 0.1.1 验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| Go 全量回归与静态检查 | `go test ./...`、`go vet ./...` | 通过 |
| 前端类型、运行时自动发现与构建 | `pnpm run check`、`pnpm run check:engines`、`pnpm run build` | 通过；运行时检查同时覆盖 `forwardRef` 图标 |
| 后端扩展不改核心 | `TestServiceAcceptsCustomEngineWithoutCoreChanges` | 通过；自定义引擎可注册、创建和列表过滤 |
| 数据兼容 | `TestDataMountSchemaContract`、`TestDataMountMigrationPreservesExistingRows`、`TestMigratePreservesDataAndUnknownProductTables` | 通过；表/列/索引、既有数据和未知 pro/customer 表均保留 |
| CLI 迁移 | 独立 SQLite 库执行 dry-run → apply → verify | 通过；dry-run 未创建或修改数据库 |
| 浏览器双引擎 | 本地验收截图 `acceptance-011-antd-desktop.png`、`acceptance-011-vtable-desktop.png`、`acceptance-011-antd-mobile-390x844.png`、`acceptance-011-vtable-mobile-390x844.png` | 创建、更新、保存、参数查询、渲染、切换均通过；控制台无 error/warning；390×844 无页面级横向溢出 |
| 验收数据清理 | 删除 ID 1、2 后 `GET /api/mounts` 返回 `{"items":[]}` | 通过；验收数据库和二进制已删除，截图仅作为本地证据不进入发行包 |

本次验收不等于双仓对照完成，DataMount 与表格引擎扩展点状态仍为“已实现”，不得据此标记 go-table1 旧实现已退役。

## 0.1.2 数据源验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 后端回归与静态检查 | `go test ./...`、`go vet ./...`、`make test` | 通过 |
| 前端类型、自动发现与构建 | `pnpm run check`、`pnpm run check:engines`、`pnpm run build`、frozen-lockfile 安装 | 通过 |
| 驱动注册与真实连接 | 注册表隔离/查重/排序测试；SQLite 打开、缺失文件、目录、内存库、远端 DSN、损坏文件测试 | 通过；连接验证读取 `sqlite_master`，重复连接可重复执行 |
| 凭据脱敏 | CRUD、列表、详情、连接成功/失败 API 测试与 GORM Silent logger 断言 | 通过；响应与日志无 DSN |
| v1→v2 迁移 | `TestMigrateUpgradesVersionOneAndRepeats`、`TestMigratePreservesDataAndUnknownProductTables` | 通过；保留挂载和未知 pro/customer 表，新增数据源表，重复迁移无变化 |
| HTTP 契约 | OpenAPI 0.1.2，8 paths / 19 schemas | YAML 可解析；包含连接失败错误码和 writeOnly DSN |
| 浏览器交互 | `acceptance-012-datasource-desktop.png`、`acceptance-012-datasource-form.png`、`acceptance-012-datasource-mobile.png` | 创建、留空编辑、连接测试、停用、删除、返回均通过；390×844 无页面级横向溢出；console error/warning 均为 0 |
| 验收数据清理 | 删除验收数据源后 `GET /api/data-sources` 返回 `{"items":[]}` | 通过；仅使用临时本地数据库，无真实凭据或数据 |

数据源管理状态为“已实现”，尚未完成 go-table1 双仓对照，不标记旧实现已退役。

## 0.1.3 持久化查询验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 后端回归与静态检查 | `go test ./...`、`go vet ./...`、`make test` | 通过 |
| 查询安全边界 | 参数默认值/必填/类型/未知参数、注入、多语句、WITH 写操作、重复执行、超时、截断和重复列测试 | 通过；重复列同时覆盖 SQLite 自动追加 `:1` 后的结果列 |
| 数据源生命周期 | 查询引用时删除数据源返回冲突；停用数据源拒绝执行 | 通过；模块依赖通过 `SourceUsage` 注入 |
| 迁移兼容 | `TestMigrateUpgradesVersionOneAndRepeats`、`TestMigratePreservesDataAndUnknownProductTables` | 通过；新增 `query_definitions`，保留既有挂载和未知 pro/customer 表 |
| 前端与 HTTP 契约 | frozen-lockfile 安装、`check`、`check:engines`、`build`；OpenAPI 0.1.3 | 通过；11 paths / 22 schemas |
| 浏览器交互 | `acceptance-013-query-desktop.png`、`acceptance-013-query-mobile.png` | 数据源创建/测试、查询创建/编辑、数字参数转换、连续执行、缺失参数、重复列、引用冲突、删除清理均通过；390×844 无页面级横向溢出；console warning 为 0，无意外应用错误 |
| 验收数据清理 | `GET /api/queries` 与 `GET /api/data-sources` 均返回 `{"items":[]}` | 通过；仅使用临时 SQLite 测试数据 |

0.1.3 只完成查询持久化与只读执行，不包含认证和用户级权限；0.1.4 必须补齐后端拒绝未认证与越权请求的契约测试后，才能声明查询权限边界完成。持久化查询仍标记“已实现”，未完成 go-table1 双仓对照，不退役旧实现。

## 0.1.4 认证与权限验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 后端回归与静态检查 | `go test ./...`、`go vet ./...`、`make test` | 通过 |
| 认证边界 | 匿名/伪造令牌 401、错误凭据、停用用户 403、会话过期/吊销、viewer 写入与管理 403 | 通过 |
| 资源级授权 | 列表过滤、跨资源详情/执行 403、授权查询执行 200 | 通过 |
| 管理员保护 | 最后一位管理员不能停用或移除角色；内置 admin 角色不可修改 | 通过 |
| 初始化与凭据 | `bootstrap-admin` 缺少环境变量拒绝、重复初始化拒绝、命令输出无密码；响应无密码哈希 | 通过 |
| schema 与迁移 | 六张认证表精确列契约；v1→v4 升级、重复迁移与未知 pro/customer 表保留 | 通过 |
| 前端与 HTTP 契约 | frozen-lockfile 安装、`check`、`check:engines`、`build`；OpenAPI 0.1.4 | 通过；19 paths / 35 schemas / 211 个内部引用有效 |
| 浏览器正式流程 | `acceptance-014-auth-login-desktop.png`、`acceptance-014-auth-admin-desktop.png`、`acceptance-014-viewer-datasource.png`、`acceptance-014-viewer-query.png`、`acceptance-014-scoped-query.png` | 登录、错误密码、角色授权回显、退出与旧令牌失效、viewer 只读、scoped 资源隔离、权限页面写操作隐藏均通过；正式流程 console warning/pageerror 为 0 |
| 浏览器视口 | 自动化浏览器实际固定为 518×689，`resizeTo` 无法改变页面视口 | 当前视口无横向溢出；390×844 未获得真实视口证据，不宣称完成移动端验收 |
| 验收数据清理 | 删除验收查询和数据源后，两个列表均返回 `{"items":[]}`；服务已停止 | 通过；仅使用隔离临时数据库，无真实凭据或业务数据 |

浏览器验收还发现并修复两个问题：认证中间件曾错误拦截 SPA 根路径导致登录页不可加载；仅拥有查询权限的用户曾缺少退出入口且返回目标无效。修复后已加入回归测试和正式浏览器复验。

认证与权限仍标记“已实现”，尚未完成 go-table1 双仓对照，不退役旧实现。

## 0.1.5 管理 Shell 验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 后端回归与静态检查 | `go test ./...`、`go vet ./...`、`make test` | 通过；新增无角色与无权限身份的登录/`me` 空数组契约测试 |
| 前端类型、注册表与构建 | `pnpm run check`、`check:engines`、`check:shell`、`build` | 通过；页面按 mounts、data-sources、queries、admin 发现，主题按 azure、jade 发现 |
| 注册边界 | `scripts/check-shell-registry.mjs` | 通过；覆盖重复 ID/路径、非法权限与主题、默认落地页、权限过滤、标题生命周期和 Shell 源码边界 |
| HTTP 契约 | OpenAPI 0.1.5，19 paths / 35 schemas / 211 个内部引用 | YAML 解析与引用解析通过；`roles`、`capabilities` 均为必填数组，不接受 null |
| 自动发现探针 | 临时新增 `pages/discovery-probe/definition.tsx` 后执行类型检查、探针检查和构建，验证后删除 | 通过；新增页面未修改 `App.tsx` 或注册表实现 |
| 浏览器正式流程 | `shell-011-mounts-desktop.png`、`shell-011-data-sources-jade.png`、`shell-011-queries-refreshed-jade.png` | 菜单 URL、直接刷新、前进/后退、标题切换、主题持久化、未保存离开确认均通过 |
| 浏览器零权限复验 | `shell-015-viewer-empty.png`、`shell-015-viewer-logout.png` | 空能力账号显示空工作台、无业务菜单、可退出；退出后 URL `/`、标题 `go-tab`、令牌清除；console warning/error/pageerror 均为 0 |
| 浏览器视口 | 自动化浏览器实际为 518×689，`resizeTo` 无法改变页面视口 | 当前视口通过；未获得 1440×900 或 390×844 真实视口证据，不宣称完成桌面/移动端专项验收 |
| 验收数据清理 | 浏览器流程未创建数据源、查询或挂载；仅使用 `/tmp` 隔离数据库，验收服务已停止 | 通过；不包含真实凭据或业务数据，临时文件不进入仓库或发行包 |

0.1.5 只完成管理 Shell 的注册制与生命周期，不包含 0.1.6 看板 manifest、运行时或内容包。管理 Shell 仍标记“已实现”，尚未完成 go-table1 双仓对照，不退役旧实现。

## 0.1.6 看板内容包验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 后端回归与静态检查 | `go test ./...`、`go vet ./...`、`make test` | 通过；覆盖 manifest 查重/排序、非法 SQL/binding/widget、安装冲突与权限边界 |
| 参数 schema 持久化 | `TestInstallNormalizesParameterDefaultsAndRepeats` | 通过；YAML 数字与 JSON 数字按值比较，显式 `default: null` 保留且重复安装幂等 |
| 内容安装契约 | 隔离 SQLite 执行 `migrate-content -dry-run` → apply → repeat | 通过；dry-run 不写入，首次缺失 3 项，重复安装缺失/冲突均为 0 |
| 未安装状态 | `GET /api/boards` 返回 manifest；组件 execute 返回 404；`board-016-not-installed-fixed.png` | 通过；页面明确提示执行 `migrate-content`，不展示成功数据 |
| HTTP 契约 | OpenAPI 0.1.6，22 paths；看板三条路径与全部内部引用校验 | 通过；manifest 不返回 SQL、DSN 或查询定义 ID |
| 管理员浏览器流程 | `board-016-admin.png` | 通过；metric 为 9999，table 为 2026-01 至 2026-03 的 9999 哨兵数据；重新执行、URL、刷新、前进/后退正常；实际桌面视口 1153×689，warning/error/pageerror 均为 0 |
| 移动端浏览器流程 | `board-016-admin-mobile-390.png` | 通过；同源 iframe 建立真实 390×844 CSS 布局视口，可用宽度 375px，无页面级横向溢出 |
| 只读权限浏览器流程 | `board-016-viewer-403.png` | 通过；仅 `board.read` 用户可读取 manifest，两个组件 execute 均返回 403 并显示明确错误，不伪装成 9999 成功数据；无 pageerror |
| 窄屏回归 | Shell 检查新增 Ant Design 零宽度覆盖断言；518×689 与 390×844 复验 | 通过；修复 `ant-layout-has-sider` 在纵向布局下将主内容宽度置 0 的问题 |
| 验收数据清理 | 停止临时服务并核对 18116 端口 | 服务已停止；隔离数据库、二进制、截图与随机凭据位于项目外 `/tmp/go-tab-board-acceptance`，文件工具拒绝删除项目外路径，需人工清理。未进入仓库或发行包 |

0.1.6 完成看板 manifest、通用运行时和演示内容包，不包含客户看板或 go-table1 双仓对照。看板内容包仍标记“已实现”，不得据此退役 go-table1 旧看板。

## 0.2.0 确定性迁移验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 显式迁移契约 | `MigrationStep`、`Set.Steps`、`Set.Finalize`；`TestNormalizeRejectsInvalidStepCoverage` | 通过；步骤连续覆盖 `1..Version`，模型表必须且只能分配一次 |
| 新库与完整台账 | `TestMigrateDryRunAndApply`、`TestMigrateWritesCompleteLedgerAndPermissionCatalog` | 通过；dry-run 不建库，apply 生成 v1–v4 台账和完整权限目录 |
| 0.1.x 兼容 | `TestMigrateUpgradesEachLegacyVersion`、`TestMigrateBackfillsFinalOnlyLegacyLedger` | 通过；v1/v2/v3 数据保留并升级，只有最终版本记录的 v4 库补齐历史台账且不重放 |
| 命名空间与未知表 | `TestMigrateUsesIndependentLedgers`、`TestMigratePreservesDataAndUnknownProductTables` | 通过；core/pro/customer 台账独立，未知 pro/customer 表和数据保留 |
| 原子失败回滚 | `TestMigrateRollsBackAllStepsOnFailure`、`TestMigrateRollsBackWhenStepAfterFails`、`TestMigrateRollsBackWhenFinalizeFails` | 通过；SQL、步骤回调和提交前处理失败均不残留业务表、台账或回调数据 |
| 幂等与版本边界 | `TestMigrateRepeatDoesNotChangeLedger`、`TestMigrateRejectsNewerDatabaseVersion` | 通过；重复执行不更新时间/描述，数据库版本高于程序时拒绝 |
| 备份恢复 | `TestBackupAndRestoreSQLite`、`TestRestoreRejectsInvalidBackup`、`TestBackupAndRestoreCommands` | 通过；`VACUUM INTO`、完整性/外键校验、0600 权限、拒绝覆盖现有目标 |
| HTTP 与 CI | OpenAPI 0.2.0，22 paths；`.github/workflows/ci.yml` | 通过；YAML/内部引用测试通过，CI 覆盖 Go test/vet/build、迁移回归和前端检查/构建 |
| 全量回归 | `go test ./...`、`go vet ./...`、前端 `check`、`check:engines`、`check:shell`、`check:boards`、`build`、`git diff --check` | 通过 |

0.2.0 完成确定性增量迁移、备份恢复和兼容矩阵，不包含 go-table1 双仓迁移对照，也不退役 go-table1。详细矩阵见 `docs/migration-compatibility.md`。

## 0.2.1 发布与运维验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 发布状态与撤回 | `TestPublishWithdrawAndAudit`、隔离服务 API smoke | 通过；发布 201、已有 active 时 409、撤回 200、重复撤回 409，撤回后无 active |
| 审计与权限 | `TestAuthenticatedUserWithoutOpsPermissionIsForbidden`、`TestAuditRecordRejectsSensitiveOversizedFields`、API 审计查询 | 通过；无 `ops.manage` 返回 403，发布/撤回及失败操作按 request id 可追溯 |
| v4→v5 兼容 | `TestMigrateDryRunAndApply`、`TestMigrateBackfillsFinalOnlyLegacyLedger`、`TestMigrateVersionFiveBackfillsAdminOpsPermission` | 通过；新库 dry-run 包含 v5 表，旧台账补齐且不重放，内置 admin 获得 `ops.manage`，其他角色不扩大授权 |
| 日志与 panic 脱敏 | `TestJSONLoggerRedactsSecretsAndSensitiveKeys`、`TestSafeGORMLoggerNeverRecordsSQLOrParameters`、`TestAuditFailureLogDoesNotLeakDatabaseError`、`TestRecoveryDoesNotLeakPanicValue`、真实服务日志扫描 | 通过；密码、令牌、DSN、请求体、SQL、底层数据库错误与 panic 值不进入日志 |
| 健康与指标 | `TestHealthHandlerReportsUnavailableDatabase`、`TestMiddlewareRequestIDMetricsAndRedaction`、API smoke | 通过；readiness 200/503 边界正确，匿名 metrics 401，授权 metrics 包含路由模板与数据库状态 |
| 浏览器与 request id | 本地临时截图 `release-021-browser-login.png`、`release-021-browser-login-error.png`；真实浏览器网络检查 | 通过；登录页和错误提示正常，前端请求携带非空 UUID request id，健康 200、匿名指标 401；console/pageerror 为 0，无横向溢出 |
| HTTP、CI 与全量回归 | OpenAPI 0.2.1（27 paths）、`.github/workflows/ci.yml`；`go test ./...`、`go vet ./...`、前端 `check`、`check:engines`、`check:shell`、`check:boards`、`build`、`git diff --check` | 通过 |
| 验收清理 | 停止 18121 端口服务；删除隔离 SQLite、二进制、日志、截图、随机凭据 env 与验收脚本 | 通过；未使用真实业务数据或凭据，临时文件不进入仓库或发行包 |

0.2.1 完成发布状态、可撤回发布、关键操作审计、健康检查、指标和安全日志，不包含 go-table1 双仓对照，也不退役 go-table1。下一阶段 0.2.2 才能验证双仓契约、影子执行和切换开关。

## 0.2.2 双仓契约验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 中性契约夹具 | `schema/parity/v1/cases.json`、`backend/parity` | 通过；四类切片共 13 个用例，只比较稳定语义，不共享源码或数据库 |
| 真实双仓影子执行 | 两仓隔离 HTTP 服务与独立 SQLite；临时报告 `data/parity-022/parity-report-4.json` | 13/13 通过；未声明差异为 0，显式非等价为 1 |
| 凭据与响应脱敏 | `CredentialLeak` 检查、报告扫描 | 通过；token 和其他 `Outputs` 不序列化，密码/DSN/测试秘密值不进入报告 |
| 查询写边界 | `query-write-boundary`、`expect_legacy`、`DeclaredDivergence` | go-tab 返回 `query_rejected`，go-table1 返回成功；差异已显式记录，查询切片不宣称完全等价 |
| 查询错误契约 | `TestQueryAPIRejectsWriteAsBadRequest` | 通过；go-tab 写 SQL 返回 400 `invalid_request`，不再误报 500 |
| DataMount 投影 | `mount-create`、`mount-query`、`mount-delete` | 通过；仅证明查询投影子集，不替代 SQLSnippet 路由、版本、缓存、生命周期和完整权限 |
| 旧仓 SQLite 死锁 | `TestSQLSnippetWritesWithSingleConnectionPool`、`versioningEnabled(tx)` | 通过；事务内复用当前连接，新建/删除/同路由复活在 `maxOpenConns=1` 下不再互锁 |
| 切换与回滚 | `TestSwitchStoreDefaultsAndRollback`、真实 CLI | 通过；默认全 legacy，四切片切换 generation 为 4，查询切片回滚后 generation 为 5 |
| 状态持久化边界 | `TestSwitchStoreFailsClosedOnCorruptState`、`TestSwitchStoreSerializesConcurrentWriters`、真实 CLI | 通过；文件权限 `0600`，损坏状态拒绝且不覆盖，并发写不丢失更新 |
| HTTP、CI 与文档 | OpenAPI 0.2.2、`.github/workflows/ci.yml`、`docs/dual-repo-parity.md`、README、`make parity-test`/`parity-build` | 已同步；CI 运行契约/race 回归并构建 CLI，YAML 解析通过 |
| 全量回归 | go-tab `go test ./...`/`go vet ./...`；go-table1 `go test ./...`/受影响包 vet；前端四项检查与 build；两仓 diff check | 通过 |
| 浏览器与 API | `browser-022-dashboard.png`、`browser-022-queries.png`、`browser-022-mobile.png`；真实登录/登出、六个认证后 API、看板组件 execute | 通过；主要 API 与两个组件均 200，匿名 me 401，390×844 无横向溢出，最终 console/pageerror 为 0 |
| 验收清理 | 停止 18122/18123/18124；删除 `data/parity-022` 全部 36 个文件与空目录；两仓 diff check | 项目内隔离产物已清理，未触碰既有 `data/dev.db`；`/tmp` 仅保留 4 个无秘密错误输出，因文件工具项目边界未能删除，不进入仓库或发行包 |

0.2.2 完成四类切片的双仓契约对照、影子执行和分切片切换工具。四类切片状态最多推进到“双仓对照”；默认仍指向 go-table1，未完成观察期，不标记“已切换”，不退役任何旧实现。详细执行口径见 `docs/dual-repo-parity.md`。

## 0.2.3 pro 增量验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 授权开关 | `TestLoadAtEntitlementBoundaries`、`TestProRuntimeSwitchAndFailClosed` | 通过；空配置保持开源，损坏/错误产品/空功能/缺失功能/过期均拒绝，未传 `-pro` 不读取授权 |
| 独立迁移 | `TestSchemaSetUpgradesCoreInPlaceAndIsIdempotent`、`TestMigrateProInPlaceAndContentInstall` | 通过；core v5 原地增加 pro v1，core 台账不变，重复迁移与内容安装幂等，高版本拒绝 |
| 权限与 API | `TestModulePermissionsAndCRUD`、`TestModuleHidesInternalErrors` | 通过；匿名 401、越权 403、创建 201、重复 409、非法请求 400、不存在 404、内部错误脱敏 |
| 私有内容包 | `TestPackagesArePrivateAndValid` | 通过；`pro-operations` 使用独立 manifest/查询，仅显式装配 |
| 真实 CLI 升级 | 隔离 SQLite 执行 core dry-run/apply → pro dry-run/apply/repeat → pro 内容 dry-run/apply/repeat | 通过；最终 core=5、pro=1、pro 权限=3、内容数据源=1、查询=1，后续补装开源 demo 内容 |
| 开启 pro 浏览器/API | `browser-pro-boards-final.png` | 通过；专业版 metric 为 4242，保存视图 GET/POST/GET/DELETE 为 200/201/200/204；两看板组件均 200；控制台 error/warning/pageerror 为 0；390×844 无横向溢出 |
| 关闭 pro 浏览器/API | 同库重启但不传 `-pro`；`browser-open-boards.png` | 通过；仅显示开源看板，pro 保存视图/看板详情/组件执行均为 404，匿名 me 401；干净页面控制台为 0，390×844 无横向溢出 |
| HTTP、CI 与全量回归 | OpenAPI 0.2.3（29 paths）、CI `pro-runtime`；go-tab `go test ./...`/`go vet ./...`/pro race；前端四项检查与 build；CI YAML 解析；diff check | 通过 |
| 验收清理 | 停止 18133；删除 `data/pro-023` 内数据库、二进制、凭据、授权配置、脚本与截图 | 项目内验收产物已清理；未使用真实业务数据或凭据，未触碰 `data/dev.db` |

0.2.3 完成一个 pro 模块、一个私有示例内容包、独立迁移与部署侧授权开关。该授权是显式配置边界，不是密码学许可证；未验证生产分发授权真实性，不标记客户私有内容或 go-table1 旧实现已退役。详细契约见 `docs/pro-module.md`。

## 1.0.0 发行与升级验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 安全升级命令 | `TestUpgradeRejectsInvalidInputs`、`TestUpgradeLegacyCoreCreatesBackupAndSupportsRollback`、`TestUpgradeProRequiresAuthorizationAndMigratesIndependentNamespace` | 通过；拒绝缺失/相同/已有备份与位置参数，legacy v4 自动备份并升级，恢复后仍为 v4，pro 授权与独立台账正确 |
| 五平台发行矩阵 | `scripts/release.sh`；`dist/release/1.0.0/SHA256SUMS` | 通过；linux/darwin amd64+arm64 与 windows amd64 全部构建，CGO 关闭，版本注入 1.0.0 |
| 归档安全与完整性 | `scripts/verify-release.sh` | 通过；五个 SHA-256 校验成功，包含 SPA/OpenAPI，不含数据库或环境文件 |
| 发行包生产形态 smoke | 从 `go-tab_1.0.0_darwin_arm64.tar.gz` 解压二进制执行 migrate → content → bootstrap → serve → health → login → me/boards | 通过；core v5、demo 内容安装、管理员登录和看板 API 正常 |
| 发行包浏览器验收 | 临时截图 `browser-release-login.png`、`browser-release-boards.png`、`browser-release-mobile.png` | 通过；两个看板组件均 200 并显示 9999，四个业务页面可加载，console error/warning/pageerror 与失败请求均为 0；390×844 无页面级横向溢出 |
| 真实升级与回滚 | 发行二进制对隔离 legacy v4 库执行 `upgrade` 与 `restore` | 通过；升级库 v1–v5、备份/恢复库 v1–v4，挂载与未知 customer 表数据均保留 |
| CI 与全量回归 | CI `release-matrix`；go-tab `go test ./...`/`go vet ./...`；前端四项检查与 build；YAML 解析；diff check | 通过 |
| 验收清理 | 停止 18101；删除 smoke 数据库、日志、截图与 upgrade 验收库 | 项目内验收数据已清理；发行归档保留在 gitignore 的 `dist/`，不进入版本库 |

1.0.0 完成开源产品发行矩阵、安全升级工具和退役清单。生产形态验收使用真实发行归档、隔离 SQLite 和本地浏览器完成，未连接或修改真实客户生产环境。go-table1 角色收敛为遗留交付与实验参照；四类切片仍需逐一切换观察期，旧源码不删除。

## 产品对齐阶段 1：个人工作台验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 后端 API 与权限 | `backend/workspace` 测试；OpenAPI `/api/workspace/visits` | 匿名 401、无权限 403、管理员读取/记录/清空通过；用户 ID 仅从会话获取 |
| 数据安全与隔离 | `TestServiceRecordsSortsAndLimitsRecentVisits` 等 workspace 测试 | upsert、时间排序、20 条上限、用户隔离、清空与不安全路径拒绝通过 |
| core v6 迁移 | `TestCoreV6UpgradesV5AndGrantsWorkspaceToAdmin` | v5 原地升级、重复迁移、admin 自动补齐 `workspace.read` 通过 |
| Shell 与注册制 | React Router、四分区 metadata、`check:shell` | 页面自动发现、权限过滤、面包屑、标题与页面操作插槽通过；核心 Shell 不枚举业务页面 |
| 真实浏览器桌面 | 本地 `workspace-evidence/workspace-desktop.png`、`report.json` | 1440×900 登录落地、搜索跳转、最近访问记录/清空通过；无横向溢出 |
| 真实浏览器移动 | 本地 `workspace-evidence/workspace-mobile.png`、`report.json` | 390×844 完整工作台渲染，无页面级横向溢出 |
| 权限与零错误 | 本地 `workspace-evidence/report.json` | board-viewer 仅进入看板，零权限账号显示可退出空状态；控制台、pageerror、失败请求、HTTP 4xx/5xx 均为 0 |
| 全量回归 | `go test ./...`、前端 `check`、`check:shell`、`check:engines`、`check:boards`、`build` | 通过 |

验收发现并修复：仅有 `board.read` 的账号进入看板时曾错误调用最近访问写入 API，产生 403 控制台错误；现在只有具备 `workspace.read` 的身份才记录最近访问。个人空间完整文件能力仍属于阶段 7，工作台入口不能视为该能力完成。本切片状态为“已实现待对照”，未完成 go-table1 双仓行为对照，不标记旧实现已替代。

## 产品对齐阶段 2：数据源管理与 MySQL 验收记录

| 验收项 | 证据 | 结果 |
| --- | --- | --- |
| 驱动与只读契约 | `backend/datasource/drivercontract`、`registry`、MySQL/SQLite 驱动测试 | 可选 `Connector`、`ReadOnlyDriver` 生效；不支持安全只读执行的驱动返回明确校验错误，不回退普通连接 |
| 结构化连接与凭据 | `TestServiceStructuredConnectionAndDriverSwitch`、MySQL DSN 单测、OpenAPI | host/port/database/username/password/sqlite_path 生效；空密码编辑保留原值；切换驱动必须重填；响应与日志无凭据 |
| 真实 MySQL 8.4 集成 | 本机 MySQL 8.4.9 `go_tab_test`，`TestMySQLIntegration` | 创建、测试、停用/恢复、空密码编辑、SELECT、参数查询、WITH SELECT、写 SQL/多语句拒绝、超时、截断、删除均通过 |
| SQLite 回归 | `go test ./...`、SQLite 驱动与查询/挂载用例 | 通过；只读执行继续由 `PRAGMA query_only` 保证 |
| CI 隔离测试库 | `.github/workflows/ci.yml` | 新增 `mysql:8.4` service，仅使用 `go_tab_test`；本机无 Docker，未宣称已在本地执行 Docker 验收 |
| 浏览器桌面 | 本地 `datasource-page.png`、`mysql-edit-modal.png`、`datasource-report.json` | 1440×900 驱动展示、深链、新建、连接测试、编辑保留、停用/启用、删除均通过，无横向溢出 |
| 浏览器移动 | 本地 `datasource-mobile-390x844.png`、`datasource-report.json` | 独立 390×844 context 完整渲染，无页面级横向溢出 |
| 浏览器零错误 | 本地 `datasource-report.json` | console error/warning、pageerror、失败请求、HTTP 4xx/5xx 均为 0 |
| 全量回归 | `go test ./...`、`go vet ./...`、前端 `check`、`check:shell`、`build` | 通过 |

验收发现并修复两个真实前端问题：深链弹窗关闭后旧查询参数可能再次触发展开，以及删除确认框显示英文默认按钮。修复后已重新构建并完成桌面/移动浏览器复验。数据源管理状态为“已实现待对照”；MySQL 真实集成已通过，但 Docker service 仅完成配置，需由 CI 执行确认。不得据此标记 go-table1 旧实现已替代。

## DataMount 兼容边界

0.1.1 的 `data_mounts` 使用 core schema version 1；0.1.2 产品组合 schema 为 core version 2；0.1.3 产品组合 schema 为 core version 3；0.1.4 产品组合 schema 为 core version 4：

- 表名：`data_mounts`。
- 列：`id`、`name`、`description`、`engine`、`sql`、`params`、`config`、`created_at`、`updated_at`。
- 索引：`idx_data_mounts_name`、`idx_data_mounts_engine`。
- API 路径保持 `/api/mounts`、`/api/mount-engines` 和 `/api/mounts/:id/query`。
- `Mount` → `DataMount` 只是 Go 类型重命名，不修改物理表名、列名、JSON 键或 schema 版本。

产品同时新增 `data_sources`（core version 2），列为 `id`、`name`、`description`、`driver`、`dsn`、`enabled`、`created_at`、`updated_at`，索引为 `idx_data_sources_name` 与 `idx_data_sources_driver`。`dsn` 永不序列化到 API。

0.1.4 新增认证表（core version 4）：`users`、`roles`、`permissions`、`user_roles`、`role_permissions`、`sessions`。密码仅保存 bcrypt 哈希，会话仅保存令牌 SHA-256 哈希；`expires_at` 使用 Unix 秒避免 SQLite 时间序列化差异。

go-table1 的 `SQLSnippet` 还包含数据源关联、对外路由、软删除、生命周期、缓存、内容版本和访问控制。名称或 SQL 字段相似不能作为替代证据；这些能力必须分别形成切片并验收。

## 单切片验收记录模板

| 项目 | 记录 |
| --- | --- |
| 切片与版本 |  |
| 参照审计 | 路径、提交、客户内容排除结论 |
| 契约 | OpenAPI / JSON Schema / 错误码 / 迁移命名空间 |
| 脱敏案例 | 输入、参数、预期列与预期行；不得包含真实数据或凭据 |
| go-tab 证据 | 测试命令、构建结果、浏览器截图与控制台结果 |
| 双仓对照 | 同一案例在 go-table1 与 go-tab 的差异及解释 |
| 数据迁移 | dry-run、备份、apply、verify、未知表保留结果 |
| 切换 | 配置开关、负责人、观察窗口 |
| 回滚 | 程序版本、数据库恢复方式、验证结果 |
| 退役 | 旧实现停止写入和删除的前提、批准记录 |

## 回滚原则

- 迁移前备份数据库；apply 后立即 verify。
- 程序回滚不得依赖已经删除的列或表。
- 扩展装配回滚到产品入口的上一份清单或二进制，不修改核心注册表。
- 客户数据和凭据不进入台账、截图、测试快照或公开文档。
