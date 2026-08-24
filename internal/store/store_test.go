package store

import (
	"fmt"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"task205-incrdiag/internal/model"
)

// newTestDB 打开内存数据库。
func newTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestSnapshotLifecycle(t *testing.T) {
	db := newTestDB(t)
	snaps := NewSnapshotStore(db.Handle)

	// 创建
	snap, err := snaps.CreateSnapshot("s1")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if snap.Status != model.SnapshotReceiving {
		t.Fatalf("expected receiving, got %s", snap.Status)
	}

	// 加文件
	f := &model.FileEntry{
		Path:   "a.go",
		Kind:   model.FileSource,
		Digest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Size:   10,
	}
	if err := snaps.AddFile(snap.ID, f); err != nil {
		t.Fatalf("add file: %v", err)
	}
	got, err := snaps.GetFile(snap.ID, "a.go")
	if err != nil {
		t.Fatalf("get file: %v", err)
	}
	if got.Path != "a.go" {
		t.Fatalf("wrong file: %s", got.Path)
	}

	// 非法摘要
	bad := &model.FileEntry{Path: "b.go", Kind: model.FileSource, Digest: "xyz"}
	if err := snaps.AddFile(snap.ID, bad); err == nil {
		t.Fatal("expected digest validation error")
	}

	// 重复文件（同快照同路径唯一）
	dup := &model.FileEntry{
		Path:   "a.go",
		Kind:   model.FileSource,
		Digest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Size:   10,
	}
	if err := snaps.AddFile(snap.ID, dup); err == nil {
		t.Fatal("expected duplicate path error")
	}

	// 边与生成映射
	if err := snaps.AddEdge(snap.ID, &model.DepEdge{From: "a.go", To: "b.go"}); err != nil {
		t.Fatalf("add edge: %v", err)
	}
	if err := snaps.AddGenMapping(snap.ID, &model.GenMapping{
		Output: "out.go", Generator: "gen.go", Declared: true,
	}); err != nil {
		t.Fatalf("add gen mapping: %v", err)
	}

	// 计数
	if err := snaps.UpdateSnapshotCounts(snap.ID); err != nil {
		t.Fatalf("counts: %v", err)
	}
	reloaded, err := snaps.GetSnapshot(snap.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.FileCount != 1 || reloaded.EdgeCount != 1 || reloaded.GenCount != 1 {
		t.Fatalf("wrong counts: files=%d edges=%d gens=%d",
			reloaded.FileCount, reloaded.EdgeCount, reloaded.GenCount)
	}

	// 状态流转
	tm := time.Now()
	if err := snaps.UpdateSnapshotStatus(snap.ID, model.SnapshotComparable, &tm, nil); err != nil {
		t.Fatalf("finalize: %v", err)
	}
	tm2 := time.Now()
	if err := snaps.UpdateSnapshotStatus(snap.ID, model.SnapshotArchived, nil, &tm2); err != nil {
		t.Fatalf("archive: %v", err)
	}
	final, _ := snaps.GetSnapshot(snap.ID)
	if final.Status != model.SnapshotArchived || final.ArchivedAt == nil {
		t.Fatalf("archive not recorded: %+v", final)
	}
}

func TestListByTo(t *testing.T) {
	db := newTestDB(t)
	snaps := NewSnapshotStore(db.Handle)
	snap, _ := snaps.CreateSnapshot("s")
	_ = snaps.AddEdge(snap.ID, &model.DepEdge{From: "main.go", To: "util.go"})
	_ = snaps.AddEdge(snap.ID, &model.DepEdge{From: "svc.go", To: "util.go"})
	_ = snaps.AddEdge(snap.ID, &model.DepEdge{From: "x.go", To: "y.go"})
	edges, err := snaps.ListEdgesByTo(snap.ID, "util.go")
	if err != nil {
		t.Fatalf("list by to: %v", err)
	}
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges to util.go, got %d", len(edges))
	}
}

func TestRuleMatching(t *testing.T) {
	if !RuleMatches("gen/*.go", "gen/a.go") {
		t.Fatal("expected glob match")
	}
	if RuleMatches("gen/*.go", "src/a.go") {
		t.Fatal("unexpected match")
	}
	if !RuleMatches("gen/macros.inc", "gen/macros.inc") {
		t.Fatal("expected exact match")
	}
	if RuleMatches("gen/*.go", "generated/x.go") {
		t.Fatal("prefix collision should not match")
	}
	rules := []*model.Rule{
		{Name: "r1", OutputPattern: "gen/*.go"},
		{Name: "r2", OutputPattern: "src/*.c"},
	}
	if got := RuleMatchSet(rules, "gen/main.go"); len(got) != 1 {
		t.Fatalf("expected 1 match, got %d", len(got))
	}
}

func TestTrimPrefixes(t *testing.T) {
	paths := []string{"/a/b/c", "/a/b/d", "/a/e"}
	got := TrimPrefixes(paths)
	if len(got) != 3 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0] != "b/c" {
		t.Fatalf("expected b/c, got %s", got[0])
	}
}

