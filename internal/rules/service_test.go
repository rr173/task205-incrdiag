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

func TestApplyToSnapshotAddsOutputToGeneratorEdge(t *testing.T) {
	// 规则补边方向应为 output -> generator（输出依赖生成器），
	// 使后续传播可沿推断边反向失效生成输出。
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()
	snaps := store.NewSnapshotStore(db.Handle)
	ruleSvc := NewService(store.NewRuleStore(db.Handle))

	snap, _ := snaps.CreateSnapshot("s")
	_ = snaps.AddFile(snap.ID, &model.FileEntry{
		Path: "gen/macros.inc", Kind: model.FileSource,
		Digest: "1111111111111111111111111111111111111111111111111111111111111111", Size: 1,
	})
	_ = snaps.AddFile(snap.ID, &model.FileEntry{
		Path: "gen/expanded.c", Kind: model.FileGenerated,
		Digest: "2222222222222222222222222222222222222222222222222222222222222222", Size: 1,
	})
	rule, _ := ruleSvc.Create(&model.Rule{
		Name: "gen-macros-expanded", GeneratorPattern: "gen/macros.inc", OutputPattern: "gen/expanded.c",
	})
	if _, err := ruleSvc.Publish(rule.ID); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	applied, err := ruleSvc.ApplyToSnapshot(snaps, snap.ID)
	if err != nil {
		t.Fatalf("ApplyToSnapshot() error = %v", err)
	}
	if applied != 1 {
		t.Fatalf("expected 1 applied, got %d", applied)
	}
	edges, err := snaps.ListEdges(snap.ID)
	if err != nil {
		t.Fatalf("ListEdges() error = %v", err)
	}
	var inferred *model.DepEdge
	for _, e := range edges {
		if e.Kind == model.EdgeInferred {
			inferred = e
		}
	}
	if inferred == nil {
		t.Fatalf("expected an inferred edge, got %+v", edges)
	}
	if inferred.From != "gen/expanded.c" || inferred.To != "gen/macros.inc" {
		t.Fatalf("expected inferred edge output->generator (expanded.c -> macros.inc), got %+v", inferred)
	}
	maps, _ := snaps.ListGenMappings(snap.ID)
	if len(maps) != 1 || !maps[0].Declared {
		t.Fatalf("expected one declared gen mapping, got %+v", maps)
	}
}
