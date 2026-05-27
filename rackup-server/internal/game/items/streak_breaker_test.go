package items

import (
	"testing"

	"github.com/ducdo/rackup-server/internal/game"
)

func TestStreakBreaker_ResetsStreak(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Streak = 4

	sb := &StreakBreaker{}
	result, err := sb.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Streak != 0 {
		t.Errorf("expected target streak 0, got %d", gs.Players["target"].Streak)
	}
	if result.StreakChanges["target"] != -4 {
		t.Errorf("expected StreakChanges[target] = -4, got %d", result.StreakChanges["target"])
	}
}

func TestStreakBreaker_AlreadyZero(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Streak = 0

	sb := &StreakBreaker{}
	result, err := sb.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Streak != 0 {
		t.Errorf("expected target streak still 0, got %d", gs.Players["target"].Streak)
	}
	if result.StreakChanges["target"] != 0 {
		t.Errorf("expected zero delta when streak was already 0, got %d", result.StreakChanges["target"])
	}
}

func TestStreakBreaker_RequiresTarget(t *testing.T) {
	sb := &StreakBreaker{}
	if !sb.RequiresTarget() {
		t.Error("Streak Breaker must require a target")
	}
}

func TestStreakBreaker_RegisteredInItemEffectRegistry(t *testing.T) {
	if _, ok := game.LookupItemEffect(game.ItemStreakBreaker); !ok {
		t.Fatal("Streak Breaker not registered in item effect registry")
	}
}
