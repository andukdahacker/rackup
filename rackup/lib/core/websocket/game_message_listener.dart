import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:rackup/core/audio/sound_manager.dart';
import 'package:rackup/core/models/item.dart';
import 'package:rackup/core/protocol/actions.dart';
import 'package:rackup/core/protocol/mapper.dart';
import 'package:rackup/core/protocol/messages.dart';
import 'package:rackup/core/websocket/web_socket_cubit.dart';
import 'package:rackup/features/game/bloc/event_feed_cubit.dart';
import 'package:rackup/features/game/bloc/event_feed_state.dart';
import 'package:rackup/features/game/bloc/game_bloc.dart';
import 'package:rackup/features/game/bloc/game_event.dart';
import 'package:rackup/features/game/bloc/item_bloc.dart';
import 'package:rackup/features/game/bloc/item_deployment_events_cubit.dart';
import 'package:rackup/features/game/bloc/item_event.dart';
import 'package:rackup/features/game/bloc/leaderboard_bloc.dart';
import 'package:rackup/features/game/bloc/leaderboard_event.dart';
import 'package:rackup/features/game/bloc/leaderboard_state.dart';

/// Listens to WebSocket messages and dispatches game events to [GameBloc]
/// and [LeaderboardBloc].
///
/// Subscribes to [WebSocketCubit.messages] and routes game-related actions.
/// Created at the shell level so it receives `game.*` messages even during
/// the lobby→game navigation transition.
class GameMessageListener {
  GameMessageListener({
    required WebSocketCubit webSocketCubit,
    required GameBloc gameBloc,
    required LeaderboardBloc leaderboardBloc,
    required EventFeedCubit eventFeedCubit,
    required ItemBloc itemBloc,
    required ItemDeploymentEventsCubit itemDeploymentEventsCubit,
    required String localDeviceIdHash,
    required SoundManager soundManager,
  }) : _subscription = webSocketCubit.messages.listen((message) {
          _handleMessage(
            message,
            gameBloc,
            leaderboardBloc,
            eventFeedCubit,
            itemBloc,
            itemDeploymentEventsCubit,
            localDeviceIdHash,
            soundManager,
          );
        });

  final StreamSubscription<Message> _subscription;

