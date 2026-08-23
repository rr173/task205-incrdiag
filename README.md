# task205-incrdiag 编译器增量依赖失效诊断服务

面向编译器/构建基础设施工程师的纯后端服务：提交构建快照（文件摘要 + 导入关系 + 生成文件映射），服务比较前后快照，沿依赖边传播失效，定位**首个缺失的生成器边**（如宏展开文件变更但构建未重跑），工程师确认误报或发布诊断规则自动补边。

## 标准命令

```bash
export GO_BIN=/opt/homebrew/bin/go
export GOTOOLCHAIN=local

# 构建 / 静态检查 / 测试
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" test  ./...

# 端到端自检（不启动长驻服务，验证持久化与重启恢复后以 0 退出）
"$GO_BIN" run ./cmd/incrdiag --smoke-test

# 启动服务
"$GO_BIN" run ./cmd/incrdiag --addr :8905 --db incrdiag.db
```

## 核心业务闭环

1. **登记**：创建构建快照，添加文件（路径 + 种类 + sha256 摘要），登记导入依赖边与生成映射（生成器 -> 输出）。
2. **定稿**：`receiving -> comparable`，校验文件完整性、边两端存在、生成映射无循环。
3. **对比**：创建诊断（base/head 快照对），比较摘要识别变更文件与缺失文件。
4. **传播**：从变更文件沿依赖图反向 BFS，标记受影响集合（hop 距离 + via 来源）。
5. **定位缺边**：对未声明且无推断边覆盖的生成映射，若生成器变更而输出未同步（构建未重跑）或输出变更无来源，即报为首个缺失生成器边。
6. **规则**：登记诊断规则（生成器模式 + 输出模式），发布后应用规则自动补边。
7. **复盘**：解释与关闭诊断；归档快照保留原图，旧结果仍可查询。

## 状态机

- 快照：`receiving -> comparable -> archived`
- 文件：`source / generated`（对比后标记 changed / unchanged / missing）
- 依赖边：`declared / inferred`，状态 `active / confirmed / invalidated`
- 诊断：`pending -> gap_found -> explained -> closed`
- 规则：`draft -> published -> retired`（发布版本 +1）

## API 入口（前缀 /api）

| 能力 | 入口 |
|---|---|
| 快照 CRUD | `POST/GET /api/snapshots`、`GET /api/snapshots/{id}` |
| 文件 | `POST/GET /api/snapshots/{id}/files` |
| 依赖边 | `POST/GET /api/snapshots/{id}/edges` |
| 生成映射 | `POST/GET /api/snapshots/{id}/genmappings` |
| 定稿 / 归档 | `POST /api/snapshots/{id}/finalize`、`POST /api/snapshots/{id}/archive` |
| 图视图 | `GET /api/snapshots/{id}/graph`、`GET /api/snapshots/{id}/dependents?path=` |
| 关联诊断 | `GET /api/snapshots/{id}/diagnoses` |
| 规则应用 | `POST /api/snapshots/{id}/apply-rules` |
| 诊断 | `POST/GET /api/diagnoses`、`GET /api/diagnoses/{id}`、`POST /api/diagnoses/{id}/run`、`GET /api/diagnoses/{id}/paths` |
| 诊断裁决 | `POST /api/diagnoses/{id}/explain`、`POST /api/diagnoses/{id}/close` |
| 规则 | `POST/GET /api/rules`、`GET/PUT /api/rules/{id}`、`POST /api/rules/{id}/publish|retire`、`GET /api/rules/{id}/versions` |
| 运维 | `GET /api/stats`、`GET /api/health` |

## 持久化

SQLite（`modernc.org/sqlite` v1.52.0，纯 Go 驱动，CGO 无关）：snapshots / snapshot_files / dep_edges / gen_mappings / diagnoses / invalidation_paths / rules / rule_versions。`--smoke-test` 会创建快照对、运行失效传播、发布规则补边、关闭诊断后**关闭并重开数据库**验证快照/诊断/规则全部恢复。
