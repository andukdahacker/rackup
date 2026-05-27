package items

import (
	"errors"

	"github.com/ducdo/rackup-server/internal/game"
)

// ScoreSteal transfers up to 5 points from the target to the deployer
// (Story 5.3, FR36c). The target's score floors at 0; the deployer
// receives only the points actually deducted from the target.
//
// Item point values are FIXED — the transfer is always at most 5 points
// regardless of triple-points mode (per FR31, item effects are not tripled).
type ScoreSteal struct{}

// Execute applies the Score Steal effect.
func (s *ScoreSteal) Execute(gs *game.GameState, userHash, targetHash string) (*game.EffectResult, error) {
	if gs == nil {
		return nil, errors.New("score_steal: nil game state")
	}
	deployer := gs.Players[userHash]
	target := gs.Players[targetHash]
	if deployer == nil {
		return nil, errors.New("score_steal: deployer not found")
	}
	if target == nil {
		return nil, errors.New("score_steal: target not found")
	}

	transfer := 5
	if target.Score < transfer {
		transfer = target.Score
	}
	target.Score -= transfer
	deployer.Score += transfer

	return &game.EffectResult{
		EffectType: game.ItemScoreSteal,
		ScoreChanges: map[string]int{
			targetHash: -transfer,
			userHash:   transfer,
		},
	}, nil
}

// RequiresTarget reports whether deployment requires a target. Score Steal does.
func (s *ScoreSteal) RequiresTarget() bool { return true }

// RequiresVote reports whether deployment requires a group vote.
func (s *ScoreSteal) RequiresVote() bool { return false }

func init() {
	game.RegisterItemEffect(game.ItemScoreSteal, &ScoreSteal{})
}
