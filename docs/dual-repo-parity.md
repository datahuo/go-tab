# go-tab 与 go-table1 双仓契约验收

## 目标与边界

0.2.2 在不改变两仓独立运行方式的前提下，为数据源、查询、认证和数据挂载四类切片建立可重复的契约对照：

- `go-tab` 与 `go-table1` 使用各自进程、数据库和公开 HTTP API。
- 中性夹具只描述稳定业务语义，不 import 任一产品业务源码，不共享 SQLite 数据库。
- 比较认证结果、资源投影、查询列与行、错误类别、权限结果和凭据泄漏。
- 不比较表名、主键、私有字段、路由总数或生命周期实现细节。
- 显式差异必须写入夹具的 `expect_legacy`，并在报告中保留 `declared_divergence`；不能用适配器伪造一致。

契约工具位于 `backend/parity`，CLI 位于 `backend/cmd/parity`，中性用例位于 `schema/parity/v1/cases.json`。

## 执行模型

```text
中性 JSON 用例
  ├─ go-tab HTTP 适配器 → /api
  └─ go-table1 HTTP 适配器 → /go-table1/v2/api
          ↓
  规范化 Observation
          ↓
  单目标预期匹配 + 跨目标稳定语义比较
          ↓
  脱敏 JSON 报告
```

每个目标独立保存登录 token 和资源 ID。`Observation.Outputs` 只供同一目标的后续用例引用，报告序列化时会排除这些前置输出。原始响应只用于提取规范化结果和检测用例声明的秘密值，不写入报告。

变量占位符：

- `{{RUN_ID}}`：单次验收 ID，用于隔离资源名。
- `{{SQLITE_PATH}}`：验收专用 SQLite 文件。
- `{{ADMIN_PASSWORD}}`：一次性管理员密码，从环境变量读取。
- `{{DS_PASSWORD}}`：由运行 ID 生成的一次性数据源秘密值。
- `{{case-id.output}}`：同一目标的前置输出，例如数据源 ID。

## 前置条件

两仓都必须使用隔离数据库完成初始化，且管理员用户名均为 `admin`：

```bash
# 密码只进入环境变量，不写入命令行历史或报告
read -s -p '一次性验收密码: ' GO_TAB_PARITY_ADMIN_PASSWORD; export GO_TAB_PARITY_ADMIN_PASSWORD; echo

# 两仓分别使用自己的数据库和端口；此处只展示契约 CLI 的调用方式
go build -o /tmp/go-tab-parity ./backend/cmd/parity

/tmp/go-tab-parity run \
  -fixtures schema/parity/v1/cases.json \
  -go-tab-url http://127.0.0.1:18122/api \
  -legacy-url http://127.0.0.1:18123/go-table1/v2/api \
  -sqlite-path /tmp/go-tab-parity-fixture.sqlite.db \
  -output /tmp/go-tab-parity-report.json

unset GO_TAB_PARITY_ADMIN_PASSWORD
```

省略 `-sqlite-path` 时，CLI 创建临时目录和测试表，结束后自动清理。显式传入的路径由调用方负责清理。测试表只包含 `parity_seed(id, value)` 哨兵数据。

报告文件权限为 `0600`。报告不包含 token、密码、DSN 或请求体。

## 用例覆盖

当前 `v1` 夹具包含 13 个用例：

| 切片 | 用例 | 覆盖内容 |
| --- | --- | --- |
| auth | `auth-login-valid` | 正确凭据登录并取得 authenticated 身份 |
| auth | `auth-login-invalid` | 错误凭据返回 `invalid_credentials` |
| auth | `auth-me-anonymous` | 匿名身份统一规范化为 `unauthenticated` |
| auth | `auth-me-authenticated` | 已认证身份返回 `authenticated` |
| datasource | `datasource-create` | 创建、名称/驱动/启用状态投影、秘密值脱敏 |
| datasource | `datasource-list` | 列表包含本次隔离资源，响应无秘密值 |
| datasource | `datasource-test` | SQLite 连接测试成功 |
| query | `query-select` | `SELECT 7 AS answer` 的列、行和未截断状态一致 |
| query | `query-write-boundary` | 记录 go-tab 拒绝写 SQL、旧仓允许写 SQL 的非等价边界 |
| mount | `mount-create` | DataMount 与 SQLSnippet 查询投影可创建且包含 SQL |
| mount | `mount-query` | 挂载查询的列、行和未截断状态一致 |
| mount | `mount-delete` | 挂载删除成功 |
| datasource | `datasource-delete` | 数据源清理成功 |

### 已声明的非等价边界

`query-write-boundary` 对同一隔离测试表执行 `DELETE`：

- go-tab 持久化查询只接受只读 SQL，返回 `query_rejected`。
- go-table1 通用 `/query` 当前允许写 SQL，返回成功。

夹具通过 `expect_legacy` 分别声明两种预期，报告保留：

```json
{
  "id": "query-write-boundary",
  "declared_divergence": true,
  "observations": {
    "go-tab": {"outcome": "query_rejected"},
    "go-table1": {"outcome": "success", "truncated": false}
  }
}
```

这表示差异已被识别和审计，不表示查询切片已完全等价。查询切片不能仅凭该用例标记为“已验收”或“已切换”。

