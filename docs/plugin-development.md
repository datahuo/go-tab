# go-tab 插件开发指南

## 产品与生态原则

go-tab 的定位是**数据组件实验场与插件协议宿主**，不是所有组件能力的统一兼容层。宿主只规定数据结果、最小列语义、配置契约、生命周期、权限、发现、预览和发布；每个框架插件保留自己的设计语言、私有配置和交互方式。

- 共享数据语义，不共享所有视觉配置。
- 插件独立拥有配置 schema、默认值、配置面板、校验、迁移和文档。
- 新增普通插件不得修改 Service、API handler、Shell、公共页面或注册表实现。
- 公共注册表只负责协议校验、查重、排序和分发，不为具体组件增加 switch 或固定枚举。
- 插件不得绕过查询执行器、权限、凭据和数据边界。
- 插件开发者是一等公民：客户需求可以由开发者沉淀为公共协议、独立插件或私有内容包，而不是全部挤进核心。

完整产品方向、实验场、兼容性治理和后续路线见 [数据组件插件生态与实验场规划](data-component-plugin-ecosystem.md)。

## 扩展机制选择

| 场景 | 机制 | 新增能力时的改动 |
| --- | --- | --- |
| 后端业务领域 | `app.Module` / `MigrationModule` 显式装配 | 新领域包和产品入口清单 |
| 外部管理 API | `routes.Registry` | 新路由域，不修改注册表 |
| 后端表格引擎 | `mount.EngineRegistry` | 新引擎包和一次 builtins 装配 |
| 数据源驱动 | `datasource.DriverRegistry` | 新驱动包和一次 builtins 装配 |
| 前端表格引擎 | `engines/*/definition.tsx` 自动发现 | 新数据组件插件目录，不修改公共页面；私有配置由插件自己定义 |
| 管理页、菜单、主题 | `pages/*/definition.tsx` 与 `shell/themes/*/definition.ts` 自动发现 | 新功能目录和 definition，不修改 Shell |
| 看板、SQL、指标、种子、bindings | manifest + 内容包 | 新内容包，不修改运行时 |

不使用 Go `plugin` 热加载、大型 DI 框架、微服务或 Module Federation 作为核心同步机制。

## 依赖方向与边界

依赖方向固定为：

```text
cmd/server → Module → Service/Registry → contract/model/migration
```

- Module 不得 import `cmd/server`。
- 核心不得 import pro/customer 私有实现。
- 前端功能包不得 import `App.tsx`。
- 引擎不得 import Gin、Service 或前端 Shell。
- `go-tab` 与 `go-table1` 禁止跨仓源码引用。
- 公共注册表只负责注册、查重、确定性排序和分发，不得为新引擎增加 switch 或固定枚举。

## 新增后端表格引擎

1. 在 `backend/mount/engines/<id>/engine.go` 定义引擎私有配置，并实现 `enginecontract.Engine`。
2. `ID()` 返回 `^[a-z][a-z0-9-]{0,31}$` 格式的稳定 ID；`Info()` 返回相同 ID 和非空名称。
3. `NormalizeConfig` 使用 `enginecontract.DecodeStrict` 拒绝未知字段，使用 `NormalizeColumns` 校验共享列。
4. 私有布局键只属于当前引擎，不解析其他引擎的键，也不在通用 validation 中增加分支。
5. 在 `backend/mount/engines/antd/engine_test.go` 或 `vtable/engine_test.go` 同级增加引擎测试，覆盖默认值、范围、未知字段和跨引擎键。
6. 开源产品在 `backend/mount/engines/builtins/builtins.go` 装配一次；其他产品可在自己的入口创建注册表并通过 `mount.ServiceOptions` 注入。

注册表实例相互隔离。重复 ID、非法 ID、元数据 ID 不一致和缺失名称会在装配时失败。未注入注册表时 `NewService` 会拒绝启动。

验证后端扩展时，至少运行：

```bash
go test ./backend/mount/...
go test ./backend/cmd/server
go vet ./...
```

## 新增数据源驱动

