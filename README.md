# go-tab

go-tab 是 `go-table1` 的重构版独立产品，目标不是只提供一组依赖接口，而是成为可独立运行、模块边界和数据库契约清晰的 BI 报表平台。

同时，go-tab 也是**数据组件实验场与插件协议宿主**：核心只定义数据、配置契约、生命周期、权限、发现、预览和发布机制；Antd Table、VTable 以及其他框架插件保留自己的设计语言、私有配置和交互方式。新增组件不应修改 Service、API handler、Shell 或公共页面，也不应被迫适配一套覆盖所有框架能力的统一配置。完整方向见 [数据组件插件生态与实验场规划](docs/data-component-plugin-ecosystem.md)。

## 项目定位与路线

- `go-tab`：独立运行的重构版产品，也是后续产品线的核心真源。
- `go-table1`：现有实现、回归基线和实验参照；过渡期继续独立运行，不要求与 `go-tab` 立即功能对齐。
- 商业路线：**go-tab → go-tab pro → 甲方定制私有化系统**。
- 收敛方式：两个项目先各自可运行，再按模块、API、数据模型和迁移契约逐段验证；不强行把所有数据库业务拆成 Go module。

## 当前版本范围

当前 `1.0.0` 已具备独立运行能力，包含：

- `backend/app`：产品模块、迁移模块和 Gin 应用装配契约；
- `backend/database`：`core` / `pro` / `customer` 独立数据库迁移命名空间，v1–v6 显式步骤、单事务迁移、提交前校验、SQLite 一致性备份与安全恢复；
- `backend/routes`：外部管理路由域注册与确定性排序；
- `backend/datasource`：数据源模型、CRUD、连接测试、驱动注册表与凭据脱敏；内置 MySQL 8.x 和 SQLite 驱动位于 `backend/datasource/drivers`，支持结构化连接配置和驱动级只读会话；
- `backend/catalog`：MySQL/SQLite 数据目录、Schema/表/视图树、列/主键/索引/注释读取、独立超时与结果上限、`catalog.read` 资源级授权；
- `backend/query`：绑定数据源的持久化查询、参数 schema、只读执行和结果行数限制；
- `backend/board`：看板 manifest、组件绑定、确定性注册表、内容包加载/安装与复用查询执行器的只读运行时；
- `backend/board/content/builtins/demo`：独立的开源演示内容包，包含 manifest、查询种子和显式版本；
- `backend/pro`：默认关闭的专业版保存视图模块、独立 pro v1 迁移与部署侧授权开关；
- `backend/board/content/pro`：仅在显式授权后装配的专业版示例私有内容包；
- `backend/auth`：本地用户、bcrypt 密码哈希、服务端会话、角色、权限码与资源级授权；
- `backend/operations`：可撤回发布记录、关键操作审计事件与 `ops.manage` 运维权限；
- `backend/observability`：request id、健康检查、Prometheus 指标与安全 panic recovery；
- `backend/logging`：单行 JSON 访问日志、敏感字段脱敏和不记录 SQL/参数的 GORM logger；
- `backend/parity`：双仓公开 HTTP 契约夹具、影子执行、显式差异声明、分切片切换/回滚与 fail-closed 状态文件；
- `backend/workspace`：按用户隔离的个人工作台最近访问 API、安全路径校验与 20 条上限；
- `backend/product`：组合产品 core schema version 6，包含 `data_mounts`、`data_sources`、`query_definitions`、六张认证表、`releases`、`audit_events` 和 `workspace_visits`；
- `backend/mount`：`DataMount` CRUD、显式表名/列名/索引契约、只读 SQL 预览；
- `backend/mount/enginecontract`：后端表格引擎契约，`EngineRegistry` 负责查重、排序和配置分发；
- `backend/mount/engines/builtins`：开源产品唯一的 Antd Table / VTable 装配清单；
- `backend/cmd/server`：显式迁移、备份/恢复、安全升级、内容安装命令、HTTP 服务和 SPA 托管；
- `frontend`：React 管理台、登录门禁、数据源管理页、持久化查询页、用户与权限页、通用看板页，以及按引擎隔离的 Antd Table / VTable 配置与渲染适配器；
- `frontend/src/shell`：页面/菜单/主题注册表、React Router 路由、四分区菜单、面包屑、页面操作插槽、权限过滤、页面激活/停用生命周期与离开守卫。核心 Shell 不 import 或枚举业务页面。

