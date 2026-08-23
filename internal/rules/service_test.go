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