1. 在 `backend/datasource/drivers/<id>/driver.go` 实现 `drivercontract.Driver`：`ID`、`Info`、`ValidateDSN`、`Open`。
2. `ValidateDSN` 只返回不包含连接配置的静态错误；`Open` 必须执行真实查询，不能只完成惰性句柄创建。
3. 连接池设置连接上限、空闲连接，并接受 context 超时；底层错误由注册表统一转换为 `ErrConnectionFailed`。
4. 开源产品在 `backend/datasource/drivers/builtins` 装配一次，其他产品可创建 `DriverRegistry` 并通过 `ServiceOptions` 注入。
5. 增加正常连接、重复连接、缺失配置、损坏文件与错误脱敏测试。禁止在核心 Service、API handler 或前端页面增加驱动 ID 分支。

凭据仅由服务端持久化；响应视图不得包含 DSN，数据源 GORM 操作使用 Silent logger。SQLite 数据源只接受现有本地文件，连接测试不能隐式建库。

## 新增前端表格引擎

每个引擎使用独立目录：

```text
frontend/src/engines/<id>/
├── definition.tsx
├── config.ts
├── <id>ConfigPanel.tsx
└── <id>Renderer.tsx
```

`definition.tsx` 默认导出 `EngineDefinition`，声明：

- `id`：与后端一致；
- `defaultConfig()`：返回包含 `columns` 数组的新对象；
- `ConfigPanel` / `Renderer` / `Icon`；
- `color`：用于公共页面的 Tag 和状态展示。

公共页面只消费 definition 元数据。新增引擎不得在 `App.tsx`、`MountForm.tsx` 或 `QueryPreview.tsx` 增加按 ID 判断的分支。重型渲染器应在 definition 内通过 `React.lazy` 加载，并提供 Suspense fallback。

`registry.tsx` 使用 `import.meta.glob('./*/definition.tsx')` 自动发现。重复 ID、非法 ID、缺少组件、缺少颜色或默认配置没有 `columns` 会在模块加载时失败。

验证自动发现：

1. 临时新增 `engines/discovery-probe/definition.tsx`。
2. 执行 `pnpm --dir frontend run check`、`pnpm --dir frontend run check:engines` 和 `pnpm --dir frontend run build`。
3. 确认运行时检查输出包含临时引擎 ID，构建产物包含该 ID，且未修改 `registry.tsx` 或公共页面。
4. 删除临时目录并重新执行最终构建。

## 新增管理页面与菜单

页面是实现与注册元数据的边界单位：

```text
frontend/src/pages/<id>/
├── definition.tsx
└── <PageName>.tsx
```

`definition.tsx` 默认导出 `ShellPageDefinition`：

- `id`：稳定小写 ID；与同类页面不能重复。
- `path`：绝对前端路径，不支持尾部斜杠；刷新和前进/后退由 History API 恢复。
- `title` / `subtitle` / `Icon`：Shell 菜单与标题元数据。
- `requiredPermission`：域级 capability；菜单和前端路由都按它过滤。后端仍需独立声明接口权限。
- `order`：整数排序；同序按 ID 确定性排序。
- `component`：接收 `ShellPageProps` 的懒加载组件，不反向 import `App.tsx`。
- `lifecycle`：可选 `onActivate` / `onDeactivate`；激活可返回清理函数。

页面通过 `registerLeaveGuard` 注册同步或异步离开确认。守卫仅阻止导航，不替代 `beforeunload` 或后端事务保护。React StrictMode 会在开发环境额外执行一次激活/清理，钩子必须幂等。

注册表在模块加载时拒绝空注册、重复 ID/路径、非法 ID/路径/权限、缺失组件、非法排序和无效生命周期。新增页面不得修改 `App.tsx`、静态菜单、公共 `Page` 联合类型或 capability switch。

## 新增 Shell 主题

在 `frontend/src/shell/themes/<id>/definition.ts` 默认导出 `ShellThemeDefinition`，声明 ID、名称、说明、整数排序、Ant Design token 和 `--shell-*` CSS 变量。重复 ID、非法颜色、非法圆角和空变量会在加载时失败。

用户选择保存在 `localStorage` 的 `go-tab.shell-theme`；未知 ID 回退到排序第一的默认主题。主题只控制 Shell 与 Ant Design 展示，不改变 API、权限或数据。

验证新增页面和主题：

