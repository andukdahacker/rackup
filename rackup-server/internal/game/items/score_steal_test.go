package items

import (
	"testing"

	"github.com/ducdo/rackup-server/internal/game"
)

func TestScoreSteal_TransfersFivePoints(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 12
	gs.Players["deployer"].Score = 4

	ss := &ScoreSteal{}
	result, err := ss.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Score != 7 {
		t.Errorf("expected target score 7, got %d", gs.Players["target"].Score)
	}
	if gs.Players["deployer"].Score != 9 {
		t.Errorf("expected deployer score 9, got %d", gs.Players["deployer"].Score)
	}
	if result.ScoreChanges["target"] != -5 || result.ScoreChanges["deployer"] != 5 {
		t.Errorf("unexpected ScoreChanges: %v", result.ScoreChanges)
	}
}

func TestScoreSteal_PartialWhenTargetHasFewerThanFive(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 2
	gs.Players["deployer"].Score = 7

	ss := &ScoreSteal{}
	result, err := ss.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Score != 0 {
		t.Errorf("expected target score 0 (floored), got %d", gs.Players["target"].Score)
	}
	if gs.Players["deployer"].Score != 9 {
		t.Errorf("expected deployer score 9 (only 2 transferred), got %d", gs.Players["deployer"].Score)
	}
	if result.ScoreChanges["target"] != -2 || result.ScoreChanges["deployer"] != 2 {
		t.Errorf("unexpected ScoreChanges: %v", result.ScoreChanges)
	}
}

func TestScoreSteal_TargetAtZero(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 0
	gs.Players["deployer"].Score = 5

	ss := &ScoreSteal{}
	result, err := ss.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["deployer"].Score != 5 {
		t.Errorf("expected deployer score unchanged at 5, got %d", gs.Players["deployer"].Score)
	}
	if result.ScoreChanges["target"] != 0 || result.ScoreChanges["deployer"] != 0 {
		t.Errorf("expected zero deltas when target had no points, got %v", result.ScoreChanges)
	}
}

func TestScoreSteal_RequiresTarget(t *testing.T) {
	ss := &ScoreSteal{}
	if !ss.RequiresTarget() {
		t.Error("Score Steal must require a target")
	}
	if ss.RequiresVote() {
		t.Error("Score Steal does not require a vote")
	}
}

func TestScoreSteal_RegisteredInItemEffectRegistry(t *testing.T) {
	if _, ok := game.LookupItemEffect(game.ItemScoreSteal); !ok {
		t.Fatal("Score Steal not registered in item effect registry")
	}
}
