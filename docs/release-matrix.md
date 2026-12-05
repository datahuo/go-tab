# go-tab 1.0.0 发行矩阵

## 范围

本矩阵定义 go-tab 开源产品的可复现发行包、升级入口和发布前门槛。发行包由 `scripts/release.sh` 从同一源码、`VERSION`、前端构建产物和 OpenAPI 契约生成，不包含数据库、客户内容、凭据、环境配置或验收截图。

## 平台矩阵

| GOOS | GOARCH | 二进制 | 归档格式 | CGO |
| --- | --- | --- | --- | --- |
| linux | amd64 | `go-tab` | `.tar.gz` | 关闭 |
| linux | arm64 | `go-tab` | `.tar.gz` | 关闭 |
| darwin | amd64 | `go-tab` | `.tar.gz` | 关闭 |
| darwin | arm64 | `go-tab` | `.tar.gz` | 关闭 |
| windows | amd64 | `go-tab.exe` | `.zip` | 关闭 |

默认矩阵可通过 `GO_TAB_RELEASE_PLATFORMS` 限制为空格分隔的 `goos/goarch` 列表；正式发布必须使用完整默认矩阵。SQLite 驱动为纯 Go 实现，交叉编译不依赖目标平台 C 工具链。

## 构建

```bash
./scripts/release.sh
```

脚本执行前端 frozen-lockfile 安装、类型检查、四项注册表/契约检查和生产构建，再以 `CGO_ENABLED=0`、`-trimpath` 和 `-X main.version=<VERSION>` 交叉编译。输出目录为：

```text
dist/release/<VERSION>/
  SHA256SUMS
  go-tab_<VERSION>_<GOOS>_<GOARCH>.tar.gz
  go-tab_<VERSION>_<GOOS>_<GOARCH>.zip
  go-tab_<VERSION>_<GOOS>_<GOARCH>/       # 打包前目录，便于本地检查
```

已有版本目录会被拒绝覆盖。校验文件使用 SHA-256；发布前必须在干净目录执行：

```bash
cd dist/release/<VERSION>
sha256sum -c SHA256SUMS
```

macOS 没有 `sha256sum` 时使用 `shasum -a 256 -c SHA256SUMS`。

## 包内容与运行

每个归档包含：

- 服务端二进制；
- `frontend/dist` 完整 SPA；
- `VERSION`、`LICENSE`、`README.md`；
- `schema/http/go-tab.openapi.yaml`；
- 迁移兼容矩阵、发行矩阵、退役清单和 pro 契约文档。

解压后先核对版本，再显式初始化与启动；服务启动不会自动迁移：

```bash
./go-tab version
./go-tab migrate -db data/go_tab.db -dry-run
./go-tab migrate -db data/go_tab.db
./go-tab migrate-content -db data/go_tab.db -package demo-operations
GO_TAB_ADMIN_PASSWORD='至少12位密码' ./go-tab bootstrap-admin -db data/go_tab.db
./go-tab serve -db data/go_tab.db -frontend frontend/dist -addr 127.0.0.1:8080
```

## 升级与回滚

推荐使用统一升级入口：

```bash
./go-tab upgrade -db data/go_tab.db -backup data/go_tab.db.before-1.0.0
```

流程为授权/参数校验 → core dry-run → 一致性备份 → core migrate → 可选 pro dry-run/migrate → 重新打开并校验 core/pro。备份目标必须不存在，权限为 `0600`。pro 失败时 core 可能已经完成独立升级，但升级前备份始终保留；数据库回滚通过 `restore` 写入新目标，再由部署流程替换，绝不覆盖当前数据库。

回滚验证必须覆盖：

1. 旧库升级后业务数据和未知 pro/customer 表保留；
2. 升级前备份可恢复到新目标；
3. 恢复后的 core/pro 版本与备份时一致；
4. 上一版本二进制可读取恢复库，或部署流程能切回上一版本；
5. 健康检查、登录和关键只读 smoke test 通过。

## 发布前门槛

| 门槛 | 必需证据 |
| --- | --- |
| 源码回归 | `go test ./...`、`go vet ./...`、前端四项检查与 build |
| 发行矩阵 | 五个平台全部构建，`SHA256SUMS` 全部通过，包内容与版本正确 |
| 升级与回滚 | legacy core 升级、自动备份、恢复回滚、pro 独立迁移测试通过 |
| 生产形态 smoke | 从归档解压的二进制完成 migrate、内容安装、bootstrap、serve、健康检查、登录和只读 API |
| 浏览器验收 | 发行包 SPA 登录、主要页面、看板执行、控制台与窄屏检查，并保留截图证据 |
| 安全与清理 | 无凭据/数据库/客户内容进入包；验收服务停止，临时数据清理 |
| 退役审计 | `docs/retirement-checklist.md` 每项有证据或明确保留理由 |

单元测试、交叉编译成功或开发服务器验收均不能替代真实发行包生产形态验收。未满足上述门槛时不得将版本标记为正式发布完成。
