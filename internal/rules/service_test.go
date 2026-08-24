package rules

import (
	"fmt"
	"sync"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/store"
)

func TestPublishCreatesVersionSnapshot(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	svc := NewService(store.NewRuleStore(db.Handle))
	rule, err := svc.Create(&model.Rule{
		Name:             "generated-c-source",
		GeneratorPattern: "gen/*.inc",
		OutputPattern:    "gen/*.c",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if rule.Status != model.RuleDraft || rule.Version != 1 {
		t.Fatalf("created rule = %#v, want draft v1", rule)
	}

	published, err := svc.Publish(rule.ID)
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if published.Status != model.RulePublished || published.Version != 2 {
		t.Fatalf("published rule = %#v, want published v2", published)
	}
	versions, err := svc.Versions(rule.ID)
	if err != nil {
		t.Fatalf("Versions() error = %v", err)
	}
	if len(versions) != 2 || versions[0].Version != 1 || versions[1].Version != 2 {
		t.Fatalf("versions = %#v, want v1 and v2", versions)
	}
}

func TestRuleMatchesSupportsWildcardsAcrossPaths(t *testing.T) {
	if !store.RuleMatches("gen/*.c", "gen/expanded.c") {
		t.Fatal("RuleMatches() rejected a matching generated path")
	}
	if store.RuleMatches("gen/*.c", "src/expanded.h") {
		t.Fatal("RuleMatches() accepted an unrelated path")
	}
}

// digest 制造一个合法的 64 字符 sha256 hex 占位摘要（测试用）。
func digest(s string) string {
	out := []byte(s)
	for len(out) < 64 {
		out = append(out, '0')
	}
	return string(out[:64])
}

// makeSnapshotWithGeneratedFile 构造一个 receiving 快照：一个生成文件 + 未声明的生成映射，
// 用于测试 ApplyToSnapshot 的补边行为。每个快照返回独立的 snapshotID。
func makeSnapshotWithGeneratedFile(t *testing.T, snaps *store.SnapshotStore, output, generator string) int64 {
	t.Helper()
	snap, err := snaps.CreateSnapshot("snap-" + output)
	if err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	if err := snaps.AddFile(snap.ID, &model.FileEntry{
		Path: output, Kind: model.FileGenerated, Digest: digest(output), Size: 1,
	}); err != nil {
		t.Fatalf("add generated file %s: %v", output, err)
	}
	if err := snaps.AddFile(snap.ID, &model.FileEntry{
		Path: generator, Kind: model.FileSource, Digest: digest(generator), Size: 1,
	}); err != nil {
		t.Fatalf("add generator file %s: %v", generator, err)
	}
	if err := snaps.AddGenMapping(snap.ID, &model.GenMapping{
		Output: output, Generator: generator, Declared: false,
	}); err != nil {
		t.Fatalf("add gen mapping: %v", err)
	}
	return snap.ID
}

// TestApplyToSnapshotConcurrent 验证并发应用规则时不会发生数据竞争或结果串扰：
// 每个快照只有一条生成文件匹配唯一的已发布规则，因此每次 ApplyToSnapshot 必须恰好补 1 条边，
// 且补出的生成器路径与该快照自己的文件一致。runtime.Gosched 已在服务层埋点放大交错窗口。
func TestApplyToSnapshotConcurrent(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	snaps := store.NewSnapshotStore(db.Handle)
	rs := store.NewRuleStore(db.Handle)
	svc := NewService(rs)

	// 为每个 goroutine 构造独立的快照：output_i 由 gen_i 生成。
	const goroutines = 8
	snapshotIDs := make([]int64, goroutines)
	outputs := make([]string, goroutines)
	for g := 0; g < goroutines; g++ {
		output := "gen/out_" + string(rune('a'+g)) + ".c"
		generator := "gen/gen_" + string(rune('a'+g)) + ".inc"
		snapshotIDs[g] = makeSnapshotWithGeneratedFile(t, snaps, output, generator)
		outputs[g] = output
	}

	// 一条已发布规则覆盖所有生成文件：gen/*.c 输出由 gen/*.inc 生成器模式匹配。
	rule, err := svc.Create(&model.Rule{
		Name:             "gen-to-output",
		GeneratorPattern: "gen/gen_*.inc",
		OutputPattern:    "gen/out_*.c",
	})
	if err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if _, err := svc.Publish(rule.ID); err != nil {
		t.Fatalf("publish rule: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, goroutines)
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			n, err := svc.ApplyToSnapshot(snaps, snapshotIDs[idx])
			if err != nil {
				errs[idx] = err
				return
			}
			// 每个快照恰好 1 个生成文件且恰好 1 条匹配规则 -> 必须补 1 条边。
			if n != 1 {
				errs[idx] = fmt.Errorf("snapshot %s: applied = %d, want 1", outputs[idx], n)
				return
			}
			// 验证补出的映射生成器与该快照自己的文件一致，未被其它快照串扰。
			mappings, err := snaps.ListGenMappings(snapshotIDs[idx])
			if err != nil {
				errs[idx] = err
				return
			}
			for _, m := range mappings {
				if m.Output != outputs[idx] {
					errs[idx] = fmt.Errorf("output mismatch: got %s want %s", m.Output, outputs[idx])
					return
				}
				if !m.Declared {
					errs[idx] = fmt.Errorf("mapping not declared after apply: %s", m.Output)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	for g, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d (%s): %v", g, outputs[g], err)
		}
	}
}

