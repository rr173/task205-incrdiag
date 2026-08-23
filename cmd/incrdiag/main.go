// Command incrdiag 是编译器增量依赖失效诊断服务入口。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
	"task205-incrdiag/internal/httpapi"
)

func main() {
	var (
		addr      = flag.String("addr", ":8905", "HTTP listen address")
		dbPath    = flag.String("db", "incrdiag.db", "SQLite database path")
		smokeTest = flag.Bool("smoke-test", false, "run end-to-end smoke test and exit")
	)
	flag.Parse()

	if *smokeTest {
		if err := runSmokeTest(*dbPath); err != nil {
			fmt.Fprintln(os.Stderr, "SMOKE TEST FAILED:", err)
			os.Exit(1)
		}
		fmt.Println("SMOKE TEST PASSED")
		return
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	svc := service.New(db)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Printf("incrdiag listening on %s (db=%s)\n", *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("listen: %v", err)
	}
}

// digest 生成 64 位 sha256 hex 摘要（内容 -> 摘要）。
func digest(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

// runSmokeTest 执行端到端验收：
//  1. 创建 base 快照：含源文件与生成文件，登记导入依赖与显式生成映射；
//  2. 创建 head 快照：宏生成文件变更，但生成映射未声明（缺失生成器边，模拟增量编译遗漏）；
//  3. 创建诊断并运行 -> 应发现 gap_found，first_gap 指向缺失的生成器边；
//  4. 创建规则（生成器 -> 输出）并发布，应用规则到 head 快照自动补边；
//  5. 重新运行诊断 -> 应转为 explained（无缺口）；
//  6. 解释并关闭诊断；关闭数据库重新打开验证恢复。
func runSmokeTest(dbPath string) error {
	if dbPath == "" || dbPath == ":memory:" {
		dbPath = "incrdiag-smoke.db"
	}
	_ = os.Remove(dbPath)
	db, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open smoke db: %w", err)
	}
	svc := service.New(db)

	// ---- 1. base 快照 ----
	base, err := svc.Snapshots.Create("base-build")
	if err != nil {
		return fmt.Errorf("create base snapshot: %w", err)
	}
	fmt.Printf("base snapshot id=%d\n", base.ID)

	baseFiles := []struct {
		path string
		kind model.FileKind
		body string
	}{
		{"src/main.c", model.FileSource, "int main() { return 0; }"},
		{"src/util.h", model.FileSource, "#define UTIL 1"},
		{"gen/macros.inc", model.FileSource, "#define M(x) ((x)*2)"},
		{"gen/expanded.c", model.FileGenerated, "/* expanded: M(1)=2 */"},
	}
	for _, f := range baseFiles {
		fi := &model.FileEntry{Path: f.path, Kind: f.kind, Digest: digest(f.body), Size: int64(len(f.body))}
		if err := svc.Snapshots.AddFile(base.ID, fi); err != nil {
			return fmt.Errorf("add base file %s: %w", f.path, err)
		}
	}
	// 导入依赖：main.c 依赖 util.h 与 expanded.c。
	for _, e := range []*model.DepEdge{
		{From: "src/main.c", To: "src/util.h", Kind: model.EdgeDeclared, State: model.EdgeActive},
		{From: "src/main.c", To: "gen/expanded.c", Kind: model.EdgeDeclared, State: model.EdgeActive},
		{From: "gen/expanded.c", To: "gen/macros.inc", Kind: model.EdgeInferred, State: model.EdgeActive},
	} {
		if err := svc.Snapshots.AddEdge(base.ID, e); err != nil {
			return fmt.Errorf("add base edge: %w", err)
		}
	}
	// 显式生成映射：macros.inc 生成 expanded.c（declared=true）。
	if err := svc.Snapshots.AddGenMapping(base.ID, &model.GenMapping{
		Output:    "gen/expanded.c",
		Generator: "gen/macros.inc",
		Declared:  true,
	}); err != nil {
		return fmt.Errorf("add base gen mapping: %w", err)
	}
	finalBase, err := svc.Snapshots.Finalize(base.ID)
	if err != nil {
		return fmt.Errorf("finalize base: %w", err)
	}
	fmt.Printf("base finalized: %d files, %d edges, %d gen mappings\n",
		finalBase.FileCount, finalBase.EdgeCount, finalBase.GenCount)

	// ---- 2. head 快照：宏文件变更但生成文件未重跑（构建未重跑） ----
	head, err := svc.Snapshots.Create("head-build")
	if err != nil {
		return fmt.Errorf("create head snapshot: %w", err)
	}
	fmt.Printf("head snapshot id=%d\n", head.ID)

	// util.h 也变更了，会触发传播；main.c 依赖 util.h 会被牵连重编译。
	// 关键：gen/macros.inc 变更（宏展开逻辑变了），但 gen/expanded.c 仍是 base 的旧输出
	// —— 构建系统缺少生成器边，未重跑宏展开，这就是增量编译遗漏。
	headFiles := []struct {
		path string
		kind model.FileKind
		body string
	}{
		{"src/main.c", model.FileSource, "int main() { return UTIL; }"},
		{"src/util.h", model.FileSource, "#define UTIL 2"},               // 变更！
		{"gen/macros.inc", model.FileSource, "#define M(x) ((x)*3)"},     // 变更！宏展开逻辑变了
		{"gen/expanded.c", model.FileGenerated, "/* expanded: M(1)=2 */"}, // 未重跑：摘要与 base 一致
	}
	for _, f := range headFiles {
		fi := &model.FileEntry{Path: f.path, Kind: f.kind, Digest: digest(f.body), Size: int64(len(f.body))}
		if err := svc.Snapshots.AddFile(head.ID, fi); err != nil {
			return fmt.Errorf("add head file %s: %w", f.path, err)
		}
	}
	for _, e := range []*model.DepEdge{
		{From: "src/main.c", To: "src/util.h", Kind: model.EdgeDeclared, State: model.EdgeActive},
		{From: "src/main.c", To: "gen/expanded.c", Kind: model.EdgeDeclared, State: model.EdgeActive},
	} {
		if err := svc.Snapshots.AddEdge(head.ID, e); err != nil {
			return fmt.Errorf("add head edge: %w", err)
		}
	}
	// 关键：生成映射存在但 declared=false —— 生成器边缺失，构建系统不知道 macros.inc 变了要重跑 expanded.c。
	if err := svc.Snapshots.AddGenMapping(head.ID, &model.GenMapping{
		Output:    "gen/expanded.c",
		Generator: "gen/macros.inc",
		Declared:  false,
	}); err != nil {
		return fmt.Errorf("add head gen mapping: %w", err)
	}
	finalHead, err := svc.Snapshots.Finalize(head.ID)
	if err != nil {
		return fmt.Errorf("finalize head: %w", err)
	}
	fmt.Printf("head finalized: %d files, %d edges, %d gen mappings (expanded.c mapping undeclared)\n",
		finalHead.FileCount, finalHead.EdgeCount, finalHead.GenCount)

	// ---- 3. 创建诊断并运行 ----
	d, err := svc.Diagnosis.Create(base.ID, head.ID)
	if err != nil {
		return fmt.Errorf("create diagnosis: %w", err)
	}
	fmt.Printf("diagnosis id=%d created (status=%s)\n", d.ID, d.Status)

	updated, an, err := svc.RunDiagnosis(d.ID)
	if err != nil {
		return fmt.Errorf("run diagnosis: %w", err)
	}
	fmt.Printf("diagnosis ran: status=%s changed=%d invalidated=%d missing_gen=%d first_gap=(%s <- %s)\n",
		updated.Status, an.ChangedCount, an.InvalidatedCount, len(an.MissingGen),
		updated.FirstGapOutput, updated.FirstGapGen)
	if updated.Status != model.DiagGapFound {
		return fmt.Errorf("expected gap_found diagnosis, got %s", updated.Status)
	}
	if updated.FirstGapOutput != "gen/expanded.c" || updated.FirstGapGen != "gen/macros.inc" {
		return fmt.Errorf("expected first gap expanded.c<-macros.inc, got %s<-%s",
			updated.FirstGapOutput, updated.FirstGapGen)
	}
	paths, err := svc.Diagnosis.Paths(d.ID)
	if err != nil {
		return fmt.Errorf("get invalidation paths: %w", err)
	}
	fmt.Printf("invalidation paths (%d):\n", len(paths))
	for _, p := range paths {
		fmt.Printf("  hop=%d %s (kind=%s via=%s)\n", p.Hop, p.Path, p.Kind, p.Via)
	}
	if len(paths) == 0 {
		return fmt.Errorf("expected non-empty invalidation paths")
	}

	// ---- 4. 创建规则并发布，应用规则补边；先记录解释 ----
	exp, err := svc.Diagnosis.Explain(d.ID,
		"missing generator edge macros.inc -> expanded.c; rule gen-macros-expanded to be applied")
	if err != nil {
		return fmt.Errorf("explain diagnosis: %w", err)
	}
	fmt.Printf("diagnosis explained: %s\n", exp.Status)

	rule, err := svc.Rules.Create(&model.Rule{
		Name:             "gen-macros-expanded",
		GeneratorPattern: "gen/macros.inc",
		OutputPattern:    "gen/expanded.c",
	})
	if err != nil {
		return fmt.Errorf("create rule: %w", err)
	}
	pub, err := svc.Rules.Publish(rule.ID)
	if err != nil {
		return fmt.Errorf("publish rule: %w", err)
	}
	fmt.Printf("rule published: id=%d version=%d status=%s\n", pub.ID, pub.Version, pub.Status)

	applied, err := svc.ApplyRulesToSnapshot(head.ID)
	if err != nil {
		return fmt.Errorf("apply rules: %w", err)
	}
	fmt.Printf("applied rules to head snapshot: %d mapping(s) added\n", applied)
	if applied == 0 {
		return fmt.Errorf("expected at least 1 applied mapping")
	}

	// ---- 5. 重新运行诊断 -> 仍 explained 且无缺口 ----
	updated2, an2, err := svc.RunDiagnosis(d.ID)
	if err != nil {
		return fmt.Errorf("rerun diagnosis: %w", err)
	}
	fmt.Printf("diagnosis reran: status=%s changed=%d invalidated=%d missing_gen=%d\n",
		updated2.Status, an2.ChangedCount, an2.InvalidatedCount, len(an2.MissingGen))
	if updated2.Status != model.DiagExplained {
		return fmt.Errorf("expected explained after applying rule, got %s", updated2.Status)
	}
	if len(an2.MissingGen) != 0 {
		return fmt.Errorf("expected no missing gen after rule, got %d", len(an2.MissingGen))
	}

	// ---- 6. 关闭诊断 ----
	closed, err := svc.Diagnosis.Close(d.ID)
	if err != nil {
		return fmt.Errorf("close diagnosis: %w", err)
	}
	fmt.Printf("diagnosis closed: %s\n", closed.Status)

	// ---- 7. 关闭并重开数据库验证恢复 ----
	stats, err := svc.Stats()
	if err != nil {
		return fmt.Errorf("stats: %w", err)
	}
	fmt.Printf("stats: snapshots=%d diagnoses=%d rules=%d published_rules=%d\n",
		stats.Snapshots, stats.Diagnoses, stats.Rules, stats.PublishedRules)
	if stats.Snapshots != 2 || stats.Diagnoses != 1 || stats.Rules != 1 || stats.PublishedRules != 1 {
		return fmt.Errorf("unexpected stats: %+v", stats)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("close smoke db: %w", err)
	}

	// 重新打开同一数据库，验证快照/诊断/规则全部恢复。
	db2, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("reopen smoke db: %w", err)
	}
	defer db2.Close()
	svc2 := service.New(db2)
	stats2, err := svc2.Stats()
	if err != nil {
		return fmt.Errorf("stats after reopen: %w", err)
	}
	fmt.Printf("after reopen: snapshots=%d diagnoses=%d rules=%d published_rules=%d\n",
		stats2.Snapshots, stats2.Diagnoses, stats2.Rules, stats2.PublishedRules)
	if stats2.Snapshots != 2 || stats2.Diagnoses != 1 || stats2.Rules != 1 || stats2.PublishedRules != 1 {
		return fmt.Errorf("reopen mismatch: %+v", stats2)
	}
	// 验证已关闭诊断恢复后仍是 closed。
	recovered, err := svc2.Diagnosis.Get(d.ID)
	if err != nil {
		return fmt.Errorf("get recovered diagnosis: %w", err)
	}
	if recovered.Status != model.DiagClosed {
		return fmt.Errorf("expected recovered diagnosis closed, got %s", recovered.Status)
	}
	// 验证 base 快照文件与规则版本可读。
	recoveredFiles, err := svc2.Snapshots.Files(base.ID)
	if err != nil {
		return fmt.Errorf("recovered base files: %w", err)
	}
	fmt.Printf("recovered base snapshot files=%d first=%s\n", len(recoveredFiles), recoveredFiles[0].Path)
	if len(recoveredFiles) != 4 {
		return fmt.Errorf("expected 4 base files after reopen, got %d", len(recoveredFiles))
	}
	versions, err := svc2.Rules.Versions(rule.ID)
	if err != nil {
		return fmt.Errorf("recovered rule versions: %w", err)
	}
	if len(versions) != 2 {
		return fmt.Errorf("expected 2 rule versions (draft v1 + published v2), got %d", len(versions))
	}
	fmt.Printf("recovered rule versions=%d (v1 draft, v2 published)\n", len(versions))
	return nil
}