1. 新增 definition，不改 `App.tsx` 或注册表。
2. 执行 `pnpm --dir frontend run check`、`pnpm --dir frontend run check:shell` 和 `pnpm --dir frontend run build`。
3. 浏览器验证菜单、直接链接、刷新、前进/后退、权限过滤、生命周期和主题持久化。
4. 删除临时 definition 后重新执行最终检查。

## 看板 manifest 与内容包

看板由独立内容包提供，不在 Go 或前端核心页面中硬编码。每个内容包至少包含：

```text
<content-root>/<package-id>/
├── manifest.yaml
└── queries.yaml
```

`manifest.yaml` 声明稳定看板 ID、内容版本、名称、说明、order、`required_permission` 和 widget。widget 当前支持 `metric` 与 `table`，通过 `binding.query_key` 引用内容查询，通过 `binding.params` 提供默认参数。`queries.yaml` 声明内容数据源和查询种子；查询名称必须为 `<board-id>:<query-key>`。

内容注册表在装配时拒绝重复看板 ID、order、widget ID/order、query key/name、内容数据源名称，以及未知 binding、非法 widget 类型、非法权限或非只读 SQL。查询 schema 与普通查询共用 `query.NormalizeWrite`，YAML 中的参数默认值不会丢失。新增内容包只修改内容目录和产品入口装配，不修改 `board.Service`、API handler 或通用页面。

安装必须显式执行：

```bash
go run ./backend/cmd/server migrate-content -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate-content -db data/go_tab.db -package <package-id>
```

命令先校验产品 schema，再在事务内创建缺失的数据源和查询；重复执行幂等，已有内容不一致时拒绝覆盖。内容安装不新增核心表，也不抬升 core schema version。看板读取与组件执行权限分离：前者使用 manifest 的 `required_permission`，后者还必须拥有绑定查询的 `query.execute` 资源权限。

验证新增内容包至少运行 `go test ./backend/board/...`、`pnpm --dir frontend run check:boards` 和浏览器验收。客户 SQL、指标、种子、真实数据和凭据只能进入私有内容包，不得放入开源核心或截图。

## 后端领域与管理路由

业务领域实现 `app.Module`，在自己的 `RegisterRoutes` 中注册路由。外部管理路由使用 `routes.Register` 声明顺序；重复路由或顺序冲突必须启动失败。核心路由顺序为 `0–999`，外部域从 `1000` 起编排。

产品入口是唯一显式组装点。不要在 Module 内反向依赖服务入口，也不要把客户页面、菜单或 SQL 放进核心包。

## 数据源驱动扩展

驱动实现 `backend/datasource/drivercontract.Driver`：提供稳定 ID 和展示元数据、校验 DSN，并返回受 context 控制的 `*sql.DB`。驱动不得在错误或日志中暴露 DSN，打开失败由注册表统一转换为不含底层详情的错误。

新产品入口通过 `datasource.NewDriverRegistry(...)` 创建实例并注册 builtins；`datasource.Service` 与 `query.Service` 只注入注册表，不包含驱动 switch。执行器依赖驱动遵循 context 取消契约，驱动必须及时停止查询并关闭连接。

## 持久化查询契约

查询定义使用 `data_source_id` 显式关联数据源，`param_schema` 只保存标量参数及默认值。新增字段必须同步 OpenAPI、显式 GORM 列名和迁移版本；API 响应不得包含数据源 DSN。

只读 SQL 规则集中在 `backend/mount`，查询模块复用同一套参数绑定和结果值规范化规则，不得另建一套兼容解析器。数据源引用检查通过 `ServiceOptions.SourceUsage` 注入，避免数据源模块反向 import 查询模块。

## 认证与权限扩展

认证由 `backend/auth` 模块显式装配，产品入口通过 `authModule.Middleware(...)` 安装会话守卫。新增受保护路由必须同时声明权限码和资源类型，不能只依赖前端隐藏入口。

- 权限码目录由 `PermissionCatalog` 真源维护，`migrate` 后通过 `SyncPermissions` 补齐，不覆盖用户或角色授权。
- `Identity.Allowed` 支持域级授权和 `datasource` / `query` / `mount` 资源级授权；列表必须在 handler 内过滤，不能把未授权 SQL 或连接信息返回给客户端。
- 新增权限码时必须同步 OpenAPI、管理页权限目录、角色模板和拒绝未认证/越权的契约测试。
- 会话令牌只返回一次，数据库保存 SHA-256 哈希；密码只接受环境变量或 API 请求体，不得写入日志、截图、台账或测试快照。
- 内置 `admin` 角色不可修改；涉及最后一位管理员的状态或角色变更必须失败关闭。