`1.0.0` 是独立运行与发行基线，不是 `go-table1` 的功能替代完成版。当前已建立可运行的产品骨架和首批数据能力，个人工作台、数据源管理和数据目录已实现并完成浏览器验收；真实 MySQL 8.4 集成已覆盖数据源、目录和查询；多标签查询、SQL 治理、发布分享、个人空间、组织菜单、大屏等仍在逐项对齐中。真实进度以[产品功能对齐台账](docs/replacement-ledger.md#产品功能对齐台账2026-11-30-基线)为准，不把注册制、迁移或发行能力当作产品功能完成度。

后端元数据库默认名为 `go_tab`，开发、测试、生产环境分别使用 `go_tab_dev`、`go_tab_test`、`go_tab_prod`。本地 SQLite 默认文件为 `data/go_tab.db`；该命名只约束 go-tab 自身元数据库，不限制用户接入的业务数据源数据库名。

## 可选 pro 增量

pro 是显式装配的产品增量，不改变开源 core v6，也不是 Go `plugin` 热加载或密码学许可证。默认开源行为不读取授权环境变量、不注册 `/api/pro`、不加载 pro 内容包。

```bash
# 先备份并初始化 core v6，再显式执行独立 pro v1 迁移
go run ./backend/cmd/server backup -db data/go_tab.db -output data/go_tab.db.bak
export GO_TAB_PRO_ENTITLEMENT='{"product":"go-tab-pro","features":["pro.saved_views","pro.boards"],"expires_at":"2027-12-31T00:00:00Z"}'
go run ./backend/cmd/server migrate-pro -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate-pro -db data/go_tab.db
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package pro-operations -pro
go run ./backend/cmd/server serve -db data/go_tab.db -frontend frontend/dist -addr 127.0.0.1:8080 -pro
```

授权配置损坏、产品错误、功能缺失或过期均拒绝启动；缺少 `-pro` 时即使环境变量损坏也保持开源行为。关闭 pro 后路由与私有内容包消失，`pro_saved_views`、`schema_migrations_pro` 和权限目录作为惰性数据保留，不删除、不降级 core。授权 JSON 不是秘密，但不应包含客户数据或凭据。详细升级、权限与回滚口径见 [pro 增量契约](docs/pro-module.md)。

## 管理 Shell 扩展

页面路由 `/workspace`、`/data`、`/data-sources`、`/mounts`、`/queries`、`/boards`、`/admin` 由各自的 `definition.tsx` 注册。Shell 只消费注册元数据生成菜单、标题和权限入口；直接访问无权页面会回到首个可访问页面，后端授权仍是最终边界。

- 页面 definition 声明稳定 ID、路径、标题、图标、权限码、固定分区、父子关系、排序、懒加载组件和生命周期。
- `onActivate` 可返回清理函数；切换或卸载页面时执行清理和 `onDeactivate`。页面可用 `registerLeaveGuard` 注册异步离开确认。
- 主题位于 `frontend/src/shell/themes/<id>/definition.ts`，自动发现并持久化用户选择；无效存储值回退默认主题。
- 新增页面只增加功能目录和 definition，不修改 `App.tsx`、静态菜单、公共页面类型或权限枚举。
- `pnpm --dir frontend run check:shell` 校验自动发现、查重、排序、权限过滤、路由归一化和生命周期。

## 个人工作台

登录后默认进入 `/workspace`。工作台使用与侧栏相同的页面注册表和权限过滤，提供问候、日期、功能搜索、常用功能、最近访问、全部功能和个人空间入口；个人空间完整能力仍在后续阶段实现。

最近访问由 `workspace_visits`（core v6）按用户隔离保存，只记录站内路径、展示标题和时间，不保存查询串、fragment、SQL、token 或业务数据。同一路径重复访问会更新时间，每用户最多保留 20 条；清空只影响当前用户。无 `workspace.read` 的账号不会触发最近访问写入，也不会因此产生控制台错误。

主要接口：

- `GET /api/workspace/visits`
- `POST /api/workspace/visits`
- `DELETE /api/workspace/visits`

## 快速开始

需要 Go 1.27+、Node.js 22.12+ 和 pnpm。

```bash
# 构建前端
make build

# 检查迁移差异，再显式应用并校验
make migrate-dry-run
make migrate

# 显式安装演示内容包；不会在服务启动时自动写入
go run ./backend/cmd/server migrate-content -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package demo-operations

# 仅首次初始化管理员；密码不会写入命令行日志
read -s -p '初始管理员密码（至少 12 位）: ' GO_TAB_ADMIN_PASSWORD; export GO_TAB_ADMIN_PASSWORD; echo
make bootstrap-admin
unset GO_TAB_ADMIN_PASSWORD

# 启动服务，打开 http://127.0.0.1:8080
make serve
```

也可以直接使用命令：

```bash
go run ./backend/cmd/server migrate -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate -db data/go_tab.db
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package demo-operations -dry-run
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package demo-operations
GO_TAB_ADMIN_PASSWORD='至少12位密码' go run ./backend/cmd/server bootstrap-admin -db data/go_tab.db -username admin
go run ./backend/cmd/server serve -db data/go_tab.db -frontend frontend/dist -addr 127.0.0.1:8080
```

服务启动只校验数据库结构，不会自动改库。`data/`、SQLite 文件和前端构建产物均不进入版本库。

## 数据库迁移、备份与恢复

0.2.0 将产品 core schema 固定为显式步骤；0.2.1 增加 v5，当前产品对齐阶段增加 v6：v1 创建 `data_mounts`，v2 创建 `data_sources`，v3 创建 `query_definitions`，v4 创建六张认证表，v5 创建 `releases` 与 `audit_events`，v6 创建 `workspace_visits`。迁移器不再使用 `AutoMigrate`；本次调用的建表、SQL、权限目录同步、版本记录和提交前校验位于同一个事务中，任一步失败全部回滚。

```bash
# 推荐：先创建一致性备份，再 dry-run、apply、verify
go run ./backend/cmd/server backup -db data/go_tab.db -output data/go_tab.db.bak
go run ./backend/cmd/server migrate -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate -db data/go_tab.db

# 恢复只允许写入尚不存在的目标，绝不覆盖现有数据库
go run ./backend/cmd/server restore -db data/restored.db -input data/go_tab.db.bak
```

- 新库生成完整的 `schema_migrations` v1–v6 记录。
- 0.1.x 只有最终版本记录的旧库会补齐历史台账，但不重放已应用步骤，也不修改已有记录的 `applied_at`。
- 数据库版本高于程序版本时拒绝迁移；缺失表、列或索引时不会自动修复，需先备份并执行显式迁移。
- 未知 pro/customer 表不会被删除或改写；core 迁移不修改 pro/customer 台账。
- 备份使用 SQLite `VACUUM INTO`，恢复前校验 `integrity_check` 与 `foreign_key_check`，文件权限为 `0600`。

详细输入矩阵和回滚流程见 [迁移兼容矩阵](docs/migration-compatibility.md)。

## 数据源

数据源连接配置只保存在服务端，API 响应、列表和日志不返回 DSN。管理台通过侧栏“数据源管理”进入，支持结构化新建/编辑、单选工具栏、连接测试、启停、删除确认、分页、`?create=1` 和 `?ds=<id>` 深链。

- MySQL 使用 host、port、database、username、password；SQLite 使用 `sqlite_path`。编辑时连接字段留空表示保留原值；切换驱动必须重新填写。
- MySQL 查询使用单连接、单次请求持有的只读事务；SQLite 使用 `PRAGMA query_only`。不支持安全只读执行的驱动直接拒绝执行，不回退为普通连接。
- SQLite 数据源必须指向现有本地文件，拒绝内存库、目录和远端 URL；连接测试不会创建缺失文件。
- 外部驱动实现 `backend/datasource/drivercontract.Driver`，并按需实现 `Connector`、`ReadOnlyDriver`、`CatalogDriver`；由产品入口的 `drivers/builtins` 清单注册，核心 Service 不包含驱动 switch。
- CI 使用隔离的 MySQL 8.4 `go_tab_test` 数据库执行真实集成测试；测试库与生产环境完全分离。
- 从 0.1.1 升级时显式执行 migrate：保留既有 `data_mounts` 数据，新增 `data_sources`，产品 core 版本升为 2；重复执行不修改数据库。

主要接口：

- `GET /api/data-source-drivers`
- `GET /api/data-sources`
- `POST /api/data-sources`
- `GET /api/data-sources/:id`
- `PUT /api/data-sources/:id`
- `DELETE /api/data-sources/:id`
- `POST /api/data-sources/:id/test`

## 数据目录

数据目录与数据源管理分离，复用同一个数据源新建/编辑弹窗。侧栏“数据目录”要求 `catalog.read`，并按 `datasource` 资源 ID 校验授权；仅展示已启用且当前身份可访问的数据源。

- MySQL 通过 `information_schema` 读取当前数据库的表、视图、列、主键、索引和注释；SQLite 通过 `sqlite_master` 与 PRAGMA 读取等价结构。
- 目录驱动实现可选 `CatalogDriver`，核心服务不包含 MySQL/SQLite 元数据 SQL；不支持目录能力的驱动明确拒绝。
- 默认 5 秒超时；最多 100 个 Schema、5000 个对象，单对象最多 1000 列、100 个索引；驱动提前中止超量读取并返回 `catalog_too_large`。
- SQLite 使用 `PRAGMA query_only`，MySQL 使用只读事务；响应不返回 DSN、密码、token 或业务数据。
- 页面 URL 使用 `ds`、`node`、`object`、`type` 和 `expand` 保存状态；刷新、新标签和前进/后退可恢复，失效对象会提示并清理参数。

主要接口：

- `GET /api/catalogs/tree?data_source_id=<id>`
- `GET /api/catalogs/tables?data_source_id=<id>&schema=<name>`
- `GET /api/catalogs/objects?data_source_id=<id>&schema=<name>&object=<name>&type=table|view`

## 持久化查询

查询定义绑定一个启用的数据源，SQL 与参数 schema 持久化在 `query_definitions`。参数支持 `string`、`number`、`boolean`、`null`，可声明必填、默认值；执行时拒绝未知参数和类型不匹配。

- 管理台通过侧栏“持久化查询”进入，支持新建、编辑、启停、删除、填写参数和结果预览。
- 只允许单条 `SELECT` 或只读 `WITH ... SELECT`；参数使用 `:name` 绑定，不允许拼接 SQL。
- 每次执行使用独立连接的驱动级只读会话：SQLite 启用 `query_only`，MySQL 启用只读事务；默认 5 秒超时、最多返回 1000 行，截断会明确标记。
- 注入、多语句、WITH 写操作、重复列、停用查询和停用数据源均会被拒绝。
- 查询仍被数据源引用时，删除该数据源返回 409；查询读取、管理和执行分别受权限码与资源级授权控制。
- 从 0.1.2 升级时显式执行 migrate，新增 `query_definitions`，产品 core 版本升为 3。

主要接口：

- `GET /api/queries`
- `POST /api/queries`
- `GET /api/queries/:id`
- `PUT /api/queries/:id`
- `DELETE /api/queries/:id`
- `POST /api/queries/:id/execute`

## 看板 manifest 与内容包

看板运行时把三层边界分开：

- `backend/board` 只定义 manifest、widget、binding、注册表和执行 API，不知道客户看板或业务 SQL。
- `backend/board/content/builtins/demo` 是独立演示内容包；`manifest.yaml` 声明布局与绑定，`queries.yaml` 声明只读查询种子。
- `frontend/src/pages/boards` 是通用消费者，只调用 `/api/boards` 和组件执行 API，不 import 内容目录。

内容包通过 `migrate-content` 显式安装到 `data_sources` 与 `query_definitions`，支持 `-dry-run`、`-package` 和重复执行。已有同名数据源或查询与内容契约不一致时拒绝覆盖；启动只加载 manifest，不自动安装。内容包安装不修改核心 schema；当前产品核心 schema 为 version 6，内容包使用自己的 version 1。

看板读取需要 manifest 的 `required_permission`（演示包为 `board.read`）；执行组件还需要绑定查询上的 `query.execute` 域级或资源级权限。SQL 继续复用持久化查询的单语句、参数绑定、`query_only`、5 秒超时和 1000 行限制。演示数据全部使用 `9999` 哨兵值，不包含客户数据。

主要接口：

- `GET /api/boards`
- `GET /api/boards/:boardID`
- `POST /api/boards/:boardID/widgets/:widgetID/execute`

## 数据挂载

数据挂载把“查询定义”和“表格引擎”分开保存：

- 查询结果只有列元数据和行数据，不携带引擎配置；
- `antd-table` 只保存分页、边框、斑马纹、尺寸和显示列；
- `vtable` 只保存冻结列、行高、主题和显示列；
- 两种引擎共享最小列契约：字段、标题、宽度、对齐、格式；
- 前端通过引擎目录自动发现专属配置面板、渲染器、图标和颜色，不引入历史兼容键；
- 后端与前端引擎 ID 均保持开放，新增引擎不修改 Service、通用校验、API handler 或公共页面。

这里的“共享”仅指查询结果与必要的数据语义，不追求统一所有框架的视觉配置。每个插件独立拥有配置 schema、默认值、配置面板、校验、迁移和文档；go-tab 负责提供实验、绑定、预览、发布和回滚机制。插件开发者是需求与客户之间的中转站，框架相关能力沉淀为插件，通用能力沉淀为协议，客户专属能力留在私有内容包。后续路线见 [数据组件插件生态与实验场规划](docs/data-component-plugin-ecosystem.md)。

预览 SQL 只允许单条 `SELECT` 或 `WITH ... SELECT`，参数使用 `:name`。执行期间启用 SQLite `query_only`，并设置超时和最大返回行数；查询结束后恢复连接写入能力。

主要接口：

- `GET /api/mount-engines`
- `GET /api/mounts`
- `POST /api/mounts`
- `GET /api/mounts/:id`
- `PUT /api/mounts/:id`
- `DELETE /api/mounts/:id`
- `POST /api/mounts/:id/query`

错误响应统一为 `{"code": "error_code", "message": "错误说明"}`。

## 认证、角色与权限

除 `POST /api/auth/login` 和健康检查外，所有 `/api` 路由都要求 `Authorization: Bearer <token>`。会话由服务端持久化，数据库只保存令牌的 SHA-256 哈希；默认有效期 12 小时，登出、重置密码或停用用户后旧会话不能继续使用。

- 初始管理员只通过 `bootstrap-admin` 创建，密码从 `GO_TAB_ADMIN_PASSWORD` 读取；系统存在用户后拒绝重复初始化。
- 密码使用 bcrypt 哈希存储，长度限制为 12–128 个字符；API、列表和日志不返回明文或哈希。
- 权限码包括 `workspace.read`、`datasource.read/write`、`catalog.read`、`query.read/write/execute`、`board.read`、`mount.read/write/execute`、`auth.manage` 和 `ops.manage`。
- 角色授权可为域级，也可指定 `datasource`、`query` 或 `mount` 资源；列表只返回当前身份有权查看的资源，跨资源详情与执行返回 403。
- 内置 `admin` 角色不可修改；不能停用自己或移除自己的最后一个管理员权限。
- 前端登录门禁和 capability 导航只改善入口体验，未认证与越权请求始终由后端拒绝。
- 从 0.1.3 升级时显式执行 migrate，新增 `users`、`roles`、`permissions`、`user_roles`、`role_permissions`、`sessions`，产品 core 版本升为 4；既有业务表和未知 pro/customer 表保留。

主要接口：

- `POST /api/auth/login`
- `POST /api/auth/logout`
- `GET /api/auth/me`
- `GET /api/auth/permissions`
- `GET /api/auth/users`
- `POST /api/auth/users`
- `PUT /api/auth/users/:id`
- `GET /api/auth/roles`
- `POST /api/auth/roles`
- `PUT /api/auth/roles/:id`

## 发布、审计与可观测性

- 发布记录使用 `active` / `rolled_back` 状态；同一时刻最多一个 active 发布，重复发布或重复撤回返回 409。撤回不会自动重新激活旧发布。
- 发布/撤回的状态变更与审计事件位于同一事务。API 写操作、失败读取和失败认证会记录受控审计元数据，不保存请求体、请求头、查询串、SQL 或凭据。
- `GET /healthz` 是存活检查；公开的 `GET /api/health` 检查数据库就绪状态，不可用时返回 503。
- `GET /api/metrics` 需要 `ops.manage`，输出 HTTP 路由模板计数、数据库就绪状态和进程运行时长。
- 所有响应携带 `X-Request-ID`；前端为每次 API 调用生成 UUID，后端接受合法调用方值或生成随机值。访问日志只记录路由模板、状态、耗时和身份元数据。
- 服务端使用单行 JSON logger；密码、令牌、DSN、请求体和 SQL 不进入日志。panic 只返回统一 500，不记录 panic 值或堆栈。

主要接口：

- `GET /api/operations/releases`
- `POST /api/operations/releases`
- `POST /api/operations/releases/:id/withdraw`
- `GET /api/operations/audit-events`
- `GET /api/health`
- `GET /api/metrics`（`ops.manage`）

## 双仓契约与渐进切换

`go-tab` 与 `go-table1` 继续独立运行。0.2.2 通过中性夹具调用两仓公开 HTTP API，不 import 任一产品业务源码，也不共享数据库。默认切换状态全部指向 `go-table1`，只有完成影子执行、观察期和回滚验证的切片才能显式切到 `go-tab`。

```bash
# 构建契约 CLI；两仓需先使用隔离数据库和一次性管理员完成初始化
go build -o /tmp/go-tab-parity ./backend/cmd/parity

# 同一组 13 个脱敏案例；密码建议通过环境变量提供
GO_TAB_PARITY_ADMIN_PASSWORD='至少12位一次性密码' /tmp/go-tab-parity run \
  -fixtures schema/parity/v1/cases.json \
  -go-tab-url http://127.0.0.1:18122/api \
  -legacy-url http://127.0.0.1:18123/go-table1/v2/api \
  -sqlite-path /tmp/go-tab-parity-fixture.sqlite.db \
  -output /tmp/go-tab-parity-report.json

# 分切片切换、回滚和查询；状态文件权限为 0600
/tmp/go-tab-parity switch -state data/parity-switch.json -slice datasource -target go-tab -reason 'shadow accepted'
/tmp/go-tab-parity rollback -state data/parity-switch.json -slice datasource -reason 'observation failed'
/tmp/go-tab-parity status -state data/parity-switch.json
```

报告只保存规范化观察结果，不序列化 token 或其他前置输出。损坏或未知切换状态会拒绝加载，且不会覆盖原文件。当前已声明一处非等价边界：go-tab 拒绝写 SQL 并返回 `query_rejected`，go-table1 的通用查询 API 允许执行写 SQL；因此查询切片不能仅凭该用例标记为完全等价。DataMount 也只是 SQLSnippet 的查询投影子集，不等于旧路由、版本、缓存、生命周期和权限能力已迁移。

详细执行方式、证据口径和回滚约束见 [双仓契约验收](docs/dual-repo-parity.md)，四类切片进度见 [替换台账](docs/replacement-ledger.md)。

## 1.0.0 发行与升级

开源产品提供 Linux/macOS 的 amd64/arm64 和 Windows amd64 发行矩阵。归档包含服务端、SPA、OpenAPI、许可证和运维文档，并使用 `SHA256SUMS` 校验。

```bash
# 构建完整五平台矩阵并生成校验文件
make release

# 校验归档内容、版本，并从解压后的发行二进制执行生产形态 smoke
make verify-release

# 推荐升级入口：参数/授权校验 → dry-run → 自动备份 → migrate → verify
make upgrade DB=data/go_tab.db BACKUP=data/go_tab.db.before-1.0.0
```

`upgrade` 要求备份目标不存在；pro 迁移只在显式 `-pro` 且授权有效时执行。升级失败时保留备份，数据库回滚通过 `restore` 恢复到新目标后由部署流程替换。发行矩阵、发布门槛和回滚证据见 [发行矩阵](docs/release-matrix.md)，go-table1 的保留与退役边界见 [退役清单](docs/retirement-checklist.md)。

## 验证

```bash
make test
pnpm --dir frontend run check
pnpm --dir frontend run check:engines
pnpm --dir frontend run check:shell
pnpm --dir frontend run check:boards
pnpm --dir frontend run build
```

完整开发约定见 [插件开发指南](docs/plugin-development.md)，渐进替换进度见 [替换台账](docs/replacement-ledger.md)，HTTP 契约见 [OpenAPI](schema/http/go-tab.openapi.yaml)。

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

产品包可在 `init()` 中调用 `routes.Register`，把管理 API 接入受保护路由注册表。核心路由域使用 `0–999` 的顺序段，外部域从 `1000` 起编排。

## 表格引擎扩展

后端通过 `mount.NewEngineRegistry(...)` 创建实例，并使用 `mount.ServiceOptions.EngineRegistry` 注入。开源产品只在 `backend/mount/engines/builtins` 装配内置引擎。前端在 `frontend/src/engines/<id>/definition.tsx` 声明默认配置、配置面板、渲染器和展示元数据，由 `import.meta.glob` 自动发现。

新增引擎的完整步骤与边界见 [插件开发指南](docs/plugin-development.md)。

## 许可证

公开发行版采用 **GPL-3.0-only**。需要商业授权的闭源组合或交付场景，请与项目维护者另行签订商业许可协议。完整条款见 [LICENSE](LICENSE)。
