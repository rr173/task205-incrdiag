package rules

import (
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

// TestApplyUpgradesUndeclaredMappingAndRestoresInferredEdge 锁定：
// 已存在的未声明生成映射在被已发布规则匹配时，必须升级为声明状态，
// 且补一条推断边 generator -> output，使后续失效分析不再报缺口。
// 回归 bug：旧实现里 `if st != nil { continue }` 会跳过任何已存在映射
// （含未声明），导致映射永不升级、缺口永存。
func TestApplyUpgradesUndeclaredMappingAndRestoresInferredEdge(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	snaps := store.NewSnapshotStore(db.Handle)
	rs := store.NewRuleStore(db.Handle)
	svc := NewService(rs)

	const dig = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	snap, err := snaps.CreateSnapshot("head")
	if err != nil {
		t.Fatalf("CreateSnapshot() error = %v", err)
	}
	for _, f := range []struct {
		path string
		kind model.FileKind
	}{
		{"gen/macros.inc", model.FileSource},
		{"gen/expanded.c", model.FileGenerated},
	} {
		if err := snaps.AddFile(snap.ID, &model.FileEntry{
			Path: f.path, Kind: f.kind, Digest: dig, Size: 1,
		}); err != nil {
			t.Fatalf("AddFile(%s) error = %v", f.path, err)
		}
	}
	// 已存在的未声明生成映射（模拟生成器边缺失）。
	if err := snaps.AddGenMapping(snap.ID, &model.GenMapping{
		Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: false,
	}); err != nil {
		t.Fatalf("AddGenMapping() error = %v", err)
	}

	rule, err := svc.Create(&model.Rule{
		Name:             "gen-macros-expanded",
		GeneratorPattern: "gen/macros.inc",
		OutputPattern:    "gen/expanded.c",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := svc.Publish(rule.ID); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	applied, err := svc.ApplyToSnapshot(snaps, snap.ID)
	if err != nil {
		t.Fatalf("ApplyToSnapshot() error = %v", err)
	}
	if applied != 1 {
		t.Fatalf("applied = %d, want 1 (undeclared mapping should be upgraded)", applied)
	}

	// 映射升级为 declared=true。
	gm, err := snaps.GetGenMapping(snap.ID, "gen/expanded.c")
	if err != nil {
		t.Fatalf("GetGenMapping() error = %v", err)
	}
	if !gm.Declared {
		t.Fatalf("mapping still undeclared after rule apply: %+v", gm)
	}
	if gm.Generator != "gen/macros.inc" {
		t.Fatalf("generator changed on upgrade: got %s", gm.Generator)
	}

	// 对应推断边 generator -> output 已补回。
	edges, err := snaps.ListEdges(snap.ID)
	if err != nil {
		t.Fatalf("ListEdges() error = %v", err)
	}
	var hasInferred bool
	for _, e := range edges {
		if e.From == "gen/macros.inc" && e.To == "gen/expanded.c" && e.Kind == model.EdgeInferred {
			hasInferred = true
		}
	}
	if !hasInferred {
		t.Fatalf("missing inferred edge macros.inc -> expanded.c after rule apply, edges=%+v", edges)
	}
}

