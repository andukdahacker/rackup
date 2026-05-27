package game

import "testing"

func TestPunishmentStep_MissedDrawsPunishment(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 2, // 20% → mild
		Players: map[string]*GamePlayer{
			"shooter": {DeviceIDHash: "shooter", DisplayName: "Alex"},
		},
	}

	ctx := &ChainContext{
		ShooterHash:    "shooter",
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.Punishment == "" {
		t.Error("expected punishment text for missed shot")
	}
	if ctx.PunishmentTier == "" {
		t.Error("expected punishment tier for missed shot")
	}
}

func TestPunishmentStep_MadeSkipsPunishment(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 2,
		Players: map[string]*GamePlayer{
			"shooter": {DeviceIDHash: "shooter", DisplayName: "Alex"},
		},
	}

	ctx := &ChainContext{
		ShooterHash:    "shooter",
		ShotResult:     "made",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.Punishment != "" {
		t.Errorf("expected no punishment for made shot, got %q", ctx.Punishment)
	}
	if ctx.PunishmentTier != "" {
		t.Errorf("expected no tier for made shot, got %q", ctx.PunishmentTier)
	}
}

func TestPunishmentStep_TierCalculation(t *testing.T) {
	tests := []struct {
		name         string
		currentRound int
		totalRounds  int
		wantTierIn   []string
	}{
		{"mild_early", 1, 10, []string{TierMild, TierCustom}},
		{"medium_mid", 5, 10, []string{TierMedium, TierCustom}},
		{"spicy_late", 9, 10, []string{TierSpicy, TierCustom}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deck := NewPunishmentDeck(nil)
			step := &PunishmentStep{Deck: deck}

			gs := &GameState{
				RoundCount:   tt.totalRounds,
				CurrentRound: tt.currentRound,
				Players: map[string]*GamePlayer{
					"shooter": {DeviceIDHash: "shooter", DisplayName: "Alex"},
				},
			}

			ctx := &ChainContext{
				ShooterHash:    "shooter",
				ShotResult:     "missed",
				CascadeProfile: "routine",
				gameState:      gs,
			}

			if err := step.Execute(ctx); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			found := false
			for _, allowed := range tt.wantTierIn {
				if ctx.PunishmentTier == allowed {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("tier %q not in allowed set %v", ctx.PunishmentTier, tt.wantTierIn)
			}
		})
	}
}

