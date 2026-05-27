import 'package:equatable/equatable.dart';
import 'package:rackup/features/game/bloc/game_event.dart';

/// Events for the LeaderboardBloc.
sealed class LeaderboardEvent extends Equatable {
  const LeaderboardEvent();

  @override
  List<Object?> get props => [];
}

/// Leaderboard was updated — server broadcast (past tense).
class LeaderboardUpdated extends LeaderboardEvent {
  const LeaderboardUpdated({
    required this.entries,
    this.shooterHash = '',
    this.streakMilestone = false,
    this.cascadeProfile = 'routine',
  });

  /// Sorted leaderboard entries from server.
  final List<LeaderboardEntry> entries;

  /// The shooter whose turn just completed.
  final String shooterHash;

  /// True when streak threshold was just crossed.
  final bool streakMilestone;

  /// Cascade timing profile.
  final String cascadeProfile;

  @override
  List<Object?> get props =>
      [entries, shooterHash, streakMilestone, cascadeProfile];
}

/// Refresh leaderboard rankings without invoking turn-completion side
/// effects (no shooter highlight, no streak milestone trigger). Used by
/// item deployment / fizzle paths.
///
/// Story 5.3: when an offensive item shifts ranks, [shuffleOnRankChange]
/// surfaces it to the bloc so the position-shuffle animation fires even
/// outside a turn-complete cycle. [cascadeProfile] propagates the item's
/// cinematic timing (e.g. Blue Shell -> "spicy") so the Eruption-pattern
/// overlays can fire on item deploys (review fix #4).
class LeaderboardRefreshed extends LeaderboardEvent {
  const LeaderboardRefreshed({
    required this.entries,
    this.shuffleOnRankChange = false,
    this.cascadeProfile = 'routine',
  });

  /// Current sorted leaderboard entries.
  final List<LeaderboardEntry> entries;

  /// When true, the bloc derives `shuffleOccurred` from any entry's
  /// `rankChanged` flag. Defaults to false to preserve the original
  /// "pure data refresh" semantics for fizzle paths.
  final bool shuffleOnRankChange;

  /// Cascade timing profile to apply on the resulting LeaderboardActive
  /// state. Defaults to "routine"; item deploys may set "spicy" etc.
  final String cascadeProfile;

  @override
  List<Object?> get props => [entries, shuffleOnRankChange, cascadeProfile];
}