func TestDiagnosisStore(t *testing.T) {
	db := newTestDB(t)
	snaps := NewSnapshotStore(db.Handle)
	diags := NewDiagnosisStore(db.Handle)

	base, _ := snaps.CreateSnapshot("base")
	head, _ := snaps.CreateSnapshot("head")
	d, err := diags.CreateDiagnosis(base.ID, head.ID)
	if err != nil {
		t.Fatalf("create diag: %v", err)
	}
	if d.Status != model.DiagPending {
		t.Fatalf("expected pending, got %s", d.Status)
	}
	// 同快照对重复创建 -> 唯一约束
	if _, err := diags.CreateDiagnosis(base.ID, head.ID); err == nil {
		t.Fatal("expected unique constraint error")
	}
	// 更新结果
	if err := diags.UpdateDiagnosisResult(d.ID, model.DiagGapFound, 3, 5, 1, "out.c", "gen.c"); err != nil {
		t.Fatalf("update result: %v", err)
	}
	got, _ := diags.GetDiagnosis(d.ID)
	if got.FirstGapOutput != "out.c" || got.ChangedCount != 3 || got.MissingGenCount != 1 {
		t.Fatalf("wrong result: %+v", got)
	}
	// 失效路径
	paths := []model.InvalidationPath{{Path: "a", Kind: "changed", Hop: 0}, {Path: "b", Kind: "invalidated", Hop: 1, Via: "a"}}
	if err := diags.SaveInvalidationPaths(d.ID, paths); err != nil {
		t.Fatalf("save paths: %v", err)
	}
	gotPaths, _ := diags.GetInvalidationPaths(d.ID)
	if len(gotPaths) != 2 {
		t.Fatalf("expected 2 paths, got %d", len(gotPaths))
	}
	// 解释并关闭
	if err := diags.ExplainDiagnosis(d.ID, "ok"); err != nil {
		t.Fatalf("explain: %v", err)
	}
	if err := diags.CloseDiagnosis(d.ID); err != nil {
		t.Fatalf("close: %v", err)
	}
	final, _ := diags.GetDiagnosis(d.ID)
	if final.Status != model.DiagClosed {
		t.Fatalf("expected closed, got %s", final.Status)
	}
	open, _ := diags.CountOpenDiagnoses()
	if open != 0 {
		t.Fatalf("expected 0 open, got %d", open)
	}
}

func TestRuleStore(t *testing.T) {
	db := newTestDB(t)
	rs := NewRuleStore(db.Handle)

	r, err := rs.CreateRule(&model.Rule{
		Name: "gen-rule", GeneratorPattern: "gen/*.inc", OutputPattern: "gen/*.c",
	})
	if err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if r.Status != model.RuleDraft || r.Version != 1 {
		t.Fatalf("wrong initial state: %+v", r)
	}
	// 发布
	pub, err := rs.PublishRule(r.ID)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if pub.Status != model.RulePublished || pub.Version != 2 {
		t.Fatalf("wrong published state: %+v", pub)
	}
	versions, err := rs.ListRuleVersions(r.ID)
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(versions))
	}
	// 已发布不可编辑
	if _, err := rs.UpdateRule(r.ID, "a", "b"); err == nil {
		t.Fatal("expected edit-after-publish error")
	}
	// 停用
	rt, err := rs.RetireRule(r.ID)
	if err != nil {
		t.Fatalf("retire: %v", err)
	}
	if rt.Status != model.RuleRetired {
		t.Fatalf("expected retired, got %s", rt.Status)
	}
}

var _ = filepath.Join // 保留导入占位，避免未来路径工具

// TestRuleMatchSetConcurrent 验证 RuleMatchSet 在并发调用下不共享可变临时状态：
// 每个调用者拿到的结果切片必须相互独立，不会因其它 goroutine 重置/追加而被串扰。
// 使用 -race 运行时，旧实现（包级 sharedRuleMatches）会报数据竞争并产生错误长度。
func TestRuleMatchSetConcurrent(t *testing.T) {
	rules := []*model.Rule{
		{Name: "go-src", OutputPattern: "gen/*.go"},
		{Name: "c-src", OutputPattern: "gen/*.c"},
		{Name: "inc", OutputPattern: "gen/*.inc"},
	}
	paths := []string{"gen/a.go", "gen/b.c", "gen/c.inc", "gen/d.h"}
	const goroutines = 8
	const iterations = 200
	done := make(chan error, goroutines)
	for g := 0; g < goroutines; g++ {
		go func(seed int) {
			for i := 0; i < iterations; i++ {
				path := paths[(seed+i)%len(paths)]
				got := RuleMatchSet(rules, path)
				// 让出 CPU，放大并发交错窗口，确保若有共享切片会被改写。
				runtime.Gosched()
				// 结果在调用后必须保持稳定：切片长度与内容不被其它调用破坏。
				expectMatch := false
				for _, r := range rules {
					if RuleMatches(r.OutputPattern, path) {
						expectMatch = true
						_ = r
					}
				}
				if (len(got) > 0) != expectMatch {
					done <- fmt.Errorf("path %s: got %d matches, expectMatch=%v", path, len(got), expectMatch)
					return
				}
				for _, r := range got {
					if !RuleMatches(r.OutputPattern, path) {
						done <- fmt.Errorf("path %s: result contains non-matching rule %s", path, r.Name)
						return
					}
				}
			}
			done <- nil
		}(g)
	}
	for g := 0; g < goroutines; g++ {
		if err := <-done; err != nil {
			t.Fatalf("concurrent RuleMatchSet: %v", err)
		}
	}
}