func TestPunishmentStep_CascadeUpgradeMild(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{RoundCount: 10, CurrentRound: 1} // mild

	ctx := &ChainContext{
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	step.Execute(ctx)
	// Mild → streak_milestone (priority 1 > routine 0).
	if ctx.CascadeProfile != "streak_milestone" {
		t.Errorf("expected cascade 'streak_milestone', got %q", ctx.CascadeProfile)
	}
}

func TestPunishmentStep_CascadeUpgradeMedium(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{RoundCount: 10, CurrentRound: 5} // medium

	ctx := &ChainContext{
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	step.Execute(ctx)
	if ctx.CascadeProfile != "item_punishment" {
		t.Errorf("expected cascade 'item_punishment', got %q", ctx.CascadeProfile)
	}
}

func TestPunishmentStep_CascadeUpgradeSpicy(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{RoundCount: 10, CurrentRound: 9} // spicy

	ctx := &ChainContext{
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	step.Execute(ctx)
	if ctx.CascadeProfile != "spicy" {
		t.Errorf("expected cascade 'spicy', got %q", ctx.CascadeProfile)
	}
}

func TestPunishmentStep_NeverDowngradeCascade(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{RoundCount: 10, CurrentRound: 1} // mild → streak_milestone

	ctx := &ChainContext{
		ShotResult:     "missed",
		CascadeProfile: "record_this", // already highest
		gameState:      gs,
	}

	step.Execute(ctx)
	if ctx.CascadeProfile != "record_this" {
		t.Errorf("cascade should not downgrade from record_this, got %q", ctx.CascadeProfile)
	}
}

func TestPunishmentStep_CustomPunishmentTierTag(t *testing.T) {
	// Create deck with ONLY a custom punishment in mild to guarantee drawing it.
	deck := &PunishmentDeck{
		pools: map[string][]string{
			TierMild:   {"My custom one"},
			TierMedium: {},
			TierSpicy:  {},
		},
		recent: make([]string, 0, recentListSize),
	}

	step := &PunishmentStep{Deck: deck}
	gs := &GameState{RoundCount: 10, CurrentRound: 1}

	ctx := &ChainContext{
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	step.Execute(ctx)
	if ctx.PunishmentTier != TierCustom {
		t.Errorf("expected tier %q for custom punishment, got %q", TierCustom, ctx.PunishmentTier)
	}
}

func TestPunishmentStep_TrapCardEscalatesToSpicy(t *testing.T) {
	// Use a deck with ONLY a built-in spicy entry so the draw is tagged
	// `TierSpicy` (not `TierCustom` — the deck tags non-built-ins as
	// custom). This lets the test strictly assert spicy-tier routing
	// rather than the loose `TierSpicy || TierCustom` check that masked
	// bugs (Story 5.3 review fix #12).
	deck := &PunishmentDeck{
		pools: map[string][]string{
			TierMild:   {},
			TierMedium: {},
			TierSpicy:  {builtInSpicy[0]},
		},
		recent: make([]string, 0, recentListSize),
	}
	step := &PunishmentStep{Deck: deck}

	// Mild round (1/10) — without a trap, the tier would be mild.
	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 1,
		Players: map[string]*GamePlayer{
			"deployer": {DeviceIDHash: "deployer", DisplayName: "D"},
			"victim":   {DeviceIDHash: "victim", DisplayName: "V"},
		},
		ActiveTrapCard: &TrapCardState{DeployerHash: "deployer"},
	}

	ctx := &ChainContext{
		ShooterHash:    "victim",
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !ctx.TrapCardActivated {
		t.Error("expected TrapCardActivated to be true")
	}
	if ctx.TrapCardDeployerHash != "deployer" {
		t.Errorf("expected TrapCardDeployerHash=deployer, got %q", ctx.TrapCardDeployerHash)
	}
	// The trap forces a spicy draw — strict assertion (review fix #12).
	if ctx.PunishmentTier != TierSpicy {
		t.Errorf("expected spicy tier from trap, got %q", ctx.PunishmentTier)
	}
	// Cascade upgrades to spicy from a triggered trap (priority 4 > routine 0).
	if ctx.CascadeProfile != "spicy" {
		t.Errorf("expected cascade 'spicy', got %q", ctx.CascadeProfile)
	}
	if gs.ActiveTrapCard != nil {
		t.Error("expected ActiveTrapCard to be cleared after triggering")
	}
}

// TestPunishmentStep_TrapCardPreservesTriplePoints verifies that a trap-fired
// spicy escalation does NOT silently demote an active triple_points cinematic
// during the closing rounds (Story 5.3 review fix #6).
func TestPunishmentStep_TrapCardPreservesTriplePoints(t *testing.T) {
	deck := &PunishmentDeck{
		pools: map[string][]string{
			TierMild:   {},
			TierMedium: {},
			TierSpicy:  {builtInSpicy[0]},
		},
		recent: make([]string, 0, recentListSize),
	}
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 9, // triple-points window
		Players: map[string]*GamePlayer{
			"deployer": {DeviceIDHash: "deployer"},
			"victim":   {DeviceIDHash: "victim"},
		},
		ActiveTrapCard: &TrapCardState{DeployerHash: "deployer"},
	}

	ctx := &ChainContext{
		ShooterHash:    "victim",
		ShotResult:     "missed",
		CascadeProfile: "triple_points", // already in the cinematic window
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.CascadeProfile != "triple_points" {
		t.Errorf("trap fire must not demote triple_points cinematic; got %q", ctx.CascadeProfile)
	}
	if !ctx.TrapCardActivated {
		t.Error("expected trap to still fire (just without overriding cascade)")
	}
}

// TestPunishmentStep_TrapCardNotConsumedOnEmptyDeck verifies that the trap
// is preserved if the spicy deck draw returns empty text (Story 5.3 review
// fix #7).
func TestPunishmentStep_TrapCardNotConsumedOnEmptyDeck(t *testing.T) {
	// Empty spicy pool — Draw will return ("", "spicy") or similar empty text.
	deck := &PunishmentDeck{
		pools: map[string][]string{
			TierMild:   {},
			TierMedium: {},
			TierSpicy:  {},
		},
		recent: make([]string, 0, recentListSize),
	}
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 1,
		Players: map[string]*GamePlayer{
			"deployer": {DeviceIDHash: "deployer"},
			"victim":   {DeviceIDHash: "victim"},
		},
		ActiveTrapCard: &TrapCardState{DeployerHash: "deployer"},
	}

	ctx := &ChainContext{
		ShooterHash:    "victim",
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// If the deck genuinely returned empty text, the trap should NOT be
	// consumed and TrapCardActivated should not be set.
	if ctx.Punishment == "" {
		if ctx.TrapCardActivated {
			t.Error("trap activation must require a successful (non-empty) draw")
		}
		if gs.ActiveTrapCard == nil {
			t.Error("trap should remain armed when deck draw is empty")
		}
	}
}

func TestPunishmentStep_TrapCardDeployerExempt(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	// Deployer themselves misses — trap should NOT fire.
	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 1, // mild
		Players: map[string]*GamePlayer{
			"deployer": {DeviceIDHash: "deployer", DisplayName: "D"},
		},
		ActiveTrapCard: &TrapCardState{DeployerHash: "deployer"},
	}

	ctx := &ChainContext{
		ShooterHash:    "deployer",
		ShotResult:     "missed",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.TrapCardActivated {
		t.Error("trap must not fire when the deployer themselves misses")
	}
	if ctx.TrapCardDeployerHash != "" {
		t.Errorf("expected empty TrapCardDeployerHash, got %q", ctx.TrapCardDeployerHash)
	}
	if gs.ActiveTrapCard == nil {
		t.Error("trap should still be armed when deployer misses")
	}
	// Mild round, normal cascade upgrade path.
	if ctx.CascadeProfile != "streak_milestone" {
		t.Errorf("expected cascade 'streak_milestone' (mild), got %q", ctx.CascadeProfile)
	}
}

func TestPunishmentStep_TrapCardOnMadeShotNoTrigger(t *testing.T) {
	deck := NewPunishmentDeck(nil)
	step := &PunishmentStep{Deck: deck}

	gs := &GameState{
		RoundCount:   10,
		CurrentRound: 1,
		Players: map[string]*GamePlayer{
			"deployer": {DeviceIDHash: "deployer"},
			"shooter":  {DeviceIDHash: "shooter"},
		},
		ActiveTrapCard: &TrapCardState{DeployerHash: "deployer"},
	}

	ctx := &ChainContext{
		ShooterHash:    "shooter",
		ShotResult:     "made",
		CascadeProfile: "routine",
		gameState:      gs,
	}

	if err := step.Execute(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ctx.TrapCardActivated {
		t.Error("trap must not fire on a made shot")
	}
	if gs.ActiveTrapCard == nil {
		t.Error("trap should remain armed after a made shot")
	}
}
