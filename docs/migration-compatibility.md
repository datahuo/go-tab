# go-tab 迁移兼容矩阵

## 范围与真源

- 当前产品 core schema version 为 `6`。0.2.0 将 v1–v4 改为确定性显式步骤，不改变其表名、列名、索引或 API JSON 键；0.2.1 新增 v5 的 `releases` 与 `audit_events`，产品对齐阶段新增 v6 的 `workspace_visits`。
- 迁移步骤真源为 `backend/product.SchemaSet()`，按版本连续覆盖 `1..Version`。
- `backend/database.MigrationStep` 声明模型、SQL 和步骤后回调；`Set.Finalize` 只放每次迁移都必须执行的幂等目录同步。
- 服务启动只调用结构校验，不自动迁移。HTTP OpenAPI 不新增迁移路径，迁移与备份恢复属于 CLI 运维契约。

## 核心步骤

| 版本 | 名称 | 业务表 | 数据动作 |
| --- | --- | --- | --- |
| 1 | `create data mounts` | `data_mounts` | 无 |
| 2 | `create data sources` | `data_sources` | 无 |
| 3 | `create query definitions` | `query_definitions` | 无 |
| 4 | `create authentication tables` | `users`、`roles`、`permissions`、`user_roles`、`role_permissions`、`sessions` | 提交前通过 `Finalize` 幂等同步权限目录 |
| 5 | `create releases and audit events` | `releases`、`audit_events` | 无历史数据转换；`Finalize` 为既有内置 admin 补齐 `ops.manage` |
| 6 | `create workspace visits` | `workspace_visits` | 无历史数据转换；`Finalize` 为既有内置 admin 补齐 `workspace.read` |

`core` 台账为 `schema_migrations`；`pro` 和 `customer` 分别使用 `schema_migrations_pro` 与 `schema_migrations_customer`。core 迁移不会修改其他命名空间的台账或业务表。

## 输入矩阵

| 输入状态 | dry-run | migrate | 数据与未知表 | 自动证据 |
| --- | --- | --- | --- | --- |
| 不存在的数据库文件 | 不创建文件，通过内存库执行同一套 `Inspect` 并报告全部缺失表 | 在单事务内创建台账并按 v1–v6 建表，提交前 verify | 无既有数据 | `TestMigrateDryRunAndApply`、`TestMigrateWritesCompleteLedgerAndPermissionCatalog` |
| 0.1.1 / core v1 | 报告 v2–v6 缺失表 | 保留 v1，执行 v2–v6 | 保留 `data_mounts` | `TestMigrateUpgradesEachLegacyVersion/v1` |
| 0.1.2 / core v2 | 报告 v3–v6 缺失表 | 保留 v1–v2，执行 v3–v6 | 保留挂载和数据源 | `TestMigrateUpgradesEachLegacyVersion/v2` |
| 0.1.3 / core v3 | 报告 v4–v6 缺失表 | 保留 v1–v3，执行 v4–v6 | 保留挂载、数据源和查询 | `TestMigrateUpgradesEachLegacyVersion/v3` |
| 0.1.4–0.1.6 / core v4，仅最终版本记录 | 报告 v5–v6 缺失表 | 补齐 v1–v3 台账，不重放步骤，不修改 v4 的 `applied_at`；执行 v5–v6 | 保留全部核心数据与权限目录 | `TestMigrateBackfillsFinalOnlyLegacyLedger`、`TestMigrateBackfillsLegacyLedgerWithoutReplayingSteps` |
| 已完整的 v1–v4 台账 | 报告 v5–v6 缺失表 | 不重放 v1–v4，不更新已有版本记录；执行 v5–v6 与幂等 `Finalize` | 既有业务数据不变，admin 获得 `ops.manage` 与 `workspace.read` | `TestMigrateVersionFiveBackfillsAdminOpsPermission` |
| 已完整的 v1–v5 台账 | 报告 v6 缺失表 | 不重放 v1–v5，不更新已有版本记录；执行 v6 与幂等 `Finalize` | 既有业务数据不变，admin 获得 `workspace.read` | `TestCoreV6UpgradesV5AndGrantsWorkspaceToAdmin` |
| 已完整的 v1–v6 台账 | 报告结构一致 | 不重放步骤，不更新已有版本记录；仍执行幂等 `Finalize` 与 verify | 无变化 | `TestMigrateRepeatDoesNotChangeLedger` |
| 含未知 pro/customer 表 | 只检查 core 契约 | 不删除、不改写未知表 | 未知表和数据保留 | `TestMigratePreservesDataAndUnknownProductTables` |
| 数据库版本高于程序 | 报告版本差异 | 拒绝迁移 | 不修改 | `TestMigrateRejectsNewerDatabaseVersion` |
| 台账声称已应用但业务结构缺失 | 报告缺失表/列/索引 | 不自动修复，提交前 verify 失败并回滚本次变更 | 不猜测、不重建已声明步骤 | `TestMigrateRollsBackAllStepsOnFailure`、`TestInspectRejectsNewerNamespaceVersion` |
| 无台账但业务表已存在 | 报告台账缺失 | 普通 migrate 拒绝覆盖；结构完全一致时显式 `-baseline` | 不修改业务表 | `TestBaselineUsesNamespaceLedger`、`TestBaselineRejectsMissingBusinessModel` |

