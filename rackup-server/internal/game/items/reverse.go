package items

import (
	"errors"

	"github.com/ducdo/rackup-server/internal/game"
)

// Reverse swaps the deployer's score with the target's score
// (Story 5.3, FR36g). Equal scores still report a no-op delta so the
// broadcast carries the canonical effect type.
type Reverse struct{}

// Execute applies the Reverse effect.
func (r *Reverse) Execute(gs *game.GameState, userHash, targetHash string) (*game.EffectResult, error) {
	if gs == nil {
		return nil, errors.New("reverse: nil game state")
	}
	deployer := gs.Players[userHash]
	target := gs.Players[targetHash]
	if deployer == nil {
		return nil, errors.New("reverse: deployer not found")
	}
	if target == nil {
		return nil, errors.New("reverse: target not found")
	}

	deployerBefore := deployer.Score
	targetBefore := target.Score
	deployer.Score, target.Score = targetBefore, deployerBefore

	return &game.EffectResult{
		EffectType: game.ItemReverse,
		ScoreChanges: map[string]int{
			userHash:   targetBefore - deployerBefore,
			targetHash: deployerBefore - targetBefore,
		},
	}, nil
}

// RequiresTarget reports whether deployment requires a target. Reverse does.
func (r *Reverse) RequiresTarget() bool { return true }

// RequiresVote reports whether deployment requires a group vote.
func (r *Reverse) RequiresVote() bool { return false }

func init() {
	game.RegisterItemEffect(game.ItemReverse, &Reverse{})
}
