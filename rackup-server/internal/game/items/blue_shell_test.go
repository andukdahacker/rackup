package items

import (
	"testing"

	"github.com/ducdo/rackup-server/internal/game"
)

// newTestGameState builds a 4-player GameState where neither the deployer
// nor the target is the referee. NewGameState picks the first non-host in
// slot order as referee, so we put "ref" in slot 1 and the host ("host")
// elsewhere — wait, that does not work. Instead we keep host at slot 1 and
// take the natural referee assignment, then alias players to fixed names so
// tests stay readable: deployer = host (slot 1), ref = first non-host in
// slot order (slot 2), target / other are play slots 3 and 4.
func newTestGameState(t *testing.T) *game.GameState {
	t.Helper()
	players := map[string]string{
		"deployer": "Deployer",
		"ref":      "Ref",
		"target":   "Target",
		"other":    "Other",
	}
	slots := map[string]int{
		"deployer": 1,
		"ref":      2,
		"target":   3,
		"other":    4,
	}
	gs := game.NewGameState(players, slots, 10, "deployer")
	// Sanity: target must not be referee (some tests need them on the
	// leaderboard, which excludes referees).
	if gs.Players["target"].IsReferee {
		t.Fatalf("test setup error: target unexpectedly assigned as referee")
	}
	if gs.Players["deployer"].IsReferee {
		t.Fatalf("test setup error: deployer unexpectedly assigned as referee")
	}
	return gs
}

func TestBlueShell_DeductsThreePoints(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 10

	bs := &BlueShell{}
	result, err := bs.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Score != 7 {
		t.Errorf("expected target score 7, got %d", gs.Players["target"].Score)
	}
	if result.ScoreChanges["target"] != -3 {
		t.Errorf("expected ScoreChanges[target] = -3, got %d", result.ScoreChanges["target"])
	}
}

func TestBlueShell_FloorsAtZero(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 2

	bs := &BlueShell{}
	result, err := bs.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Score != 0 {
		t.Errorf("expected target score 0 (floored), got %d", gs.Players["target"].Score)
	}
	// Truthful delta is -2, not -3.
	if result.ScoreChanges["target"] != -2 {
		t.Errorf("expected ScoreChanges[target] = -2 after floor, got %d", result.ScoreChanges["target"])
	}
}

func TestBlueShell_FloorsAtZeroWhenAlreadyZero(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 0

	bs := &BlueShell{}
	result, err := bs.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.Players["target"].Score != 0 {
		t.Errorf("expected target score to remain 0, got %d", gs.Players["target"].Score)
	}
	if result.ScoreChanges["target"] != 0 {
		t.Errorf("expected zero delta when target already at 0, got %d", result.ScoreChanges["target"])
	}
}

func TestBlueShell_SetsOffHandedFlag(t *testing.T) {
	gs := newTestGameState(t)
	gs.Players["target"].Score = 10

	bs := &BlueShell{}
	result, err := bs.Execute(gs, "deployer", "target")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if !gs.Players["target"].OffHanded {
		t.Error("expected target.OffHanded = true after Blue Shell")
	}
	statuses := result.StatusEffects["target"]
	if len(statuses) != 1 || statuses[0] != "off_handed" {
		t.Errorf("expected StatusEffects[target] = [off_handed], got %v", statuses)
	}
}

func TestBlueShell_UnknownTargetReturnsError(t *testing.T) {
	gs := newTestGameState(t)
	bs := &BlueShell{}
	if _, err := bs.Execute(gs, "deployer", "ghost"); err == nil {
		t.Error("expected error for unknown target")
	}
}

func TestBlueShell_RequiresTarget(t *testing.T) {
	bs := &BlueShell{}
	if !bs.RequiresTarget() {
		t.Error("Blue Shell must require a target")
	}
	if bs.RequiresVote() {
		t.Error("Blue Shell does not require a vote")
	}
}

func TestBlueShell_RegisteredInItemEffectRegistry(t *testing.T) {
	effect, ok := game.LookupItemEffect(game.ItemBlueshell)
	if !ok {
		t.Fatal("Blue Shell not registered in item effect registry")
	}
	if _, ok := effect.(*BlueShell); !ok {
		t.Errorf("registered effect is not *BlueShell, got %T", effect)
	}
}
