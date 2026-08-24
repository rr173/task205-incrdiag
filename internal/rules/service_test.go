package rules

import (
	"errors"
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

// addGeneratedFixture 在指定快照中登记生成器源文件与生成文件，返回快照 ID。
// 用于规则补边测试：发布规则匹配 gen/*.c 输出。
func addGeneratedFixture(t *testing.T, snaps *store.SnapshotStore, name string) int64 {
	t.Helper()
	snap, err := snaps.CreateSnapshot(name)
	if err != nil {
		t.Fatalf("create snapshot: %v", err)
	}
	gen := &model.FileEntry{Path: "gen/macros.inc", Kind: model.FileSource,
		Digest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Size: 1}
	out := &model.FileEntry{Path: "gen/expanded.c", Kind: model.FileGenerated,
		Digest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Size: 1}
	for _, f := range []*model.FileEntry{gen, out} {
		if err := snaps.AddFile(snap.ID, f); err != nil {
			t.Fatalf("add file %s: %v", f.Path, err)
		}
	}
	return snap.ID
}

// publishMatchingRule 发布一条匹配 gen/*.c 输出、生成器为 gen/macros.inc 的规则。
func publishMatchingRule(t *testing.T, svc *Service) *model.Rule {
	t.Helper()
	rule, err := svc.Create(&model.Rule{
		Name:             "gen-macros-expanded",
		GeneratorPattern: "gen/macros.inc",
		OutputPattern:    "gen/*.c",
	})
	if err != nil {
		t.Fatalf("create rule: %v", err)
	}
	pub, err := svc.Publish(rule.ID)
	if err != nil {
		t.Fatalf("publish rule: %v", err)
	}
	return pub
}

// TestApplyToSnapshotRefusesArchivedSnapshot 断言规则补边对归档快照返回
// ErrArchived，且归档后的构建图保持不可变（无新增映射与依赖边）。
func TestApplyToSnapshotRefusesArchivedSnapshot(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	snaps := store.NewSnapshotStore(db.Handle)
	svc := NewService(store.NewRuleStore(db.Handle))
	publishMatchingRule(t, svc)

	snapID := addGeneratedFixture(t, snaps, "archived-build")
	if err := snaps.UpdateSnapshotStatus(snapID, model.SnapshotComparable, nil, nil); err != nil {
		t.Fatalf("finalize: %v", err)
	}
	if err := snaps.UpdateSnapshotStatus(snapID, model.SnapshotArchived, nil, nil); err != nil {
		t.Fatalf("archive: %v", err)
	}

	gensBefore, _ := snaps.ListGenMappings(snapID)
	edgesBefore, _ := snaps.ListEdges(snapID)

	n, err := svc.ApplyToSnapshot(snaps, snapID)
	if err == nil {
		t.Fatalf("ApplyToSnapshot() on archived snapshot: err = nil, want ErrArchived")
	}
	if !errors.Is(err, model.ErrArchived) {
		t.Fatalf("ApplyToSnapshot() err = %v, want ErrArchived", err)
	}
	if n != 0 {
		t.Fatalf("applied = %d, want 0 on archived snapshot", n)
	}

	// 归档构建图不可变：映射与边数量未变。
	gensAfter, _ := snaps.ListGenMappings(snapID)
	edgesAfter, _ := snaps.ListEdges(snapID)
	if len(gensAfter) != len(gensBefore) {
		t.Fatalf("gen mappings mutated on archived snapshot: before=%d after=%d",
			len(gensBefore), len(gensAfter))
	}
	if len(edgesAfter) != len(edgesBefore) {
		t.Fatalf("edges mutated on archived snapshot: before=%d after=%d",
			len(edgesBefore), len(edgesAfter))
	}
}

// TestApplyToSnapshotMutatesComparableSnapshot 断言补边对 comparable 快照
// 仍然生效（回归保障：状态守护未误拒合法写入）。
func TestApplyToSnapshotMutatesComparableSnapshot(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	snaps := store.NewSnapshotStore(db.Handle)
	svc := NewService(store.NewRuleStore(db.Handle))
	publishMatchingRule(t, svc)

	snapID := addGeneratedFixture(t, snaps, "comparable-build")
	if err := snaps.UpdateSnapshotStatus(snapID, model.SnapshotComparable, nil, nil); err != nil {
		t.Fatalf("finalize: %v", err)
	}

	n, err := svc.ApplyToSnapshot(snaps, snapID)
	if err != nil {
		t.Fatalf("ApplyToSnapshot() on comparable snapshot: err = %v, want nil", err)
	}
	if n != 1 {
		t.Fatalf("applied = %d, want 1 on comparable snapshot", n)
	}
	gens, _ := snaps.ListGenMappings(snapID)
	if len(gens) != 1 || !gens[0].Declared {
		t.Fatalf("expected 1 declared gen mapping, got %#v", gens)
	}
	edges, _ := snaps.ListEdges(snapID)
	if len(edges) != 1 || edges[0].Kind != model.EdgeInferred {
		t.Fatalf("expected 1 inferred edge, got %#v", edges)
	}
}

// TestApplyToSnapshotReportsNotFoundForMissingSnapshot 断言对不存在的快照
// 返回 ErrNotFound，而非误当作可写。
func TestApplyToSnapshotReportsNotFoundForMissingSnapshot(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	snaps := store.NewSnapshotStore(db.Handle)
	svc := NewService(store.NewRuleStore(db.Handle))
	publishMatchingRule(t, svc)

	n, err := svc.ApplyToSnapshot(snaps, 999)
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("ApplyToSnapshot(missing) err = %v, want ErrNotFound", err)
	}
	if n != 0 {
		t.Fatalf("applied = %d, want 0 for missing snapshot", n)
	}
}
