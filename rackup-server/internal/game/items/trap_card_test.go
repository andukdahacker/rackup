package items

import (
	"testing"

	"github.com/ducdo/rackup-server/internal/game"
)

func TestTrapCard_ArmsActiveTrap(t *testing.T) {
	gs := newTestGameState(t)

	tc := &TrapCard{}
	result, err := tc.Execute(gs, "deployer", "")
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gs.ActiveTrapCard == nil {
		t.Fatal("expected ActiveTrapCard to be non-nil after deploy")
	}
	if gs.ActiveTrapCard.DeployerHash != "deployer" {
		t.Errorf("expected DeployerHash=deployer, got %q", gs.ActiveTrapCard.DeployerHash)
	}
	if result.EffectType != game.ItemTrapCard {
		t.Errorf("expected EffectType %q, got %q", game.ItemTrapCard, result.EffectType)
	}
}

func TestTrapCard_OverwriteReplacesPriorTrap(t *testing.T) {
	gs := newTestGameState(t)

	tc := &TrapCard{}
	if _, err := tc.Execute(gs, "deployer", ""); err != nil {
		t.Fatalf("first Execute error: %v", err)
	}
	// Second deploy by a different player should silently replace.
	if _, err := tc.Execute(gs, "other", ""); err != nil {
		t.Fatalf("second Execute error: %v", err)
	}
	if gs.ActiveTrapCard == nil || gs.ActiveTrapCard.DeployerHash != "other" {
		t.Errorf("expected ActiveTrapCard.DeployerHash=other after overwrite, got %+v", gs.ActiveTrapCard)
	}
}

func TestTrapCard_DoesNotRequireTarget(t *testing.T) {
	tc := &TrapCard{}
	if tc.RequiresTarget() {
		t.Error("Trap Card must NOT require a target")
	}
}

func TestTrapCard_RegisteredInItemEffectRegistry(t *testing.T) {
	if _, ok := game.LookupItemEffect(game.ItemTrapCard); !ok {
		t.Fatal("Trap Card not registered in item effect registry")
	}
}

func TestTrapCard_UnknownDeployerReturnsError(t *testing.T) {
	gs := newTestGameState(t)
	tc := &TrapCard{}
	if _, err := tc.Execute(gs, "ghost", ""); err == nil {
		t.Error("expected error for unknown deployer")
	}
}
