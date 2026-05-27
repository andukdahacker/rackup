package items

import (
	"errors"

	"github.com/ducdo/rackup-server/internal/game"
)

// TrapCard arms a deferred punishment trigger (Story 5.3, FR36f).
//
// Unlike the other offensive items, Trap Card resolves on the NEXT missed
// shot from any player other than the deployer. The deploy step simply sets
// GameState.ActiveTrapCard; PunishmentStep is responsible for detecting the
// armed trap and escalating the missing player's draw to spicy tier.
//
// Behaviors:
//   - The deployer is exempt from triggering their own trap.
//   - Overwrite: deploying a second Trap Card while one is active replaces
//     the existing trap silently (use-it-or-lose-it, consistent with item
//     slot semantics).
//   - On game end the active trap simply expires when GameState is discarded;
//     no special cleanup is needed.
//
// Per the PRD, "the deployer's punishment" is interpreted as a draw from the
// spicy tier (the deployer's implied tier) rather than a pre-stored text.
type TrapCard struct{}

// Execute arms the trap.
func (t *TrapCard) Execute(gs *game.GameState, userHash, targetHash string) (*game.EffectResult, error) {
	if gs == nil {
		return nil, errors.New("trap_card: nil game state")
	}
	if _, ok := gs.Players[userHash]; !ok {
		return nil, errors.New("trap_card: deployer not found")
	}

	gs.ActiveTrapCard = &game.TrapCardState{DeployerHash: userHash}

	return &game.EffectResult{
		EffectType:    game.ItemTrapCard,
		StatusEffects: map[string][]string{userHash: {"trap_card_armed"}},
	}, nil
}

// RequiresTarget reports whether deployment requires a target. Trap Card is non-targeted.
func (t *TrapCard) RequiresTarget() bool { return false }

// RequiresVote reports whether deployment requires a group vote.
func (t *TrapCard) RequiresVote() bool { return false }

func init() {
	game.RegisterItemEffect(game.ItemTrapCard, &TrapCard{})
}