  static void _handleMessage(
    Message message,
    GameBloc gameBloc,
    LeaderboardBloc leaderboardBloc,
    EventFeedCubit eventFeedCubit,
    ItemBloc itemBloc,
    ItemDeploymentEventsCubit itemDeploymentEventsCubit,
    String localDeviceIdHash,
    SoundManager soundManager,
  ) {
    try {
      switch (message.action) {
        case Actions.gameInitialized:
          final payload =
              GameInitializedPayload.fromJson(message.payload);
          final players = payload.players.map(mapToGamePlayer).toList();
          gameBloc.add(GameInitialized(
            roundCount: payload.roundCount,
            refereeDeviceIdHash: payload.refereeDeviceIdHash,
            turnOrder: payload.turnOrder,
            currentShooterDeviceIdHash:
                payload.currentShooterDeviceIdHash,
            players: players,
          ));

        case Actions.gameTurnComplete:
          final payload =
              TurnCompletePayload.fromJson(message.payload);
          final leaderboardEntries =
              payload.leaderboard.map(mapToLeaderboardEntry).toList();

          gameBloc.add(GameTurnCompleted(
            shooterHash: payload.shooterHash,
            result: payload.result,
            pointsAwarded: payload.pointsAwarded,
            newScore: payload.newScore,
            newStreak: payload.newStreak,
            currentShooterHash: payload.currentShooterHash,
            currentRound: payload.currentRound,
            isGameOver: payload.isGameOver,
            streakLabel: payload.streakLabel,
            streakMilestone: payload.streakMilestone,
            leaderboard: leaderboardEntries,
            cascadeProfile: payload.cascadeProfile,
            isTriplePoints: payload.isTriplePoints,
            punishment: payload.punishment,
            trapCardActivated: payload.trapCardActivated,
            trapCardDeployerHash: payload.trapCardDeployerHash,
          ));

          // Dispatch leaderboard update to LeaderboardBloc.
          leaderboardBloc.add(LeaderboardUpdated(
            entries: leaderboardEntries,
            shooterHash: payload.shooterHash,
            streakMilestone: payload.streakMilestone,
            cascadeProfile: payload.cascadeProfile,
          ));

          // Generate event feed items from turn result.
          _generateEventFeedItems(payload, eventFeedCubit, localDeviceIdHash);

          // Trigger punishment reveal sound when punishment is drawn.
          if (payload.punishment != null) {
            unawaited(soundManager.play(GameSound.punishmentReveal));
          }

          // Dispatch item drop if applicable.
          if (payload.itemDrop != null) {
            final item = mapToItem(payload.itemDrop!);
            if (item != null) {
              // Dispatch to ItemBloc only for the local player.
              if (payload.itemDrop!.playerId == localDeviceIdHash) {
                itemBloc.add(ItemReceived(item: item));
              }

              // Play item drop sound for all players.
              unawaited(soundManager.play(GameSound.itemDrop));
            }
          }

          // Dispatch RECORD THIS if applicable.
          if (payload.recordThis &&
              localDeviceIdHash != payload.recordThisTargetHash &&
              !payload.isGameOver) {
            gameBloc.add(RecordThisReceived(
              subtext: payload.recordThisSubtext,
              targetHash: payload.recordThisTargetHash,
            ));
          }

        case Actions.itemDeployed:
          final payload =
              ItemDeployedPayload.fromJson(message.payload);
          final leaderboardEntries =
              payload.leaderboard.map(mapToLeaderboardEntry).toList();

          // Dispatch confirmation to ItemBloc for local player.
          // Skip closed blocs (e.g., user navigated away mid-flight).
          if (payload.deployerId == localDeviceIdHash && !itemBloc.isClosed) {
            itemBloc.add(const ItemDeployConfirmed());
          }

          // Refresh leaderboard rankings for all players. Use the
          // dedicated `LeaderboardRefreshed` event so we do NOT misuse
          // shooterHash/cascadeProfile/streakMilestone fields that drive
          // turn-completion side effects (shuffle/streak sounds). Pass
          // `shuffleOnRankChange: true` so offensive items that shift
          // rankings (Score Steal / Reverse) still drive the shuffle
          // animation outside of a turn-complete cycle.
          if (leaderboardEntries.isNotEmpty && !leaderboardBloc.isClosed) {
            leaderboardBloc.add(
              LeaderboardRefreshed(
                entries: leaderboardEntries,
                shuffleOnRankChange: true,
                // Propagate the server-supplied cascade profile so item
                // deployments can trigger the Eruption-pattern overlays
                // (e.g. Blue Shell -> "spicy"). Story 5.3 review fix #4.
                cascadeProfile: payload.cascadeProfile,
              ),
            );
          }

          // Notify all clients (sound listener subscribes here).
          if (!itemDeploymentEventsCubit.isClosed) {
            itemDeploymentEventsCubit.notifyDeployed(
              itemType: payload.item,
              deployerId: payload.deployerId,
              targetId: payload.targetId,
            );
          }

          // Generate event feed entry for all players.
          if (!eventFeedCubit.isClosed) {
            _generateItemDeployedEvent(payload, eventFeedCubit);
          }

        case Actions.itemFizzled:
          final payload =
              ItemFizzledPayload.fromJson(message.payload);

          // Dispatch rejection to ItemBloc (only received by deployer).
          if (!itemBloc.isClosed) {
            itemBloc.add(ItemDeployRejected(reason: payload.reason));
          }

          // No-change leaderboard acknowledgment for visual consistency
          // (Task 5.3). The ItemFizzledPayload itself does not carry
          // leaderboard data, so we re-emit the bloc's current entries.
          final currentLbState = leaderboardBloc.state;
          if (currentLbState is LeaderboardActive &&
              !leaderboardBloc.isClosed) {
            leaderboardBloc.add(
              LeaderboardRefreshed(entries: currentLbState.entries),
            );
          }

          // Notify the audio/visual cubit. Currently a no-op for the
          // sound layer (fizzle is visual-only) but kept for parity and
          // future hooks.
          if (!itemDeploymentEventsCubit.isClosed) {
            itemDeploymentEventsCubit.notifyFizzled(
              itemType: payload.item,
              reason: payload.reason,
            );
          }

          // Event feed entry — fun fizzle moment. Skip when no item is
          // attached (e.g., a server-side validation fizzle with empty
          // item field) to avoid the "  fizzled!" UX bug.
          if (payload.item.isNotEmpty && !eventFeedCubit.isClosed) {
            final itemMeta = Item.registry[payload.item];
            final itemName = itemMeta?.displayName ?? payload.item;
            eventFeedCubit.addEvent(EventFeedItem(
              id: 'fizzle-${DateTime.now().microsecondsSinceEpoch}',
              text: '$itemName fizzled!',
              category: EventFeedCategory.itemFizzle,
              timestamp: DateTime.now(),
            ));
          }

        case Actions.gameEnded:
          // Safety net: server sends game.game_ended after game.turn_complete.
          // GameBloc may already be in GameEnded state from isGameOver flag.
          gameBloc.add(const GameEndReceived());

        default:
          break;
      }
    } on Object catch (e) {
      // Malformed game payloads are dropped with a debug log.
      assert(() {
        debugPrint('GameMessageListener: dropped malformed payload: $e');
        return true;
      }());
    }
  }

