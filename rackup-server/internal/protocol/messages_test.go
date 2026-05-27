package protocol

import (
	"encoding/json"
	"testing"
)

func TestTurnCompletePayload_JSONWithItemDrop(t *testing.T) {
	payload := TurnCompletePayload{
		ShooterHash:        "hash-a",
		Result:             "missed",
		PointsAwarded:      0,
		NewScore:           5,
		NewStreak:          0,
		CurrentShooterHash: "hash-b",
		CurrentRound:       3,
		IsGameOver:         false,
		StreakLabel:         "",
		StreakMilestone:     false,
		CascadeProfile:     "item_punishment",
		IsTriplePoints:     false,
		Punishment: &PunishmentPayload{
			Text: "Take a sip",
			Tier: "mild",
		},
		ItemDrop: &ItemDropPayload{
			Item:     "blue_shell",
			PlayerID: "hash-a",
		},
	}

	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded TurnCompletePayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.ItemDrop == nil {
		t.Fatal("expected ItemDrop to be present")
	}
	if decoded.ItemDrop.Item != "blue_shell" {
		t.Errorf("expected item 'blue_shell', got %q", decoded.ItemDrop.Item)
	}
	if decoded.ItemDrop.PlayerID != "hash-a" {
		t.Errorf("expected playerId 'hash-a', got %q", decoded.ItemDrop.PlayerID)
	}
}

func TestTurnCompletePayload_JSONWithoutItemDrop(t *testing.T) {
	payload := TurnCompletePayload{
		ShooterHash:        "hash-a",
		Result:             "made",
		PointsAwarded:      3,
		NewScore:           8,
		NewStreak:          1,
		CurrentShooterHash: "hash-b",
		CurrentRound:       3,
		IsGameOver:         false,
		CascadeProfile:     "routine",
	}

	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	// Verify itemDrop is omitted from JSON.
	var raw map[string]interface{}
	json.Unmarshal(data, &raw)
	if _, exists := raw["itemDrop"]; exists {
		t.Error("expected itemDrop to be omitted when nil")
	}

	var decoded TurnCompletePayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.ItemDrop != nil {
		t.Error("expected ItemDrop to be nil")
	}
}

func TestItemDeployPayload_JSON(t *testing.T) {
	payload := ItemDeployPayload{
		Item:     "blue_shell",
		TargetID: "target-hash",
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded ItemDeployPayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded.Item != "blue_shell" {
		t.Errorf("expected Item blue_shell, got %q", decoded.Item)
	}
	if decoded.TargetID != "target-hash" {
		t.Errorf("expected TargetID target-hash, got %q", decoded.TargetID)
	}
}

func TestItemDeployPayload_JSONOmitsEmptyTarget(t *testing.T) {
	payload := ItemDeployPayload{Item: "shield"}
	data, _ := json.Marshal(payload)
	var raw map[string]interface{}
	json.Unmarshal(data, &raw)
	if _, exists := raw["targetId"]; exists {
		t.Error("expected targetId to be omitted when empty")
	}
}

func TestItemDeployedPayload_JSON(t *testing.T) {
	payload := ItemDeployedPayload{
		Item:       "blue_shell",
		DeployerID: "deployer-hash",
		TargetID:   "target-hash",
		Leaderboard: []LeaderboardEntry{
			{DeviceIDHash: "p1", DisplayName: "Alice", Score: 10, Rank: 1},
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded ItemDeployedPayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded.DeployerID != "deployer-hash" {
		t.Errorf("expected DeployerID deployer-hash, got %q", decoded.DeployerID)
	}
	if len(decoded.Leaderboard) != 1 {
		t.Errorf("expected 1 leaderboard entry, got %d", len(decoded.Leaderboard))
	}
}

func TestEffectResultPayload_JSON(t *testing.T) {
	payload := EffectResultPayload{
		EffectType:    "blue_shell",
		ScoreChanges:  map[string]int{"target": -3},
		StreakChanges: map[string]int{"target": -2},
		StatusEffects: map[string][]string{"target": {"off_handed"}},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded EffectResultPayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded.EffectType != "blue_shell" {
		t.Errorf("EffectType: got %q", decoded.EffectType)
	}
	if decoded.ScoreChanges["target"] != -3 {
		t.Errorf("ScoreChanges: got %v", decoded.ScoreChanges)
	}
	if len(decoded.StatusEffects["target"]) != 1 || decoded.StatusEffects["target"][0] != "off_handed" {
		t.Errorf("StatusEffects: got %v", decoded.StatusEffects)
	}
}

func TestItemDeployedPayload_WithEffectResult(t *testing.T) {
	payload := ItemDeployedPayload{
		Item:       "blue_shell",
		DeployerID: "d",
		TargetID:   "t",
		Leaderboard: []LeaderboardEntry{{
			DeviceIDHash:  "t",
			DisplayName:   "Target",
			Score:         7,
			Streak:        0,
			StreakLabel:   "",
			Rank:          2,
			ActiveEffects: []string{"off_handed"},
		}},
		EffectResult: &EffectResultPayload{
			EffectType:    "blue_shell",
			ScoreChanges:  map[string]int{"t": -3},
			StatusEffects: map[string][]string{"t": {"off_handed"}},
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded ItemDeployedPayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded.EffectResult == nil {
		t.Fatal("EffectResult missing")
	}
	if decoded.EffectResult.EffectType != "blue_shell" {
		t.Errorf("EffectType: got %q", decoded.EffectResult.EffectType)
	}
	if len(decoded.Leaderboard) != 1 || len(decoded.Leaderboard[0].ActiveEffects) != 1 {
		t.Errorf("LeaderboardEntry.ActiveEffects round-trip lost: %+v", decoded.Leaderboard)
	}
	if decoded.Leaderboard[0].ActiveEffects[0] != "off_handed" {
		t.Errorf("ActiveEffects[0]: got %q", decoded.Leaderboard[0].ActiveEffects[0])
	}
}

func TestTurnCompletePayload_TrapCardFields(t *testing.T) {
	payload := TurnCompletePayload{
		ShooterHash:          "victim",
		Result:               "missed",
		CurrentShooterHash:   "next",
		CurrentRound:         3,
		TrapCardActivated:    true,
		TrapCardDeployerHash: "deployer",
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded TurnCompletePayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if !decoded.TrapCardActivated {
		t.Error("expected TrapCardActivated true")
	}
	if decoded.TrapCardDeployerHash != "deployer" {
		t.Errorf("TrapCardDeployerHash: got %q", decoded.TrapCardDeployerHash)
	}
}

func TestItemFizzledPayload_JSON(t *testing.T) {
	payload := ItemFizzledPayload{
		Item:   "shield",
		Reason: "ITEM_CONSUMED",
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	var decoded ItemFizzledPayload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if decoded.Item != "shield" {
		t.Errorf("expected Item shield, got %q", decoded.Item)
	}
	if decoded.Reason != "ITEM_CONSUMED" {
		t.Errorf("expected Reason ITEM_CONSUMED, got %q", decoded.Reason)
	}
}