### DataMount 边界

DataMount 只对照 SQLSnippet 的查询投影子集：名称、描述、SQL、参数、查询结果和删除。旧仓的 `api_route`、软删除、版本、缓存、生命周期和完整访问控制没有迁移，因此该切片不能标记为“旧实现已退役”。

## 0.2.2 真实运行证据

2026-11-30 的隔离运行使用两仓真实 HTTP 服务和独立 SQLite 数据库：

- 报告：`data/parity-022/parity-report-final.json`（使用当前源码重建的 CLI 生成，验收临时产物不进入版本库）。
- 用例：13。
- 通过：13。
- 未声明差异：0。
- 显式非等价：1，即 `query-write-boundary`。
- 凭据泄漏：0；报告不含管理员密码、测试秘密值或 token 字段。

真实运行发现并修复了 go-table1 SQLite 单连接池死锁：`CreateSQLSnippet` 事务内曾通过全局 `database.DB` 调用 `VersioningEnabled()`，与已占用唯一连接的事务互锁。现在版本表探测复用当前事务，并增加单连接池下“新建→删除→同路由复活”回归测试。

## 全量回归与浏览器验收

0.2.2 最终回归结果：

- go-tab：`go test ./... -count=1`、`go vet ./...` 通过。
- go-table1：`go test ./... -count=1` 与 `go vet ./service/sqlsnippets` 通过。
- parity：`go test ./backend/parity ./backend/cmd/parity -count=1`、`go test -race ./backend/parity -count=1` 和 CLI 构建通过。
- 前端：`check`、`check:engines`、`check:shell`、`check:boards`、`build` 通过。
- CI YAML 可解析，`parity-contract` job 包含 4 个步骤。
- 两仓 `gofmt` 与 `git diff --check` 通过。

浏览器使用隔离服务和一次性凭据完成验收：

- 登录、五个主要路由、登出和匿名 `/api/auth/me` 401 均通过。
- 已认证的 `/api/auth/me`、`/api/data-sources`、`/api/queries`、`/api/mounts`、`/api/boards`、`/api/metrics` 均返回 200，metrics 数据库就绪为 1。
- 演示内容包 dry-run 缺失 3 项，apply 后重复执行缺失/冲突均为 0；两个看板组件 execute 均返回 200 并显示 9999 哨兵数据。
- 最终 console error/warning/pageerror 均为 0。
- 390×844 iframe 视口下 `/queries` 无页面级横向溢出。
- 临时截图：`browser-022-dashboard.png`、`browser-022-queries.png`、`browser-022-mobile.png`，不进入版本库或发行包。

## 切换、回滚与状态约束

默认状态全部指向 `go-table1`：

```bash
/tmp/go-tab-parity status -state data/parity-switch.json

/tmp/go-tab-parity switch \
  -state data/parity-switch.json \
  -slice datasource \
  -target go-tab \
  -reason 'shadow accepted'

/tmp/go-tab-parity rollback \
  -state data/parity-switch.json \
  -slice datasource \
  -reason 'observation failed'
```

约束：

- 切片只能是 `auth`、`datasource`、`query`、`mount`。
- 目标只能是 `go-tab` 或 `go-table1`。
- 每次真实切换记录 `previous`、原因、时间和递增 generation。
- 同一目标重复切换不改变状态，也不递增 generation。
- 状态文件通过临时文件、`fsync`、`0600` 权限和原子替换写入。
- 排他锁文件序列化并发写，避免四切片并发切换丢失更新。
- JSON 损坏、版本未知、切片缺失、目标非法或存在未知切片时 fail-closed。
- 损坏状态不会被后续 switch/rollback 覆盖。

0.2.2 已用真实 CLI 验证默认全 legacy、四切片切换、查询切片回滚、`0600` 权限、损坏状态拒绝和并发写不丢失更新。

## 自动化回归

```bash
make parity-test
make parity-build

go test -race ./backend/parity -count=1
go test ./backend/parity ./backend/cmd/parity -count=1
```

CI 的 `parity-contract` job 运行契约与切换状态测试，并构建 CLI。真实双仓 HTTP 对照需要两个独立产品进程和隔离数据库，因此作为发布前验收运行，不在单元测试 job 中伪造第二个服务。

## 观察期与回滚

切换前必须完成：

1. 同一组脱敏用例的影子执行通过。
2. 显式差异已记录且不影响本切片退出条件。
3. 负责人、观察窗口和回滚触发条件已确定。
4. 备份和上一版本程序可用。

回滚使用状态文件中的 `previous` 恢复目标，并保留 generation 与原因。程序回滚不得依赖已删除的列或表；数据库回滚使用迁移前备份。任何切片未完成观察期前，不得删除 go-table1 对应实现。

## 清理

验收结束后必须：

- 停止 18122/18123 隔离服务并确认端口关闭。
- 删除 `data/parity-022/`、临时 SQLite、二进制、日志和一次性配置。
- 删除 `/tmp/go-tab-parity-*` 报告、测试库和输出。
- 清除包含一次性密码的环境变量。
- 扫描报告和日志，确认不包含 token、密码、DSN 或真实业务数据。