## 原子性与回滚

一次 `Migrate` 调用包含以下操作，并位于同一个数据库事务中：

1. 创建缺失的命名空间台账。
2. 检查数据库版本不高于程序版本。
3. 按版本顺序执行尚未应用的步骤：`CreateTable` → SQL → `After` → 版本记录。
4. 为旧版只有最终版本记录的台账补齐历史版本，不重放业务步骤。
5. 执行 `Finalize`，同步权限目录并为既有内置 admin 补齐新增权限；不扩大其他角色授权。
6. 在事务内调用 `Verify`，校验版本、表、列和索引。
7. 全部成功后提交；任一步失败回滚本次调用的全部变更。

回归测试同时覆盖 SQL 失败、步骤后回调失败和 `Finalize` 失败，确认业务表、台账与回调写入都不会残留。

## 备份与恢复

```bash
go run ./backend/cmd/server backup -db data/go_tab.db -output data/go_tab.db.bak
go run ./backend/cmd/server migrate -db data/go_tab.db -dry-run
go run ./backend/cmd/server migrate -db data/go_tab.db
go run ./backend/cmd/server restore -db data/restored.db -input data/go_tab.db.bak
```

- 备份使用 SQLite `VACUUM INTO`，输出必须不存在，文件权限设置为 `0600`。
- 备份完成后执行 `PRAGMA integrity_check` 与 `PRAGMA foreign_key_check`。
- 恢复源在复制前校验，复制后的临时文件再次校验。
- 恢复通过同目录硬链接原子发布，目标必须不存在；已存在目标直接拒绝，绝不覆盖。
- 自动证据：`TestBackupAndRestoreSQLite`、`TestRestoreRejectsInvalidBackup`、`TestBackupAndRestoreCommands`。

## 升级与回滚操作顺序

1.0.0 推荐使用统一升级命令，先完成 core dry-run，再创建一致性备份，随后执行 core 与可选 pro 迁移并重新打开校验：

```bash
go run ./backend/cmd/server upgrade -db data/go_tab.db -backup data/go_tab.db.before-1.0.0
```

手动操作顺序：
1. 停止写入或至少确认没有其他进程写数据库。
2. 执行 `backup` 并保留备份文件。
3. 执行 `migrate -dry-run`，核对版本与缺失结构。
4. 执行 `migrate`，确认输出“迁移后校验通过”。
5. 启动服务并执行健康检查与关键只读 smoke test。
6. 如需回滚，先停止服务，将备份恢复到新的目标路径；校验后由部署流程替换数据库。`restore` 本身不会覆盖当前数据库。

已发布迁移均不删除列或表。回滚到旧程序时不会依赖已删除结构，新增 v5/v6 表可保留但旧程序不会使用。业务发布撤回通过 `POST /api/operations/releases/:id/withdraw` 完成，不等同于数据库版本回滚。

若未来版本引入破坏性变更，必须单独提供新的迁移矩阵和回滚证明，不能复用本文件的结论。
