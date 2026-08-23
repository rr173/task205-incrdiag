# BENZHI 评测说明 — task205-incrdiag

编译器增量依赖失效诊断服务：提交构建快照（文件摘要 + 导入关系 + 生成映射），比较前后快照，沿依赖边传播失效，定位首个缺失生成器边（增量编译遗漏），并支持规则自动补边与诊断复盘。

## 本地命令

```bash
GO_BIN=$(which go)
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" test  ./...
"$GO_BIN" run ./cmd/incrdiag --smoke-test
```

## Docker 双架构

```bash
bash build_benzhi_docker.sh task205-incrdiag linux/amd64
bash build_benzhi_docker.sh task205-incrdiag linux/arm64
docker run --rm task205-incrdiag:latest --smoke-test
```

镜像 `CMD` 已设为 `--smoke-test`，`docker run` 时**不要**追加可执行路径参数（追加会被 flag 解析为位置参数，导致服务长驻）。

## --smoke-test 契约

真实执行端到端闭环并以退出码 0 结束：

1. 创建 base 快照：4 个文件（含生成文件 expanded.c），登记导入依赖与显式生成映射，定稿。
2. 创建 head 快照：macros.inc（宏展开逻辑）变更，但 expanded.c 摘要与 base 一致（构建未重跑），生成映射未声明。
3. 创建诊断并运行 -> 断言 `gap_found`，`first_gap = expanded.c <- macros.inc`，失效路径非空。
4. 解释诊断（记录缺失生成器边说明）。
5. 创建规则 `gen-macros-expanded` 并发布（版本 v2），应用规则到 head 快照 -> 自动补边（1 条）。
6. 重新运行诊断 -> 断言 `explained` 且缺失生成边为 0。
7. 关闭诊断。
8. **关闭并重开数据库** -> 断言快照 2 / 诊断 1 / 规则 1 / 已发布规则 1，诊断仍为 closed，base 文件 4 个，规则版本 2 个（v1 draft + v2 published）。

## 关键 API

- `POST /api/snapshots` — 创建快照（`{"name":"base-build"}`）
- `POST /api/snapshots/{id}/files` — 添加文件（`{"path":"gen/macros.inc","kind":"source","digest":"<sha256>","size":12}`）
- `POST /api/snapshots/{id}/edges` — 登记依赖边（`{"from":"src/main.c","to":"src/util.h","kind":"declared"}`）
- `POST /api/snapshots/{id}/genmappings` — 登记生成映射（`{"output":"gen/expanded.c","generator":"gen/macros.inc","declared":true}`）
- `POST /api/snapshots/{id}/finalize` — 定稿快照
- `POST /api/diagnoses` — 创建诊断（`{"base_snapshot_id":1,"head_snapshot_id":2}`）
- `POST /api/diagnoses/{id}/run` — 运行失效传播分析
- `POST /api/rules` + `POST /api/rules/{id}/publish` + `POST /api/snapshots/{id}/apply-rules` — 规则补边