## 发布、审计与日志扩展

运维能力由 `backend/operations` 作为独立 `app.Module` 显式装配，发布与撤回接口统一要求 `ops.manage`。发布状态变更和对应审计事件必须在同一事务中提交；已有 active 发布、重复撤回和未知发布均使用稳定冲突/未找到错误，不向客户端返回数据库细节。

- `AuditMiddleware` 只记录 API 写操作、失败读取和失败认证；成功读取与健康检查不写入审计。
- 审计只保存 request id、身份、动作、资源类型/ID、结果、状态码和时间，不保存请求体、请求头、查询串、SQL、密码、令牌或 DSN。
- 新增权限码通过 `Set.Finalize` 幂等同步；内置 admin 获得新增权限，其他角色授权不被扩大。
- `X-Request-ID` 允许 1–64 位字母、数字、点、下划线和连字符；前端默认使用 `crypto.randomUUID()`，响应头回写后端实际使用的值。
- 访问日志和指标使用路由模板，不使用原始 URL；日志脱敏由 `backend/logging` 统一处理，业务模块不得自行记录请求体、凭据或 SQL。
- GORM logger 不输出 SQL、绑定参数、DSN 或底层错误文本；panic recovery 不记录 panic 值与堆栈。
- readiness 失败返回 503，liveness 保持独立；指标接口必须显式声明权限，不能成为公开入口。

## 数据模型与迁移

- Go 类型使用 `PascalCase`，表名使用复数 `snake_case`。
- 所有持久化字段显式声明 `gorm:"column:..."`。
- 主键统一为 `id`，审计时间统一为 `created_at` / `updated_at`。
- API 和 JSON 使用 `snake_case`，时间保持 UTC。
- `core` / `pro` / `customer` 使用独立迁移台账。
- 0.2 起业务模型必须声明连续的 `MigrationStep`，步骤按 `1..Version` 覆盖且每张模型表只能分配一次；禁止用 `AutoMigrate` 替代显式演进。
- `MigrationStep.Models` 使用 `CreateTable`；数据转换放入 `SQL` 或 `After`，必须可重入或由版本台账保证只执行一次。
- `Set.Finalize` 只放每次迁移都要执行的幂等目录同步，并在同一事务的提交前运行。
- 启动只执行 `database.Verify`，不自动迁移。
- schema 变更先写明命名空间、兼容性和回滚方式，再执行 backup → dry-run → apply → verify；失败回滚与备份恢复证据见 `docs/migration-compatibility.md`。

## 插件贡献与需求回流

插件开发不是一次性交付，而是 go-tab 生态协作的主要方式。贡献者可以是数据开发、前端/组件开发者、产品经理或实施交付同学：数据开发提供查询、参数、数据形状和验收案例；组件作者提供框架适配、配置面板和渲染器；产品与实施同学提供场景、默认体验和客户反馈。

一个需求进入项目时，按以下顺序判断归属：

1. 是否属于稳定、通用且跨插件复用的数据或协议能力？是则进入宿主核心。
2. 是否只属于某个框架的展示、配置或交互能力？是则进入独立插件。
3. 是否只属于某个客户、行业或私有业务？是则进入私有内容包或定制模块。
4. 是否只是尚未验证的实验？先在实验场或参照仓验证，不直接固化进核心。

公共协议变更先提交设计说明、示例和迁移方案；新插件必须提供 manifest、配置文档、自动化测试和浏览器验收。客户 SQL、真实数据、凭据和私有样式不得进入公共插件。详细贡献流程与验收标准见 [数据组件插件生态与实验场规划](data-component-plugin-ecosystem.md)。

## 契约与验收

- HTTP 契约真源为 `schema/http/go-tab.openapi.yaml`。
- 错误统一为顶层 `{"code":"...","message":"..."}`。
- 新切片必须进入 `docs/replacement-ledger.md`，记录参照、目标、映射、证据、切换和回滚。
- 未完成双仓对照和浏览器验收的能力不得标记为“已替代”。
