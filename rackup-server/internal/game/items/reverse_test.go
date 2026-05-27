package items

import (
	"testing"

	"github.com/ducdo/rackup-server/internal/game"
)

func TestReverse_SwapsScores(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["deployer"].Score = 3
	gs.Players["target"].Score = 17

	r := &Reverse{}
	result, err := r.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["deployer"].Score != 17 {
		t.Errorf("expected deployer 17, got %d", gs.Players["deployer"].Score)
	}
	if gs.Players["target"].Score != 3 {
		t.Errorf("expected target 3, got %d", gs.Players["target"].Score)
	}
	if result.ScoreChanges["deployer"] != 14 || result.ScoreChanges["target"] != -14 {
		t.Errorf("unexpected ScoreChanges: %v", result.ScoreChanges)
	}
}

func TestReverse_EqualScores(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["deployer"].Score = 8
	gs.Players["target"].Score = 8

	r := &Reverse{}
	result, err := r.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["deployer"].Score != 8 || gs.Players["target"].Score != 8 {
		t.Errorf("equal scores should remain equal, got %d / %d", gs.Players["deployer"].Score, gs.Players["target"].Score)
	}
	if result.ScoreChanges["deployer"] != 0 || result.ScoreChanges["target"] != 0 {
		t.Errorf("expected zero deltas for equal scores, got %v", result.ScoreChanges)
	}
}

func TestReverse_ZeroScores(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["deployer"].Score = 0
	gs.Players["target"].Score = 0

	r := &Reverse{}
	if _, err := r.Execute(gs, "deployer", "target"); err != nil {
		t.Fatalf("Execute returned error on zero scores: %v", err)
	}
}

func TestReverse_RequiresTarget(t *testing.T) {
	r := &Reverse{}
	if !r.RequiresTarget() {
		t.Error("Reverse must require a target")
	}
}

func TestReverse_RegisteredInItemEffectRegistry(t *testing.T) {
	if _, ok := game.LookupItemEffect(game.ItemReverse); !ok {
		t.Fatal("Reverse not registered in item effect registry")
	}
}