  /// Generates event feed items from a turn complete payload.
  static void _generateEventFeedItems(
    TurnCompletePayload payload,
    EventFeedCubit eventFeedCubit,
    String localDeviceIdHash,
  ) {
    final now = DateTime.now();

    // Resolve shooter display name from leaderboard.
    var shooterName = 'Player';
    for (final entry in payload.leaderboard) {
      if (entry.deviceIdHash == payload.shooterHash) {
        shooterName = entry.displayName;
        break;
      }
    }

    // 0. RECORD THIS event (before score event).
    // Exclude target player and game-over to match overlay filtering.
    if (payload.recordThis &&
        localDeviceIdHash != payload.recordThisTargetHash &&
        !payload.isGameOver) {
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'recordthis-${now.microsecondsSinceEpoch}',
        text: '\u{1F4F7} ${payload.recordThisSubtext}',
        category: EventFeedCategory.system,
        timestamp: now,
      ));
    }

    // 1. Score event (always).
    if (payload.result == 'made') {
      final ptsText = payload.isTriplePoints
          ? '+${payload.pointsAwarded} (3X)'
          : '+${payload.pointsAwarded}';
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'score-${now.microsecondsSinceEpoch}',
        text: '$shooterName scored $ptsText',
        category: EventFeedCategory.score,
        timestamp: now,
      ));
    } else {
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'score-${now.microsecondsSinceEpoch}',
        text: '$shooterName missed',
        category: EventFeedCategory.score,
        timestamp: now,
      ));
    }

    // 1b. Trap Card trigger (before punishment so the chain reads naturally
    // in the feed: trap fires → punishment text). Story 5.3 / FR36f.
    if (payload.trapCardActivated) {
      var deployerName = 'Player';
      for (final entry in payload.leaderboard) {
        if (entry.deviceIdHash == payload.trapCardDeployerHash) {
          deployerName = entry.displayName;
          break;
        }
      }
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'trap-${now.microsecondsSinceEpoch}',
        text: '$shooterName triggered $deployerName\'s Trap Card!',
        category: EventFeedCategory.item,
        timestamp: now,
      ));
    }

    // 1c. Punishment event (after missed score, before streak).
    if (payload.punishment != null) {
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'punishment-${now.microsecondsSinceEpoch}',
        text: '\u{1F3AF} $shooterName: ${payload.punishment!.text}',
        category: EventFeedCategory.punishment,
        timestamp: now,
      ));
    }

    // 2. Streak event (if milestone).
    if (payload.streakMilestone) {
      final streakText = switch (payload.streakLabel) {
        'warming_up' => '$shooterName is warming up',
        'on_fire' => '$shooterName is ON FIRE 🔥',
        'unstoppable' => '$shooterName is UNSTOPPABLE 💪',
        _ => '$shooterName is on a streak',
      };
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'streak-${now.microsecondsSinceEpoch}',
        text: streakText,
        category: EventFeedCategory.streak,
        timestamp: now,
      ));
    }

    // 3. Triple points activated (if just activated this turn).
    if (payload.triplePointsActivated) {
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'triple-${now.microsecondsSinceEpoch}',
        text: 'TRIPLE POINTS! All scores 3X',
        category: EventFeedCategory.system,
        timestamp: now,
      ));
    }

    // 4. Game over.
    if (payload.isGameOver) {
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'gameover-${now.microsecondsSinceEpoch}',
        text: 'GAME OVER',
        category: EventFeedCategory.system,
        timestamp: now,
      ));
    }

    // 5. Item drop event (if item dropped).
    if (payload.itemDrop != null) {
      // Resolve recipient name from leaderboard.
      var recipientName = 'Player';
      for (final entry in payload.leaderboard) {
        if (entry.deviceIdHash == payload.itemDrop!.playerId) {
          recipientName = entry.displayName;
          break;
        }
      }
      final itemMeta = Item.registry[payload.itemDrop!.item];
      final itemName = itemMeta?.displayName ?? payload.itemDrop!.item;
      eventFeedCubit.addEvent(EventFeedItem(
        id: 'item-${now.microsecondsSinceEpoch}',
        text: 'The pool gods smile upon $recipientName \u2014 $itemName!',
        category: EventFeedCategory.item,
        timestamp: now,
      ));
    }

    // Extension points for future event sources:
    // - Mission completions (Epic 6): EventFeedCategory.mission
  }

  /// Generates event feed entry for item deployment. When the broadcast
  /// carries an [EffectResultPayload] (Story 5.3 offensive items), produces
  /// item-specific text describing the outcome instead of the generic
  /// "deployed X on Y" message.
  static void _generateItemDeployedEvent(
    ItemDeployedPayload payload,
    EventFeedCubit eventFeedCubit,
  ) {
    final now = DateTime.now();

    var deployerName = 'Player';
    for (final entry in payload.leaderboard) {
      if (entry.deviceIdHash == payload.deployerId) {
        deployerName = entry.displayName;
        break;
      }
    }

    var targetName = 'Player';
    if (payload.targetId != null) {
      for (final entry in payload.leaderboard) {
        if (entry.deviceIdHash == payload.targetId) {
          targetName = entry.displayName;
          break;
        }
      }
    }

    final text = _eventFeedTextForDeploy(
      payload: payload,
      deployerName: deployerName,
      targetName: targetName,
    );

    eventFeedCubit.addEvent(EventFeedItem(
      id: 'deploy-${now.microsecondsSinceEpoch}',
      text: text,
      category: EventFeedCategory.item,
      timestamp: now,
    ));
  }

  /// Returns the event feed text for an item deployment. Visible for testing.
  @visibleForTesting
  static String eventFeedTextForDeployForTest({
    required ItemDeployedPayload payload,
    required String deployerName,
    required String targetName,
  }) =>
      _eventFeedTextForDeploy(
        payload: payload,
        deployerName: deployerName,
        targetName: targetName,
      );

  static String _eventFeedTextForDeploy({
    required ItemDeployedPayload payload,
    required String deployerName,
    required String targetName,
  }) {
    final effect = payload.effectResult;
    if (effect != null) {
      switch (effect.effectType) {
        case ItemTypes.blueShell:
          final delta = effect.scoreChanges[payload.targetId] ?? 0;
          return '$targetName hit by Blue Shell! '
              '${delta != 0 ? '$delta points + ' : ''}'
              'off-handed next turn';
        case ItemTypes.scoreSteal:
          final amount = effect.scoreChanges[payload.deployerId] ?? 0;
          return '$deployerName stole $amount points from $targetName!';
        case ItemTypes.streakBreaker:
          return '$targetName\'s streak broken by $deployerName!';
        case ItemTypes.reverse:
          return '$deployerName and $targetName swapped scores!';
        case ItemTypes.trapCard:
          return '$deployerName set a Trap Card... \u{1F440}';
      }
    }

    final itemMeta = Item.registry[payload.item];
    final itemName = itemMeta?.displayName ?? payload.item;
    if (payload.targetId != null) {
      return '$deployerName deployed $itemName on $targetName!';
    }
    return '$deployerName deployed $itemName!';
  }

  /// Cancels the message subscription.
  void dispose() {
    _subscription.cancel();
  }
}
