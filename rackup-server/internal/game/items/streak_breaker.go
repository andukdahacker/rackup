package items

import (
	"errors"

	"github.com/ducdo/rackup-server/internal/game"
)

// StreakBreaker resets a target's streak to zero (Story 5.3, FR36d).
// Already-zero streaks are still reported in the EffectResult so the client
// can render the event feed entry consistently.
type StreakBreaker struct{}

// Execute applies the Streak Breaker effect.
func (s *StreakBreaker) Execute(gs *game.GameState, userHash, targetHash string) (*game.EffectResult, error) {
	if gs == nil {
		return nil, errors.New("streak_breaker: nil game state")
	}
	target := gs.Players[targetHash]
	if target == nil {
		return nil, errors.New("streak_breaker: target not found")
	}

	delta := -target.Streak
	target.Streak = 0

	return &game.EffectResult{
		EffectType:    game.ItemStreakBreaker,
		StreakChanges: map[string]int{targetHash: delta},
	}, nil
}

// RequiresTarget reports whether deployment requires a target. Streak Breaker does.
func (s *StreakBreaker) RequiresTarget() bool { return true }

// RequiresVote reports whether deployment requires a group vote.
func (s *StreakBreaker) RequiresVote() bool { return false }

func init() {
	game.RegisterItemEffect(game.ItemStreakBreaker, &StreakBreaker{})
}
