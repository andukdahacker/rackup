// Package items contains the per-item ItemEffect implementations registered
// into game.itemEffectRegistry via init(). The package is blank-imported by
// the room package so the runtime sees all effects without the game package
// importing items (which would create a cycle).
package items

import (
	"errors"

	"github.com/ducdo/rackup-server/internal/game"
)

// BlueShell deducts 3 points from the target (floored at 0) and marks the
// target off-handed for their next turn (Story 5.3, FR36a).
//
// Item point values are FIXED — Blue Shell always removes exactly 3 points
// regardless of triple-points mode. Per FR31, only base shots, streak
// bonuses, and mission bonuses are tripled. Item effects are excluded.
type BlueShell struct{}

// Execute applies the Blue Shell effect.
func (b *BlueShell) Execute(gs *game.GameState, userHash, targetHash string) (*game.EffectResult, error) {
	if gs == nil {
		return nil, errors.New("blue_shell: nil game state")
	}
	target := gs.Players[targetHash]
	if target == nil {
		return nil, errors.New("blue_shell: target not found")
	}

	// Compute the actual delta after flooring at 0 so the broadcast carries
	// the truthful score change clients can render.
	delta := -3
	if target.Score+delta < 0 {
		delta = -target.Score
	}
	target.Score += delta
	target.OffHanded = true

	return &game.EffectResult{
		EffectType:    game.ItemBlueshell,
		ScoreChanges:  map[string]int{targetHash: delta},
		StatusEffects: map[string][]string{targetHash: {"off_handed"}},
	}, nil
}

// RequiresTarget reports whether deployment requires a target. Blue Shell does.
func (b *BlueShell) RequiresTarget() bool { return true }

// RequiresVote reports whether deployment requires a group vote. Blue Shell does not.
func (b *BlueShell) RequiresVote() bool { return false }

func init() {
	game.RegisterItemEffect(game.ItemBlueshell, &BlueShell{})
}
