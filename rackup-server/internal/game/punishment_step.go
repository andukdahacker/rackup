package game

// cascadePriority maps cascade profiles to priority values.
// Higher value = higher priority. Never downgrade.
var cascadePriority = map[string]int{
	"routine":          0,
	"streak_milestone": 1,
	"triple_points":    2,
	"item_punishment":  3,
	"spicy":            4,
	"record_this":      5,
}

// PunishmentStep draws a punishment from the deck when a shot is missed.
// Implements ChainStep interface.
type PunishmentStep struct {
	Deck *PunishmentDeck
}

func (s *PunishmentStep) Execute(ctx *ChainContext) error {
	// Only draw punishment on missed shots.
	if ctx.ShotResult != "missed" {
		return nil
	}

	// Determine tier from game progression.
	tier := TierForProgression(ctx.gameState.CurrentRound, ctx.gameState.RoundCount)

	// Trap Card branch: if an active trap is set and the missing player
	// is NOT the deployer who set it, escalate to spicy tier. The trap
	// is consumed only AFTER a successful (non-empty) deck draw — see
	// Story 5.3 review fix #7 — so an exhausted spicy deck does not
	// silently swallow the deployer's investment.
	// The deployer is exempt from triggering their own trap. (FR36f.)
	trapPending := false
	var trapDeployer string
	if trap := ctx.gameState.ActiveTrapCard; trap != nil && trap.DeployerHash != ctx.ShooterHash {
		tier = TierSpicy
		trapPending = true
		trapDeployer = trap.DeployerHash
	}

	// Draw punishment.
	text, tierTag := s.Deck.Draw(tier)

	// Only commit the trap activation if we actually drew something.
	if trapPending && text != "" {
		ctx.TrapCardActivated = true
		ctx.TrapCardDeployerHash = trapDeployer
		ctx.gameState.ActiveTrapCard = nil
	}

	ctx.Punishment = text
	ctx.PunishmentTier = tierTag

	// Upgrade cascade profile based on punishment tier (never downgrade).
	var targetProfile string
	switch tier {
	case TierMild:
		targetProfile = "streak_milestone"
	case TierMedium:
		targetProfile = "item_punishment"
	case TierSpicy:
		targetProfile = "spicy"
	default:
		targetProfile = "streak_milestone"
	}

	currentPri := cascadePriority[ctx.CascadeProfile]
	targetPri := cascadePriority[targetProfile]
	// Never override "triple_points" — the final-3-rounds cinematic takes
	// precedence over a per-shot cascade upgrade. Same rule that
	// StreakUpdateStep already applies; extending it here keeps a
	// trap-fired spicy escalation from silently demoting the
	// triple-points overlay during the closing rounds (review fix #6).
	if targetPri > currentPri && ctx.CascadeProfile != "triple_points" {
		ctx.CascadeProfile = targetProfile
	}

	return nil
}
