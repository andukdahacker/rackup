import 'dart:async';

import 'package:bloc_test/bloc_test.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:audioplayers/audioplayers.dart';
import 'package:rackup/core/audio/sound_manager.dart';
import 'package:rackup/core/protocol/messages.dart';
import 'package:rackup/core/websocket/game_message_listener.dart';
import 'package:rackup/core/websocket/web_socket_cubit.dart';
import 'package:rackup/core/websocket/web_socket_state.dart';
import 'package:rackup/features/game/bloc/event_feed_cubit.dart';
import 'package:rackup/features/game/bloc/event_feed_state.dart';
import 'package:rackup/features/game/bloc/game_bloc.dart';
import 'package:rackup/features/game/bloc/game_event.dart';
import 'package:rackup/features/game/bloc/game_state.dart';
import 'package:rackup/core/models/item.dart';
import 'package:rackup/features/game/bloc/item_bloc.dart';
import 'package:rackup/features/game/bloc/item_deployment_events_cubit.dart';
import 'package:rackup/features/game/bloc/item_event.dart';
import 'package:rackup/features/game/bloc/item_state.dart';
import 'package:rackup/features/game/bloc/leaderboard_bloc.dart';
import 'package:rackup/features/game/bloc/leaderboard_state.dart';

class MockWebSocketCubit extends MockCubit<WebSocketState>
    implements WebSocketCubit {
  final StreamController<Message> _messageController =
      StreamController<Message>.broadcast();

  @override
  Stream<Message> get messages => _messageController.stream;

  void emitMessage(Message message) {
    _messageController.add(message);
  }

  void disposeController() {
    _messageController.close();
  }
}

class _NoOpAudioPlayer extends AudioPlayer {
  @override
  Future<void> setPlayerMode(PlayerMode mode) async {}
  @override
  Future<void> setSource(Source source) async {}
  @override
  Future<void> seek(Duration position) async {}
  @override
  Future<void> resume() async {}
  @override
  Future<void> dispose() async {}
}

void main() {
  group('GameMessageListener', () {
    late MockWebSocketCubit mockWsCubit;
    late GameBloc gameBloc;
    late LeaderboardBloc leaderboardBloc;
    late EventFeedCubit eventFeedCubit;
    late ItemBloc itemBloc;
    late ItemDeploymentEventsCubit itemDeploymentEventsCubit;
    late SoundManager soundManager;

    setUp(() {
      mockWsCubit = MockWebSocketCubit();
      gameBloc = GameBloc();
      leaderboardBloc = LeaderboardBloc();
      eventFeedCubit = EventFeedCubit();
      itemBloc = ItemBloc(webSocketCubit: mockWsCubit);
      itemDeploymentEventsCubit = ItemDeploymentEventsCubit();
      soundManager = SoundManager(
        playerFactory: _NoOpAudioPlayer.new,
        skipGlobalConfig: true,
      );
    });

    tearDown(() {
      eventFeedCubit.close();
      itemDeploymentEventsCubit.close();
      itemBloc.close();
      leaderboardBloc.close();
      gameBloc.close();
      mockWsCubit.disposeController();
    });

    test('gameInitialized message dispatches GameInitialized event',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.initialized',
        payload: {
          'roundCount': 10,
          'refereeDeviceIdHash': 'ref-hash',
          'turnOrder': ['hash-a', 'hash-b'],
          'currentShooterDeviceIdHash': 'hash-a',
          'players': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'slot': 1,
              'score': 0,
              'streak': 0,
              'isReferee': false,
            },
            {
              'deviceIdHash': 'hash-b',
              'displayName': 'Bob',
              'slot': 2,
              'score': 0,
              'streak': 0,
              'isReferee': true,
            },
          ],
        },
      ));

      // Allow the stream event to propagate.
      await Future<void>.delayed(Duration.zero);

      expect(gameBloc.state, isA<GameActive>());
      final state = gameBloc.state as GameActive;
      expect(state.roundCount, 10);
      expect(state.refereeDeviceIdHash, 'ref-hash');
      expect(state.players.length, 2);

      listener.dispose();
    });

    test('gameTurnComplete message dispatches GameTurnCompleted event',
        () async {
      // First initialize the game.
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a', 'hash-b'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'made',
          'pointsAwarded': 3,
          'newScore': 3,
          'newStreak': 1,
          'currentShooterHash': 'hash-b',
          'currentRound': 1,
          'isGameOver': false,
          'streakLabel': '',
          'streakMilestone': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'score': 3,
              'streak': 1,
              'rank': 1,
              'rankChanged': false,
              'displayName': '',
              'streakLabel': '',
            },
            {
              'deviceIdHash': 'hash-b',
              'score': 0,
              'streak': 0,
              'rank': 2,
              'rankChanged': false,
              'displayName': '',
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'routine',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      final state = gameBloc.state as GameActive;
      expect(state.currentShooterDeviceIdHash, 'hash-b');

      // Verify leaderboard bloc was updated.
      expect(leaderboardBloc.state, isA<LeaderboardActive>());
      final lbState = leaderboardBloc.state as LeaderboardActive;
      expect(lbState.entries.length, 2);
      expect(lbState.entries.first.deviceIdHash, 'hash-a');

      listener.dispose();
    });

    test(
        'gameTurnComplete with streak milestone dispatches correct data',
        () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a', 'hash-b'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'made',
          'pointsAwarded': 4,
          'newScore': 7,
          'newStreak': 2,
          'currentShooterHash': 'hash-b',
          'currentRound': 1,
          'isGameOver': false,
          'streakLabel': 'warming_up',
          'streakMilestone': true,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'score': 7,
              'streak': 2,
              'rank': 1,
              'rankChanged': false,
              'displayName': '',
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'streak_milestone',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      final lbState = leaderboardBloc.state as LeaderboardActive;
      expect(lbState.entries.first.streak, 2);

      listener.dispose();
    });

    test('malformed gameTurnComplete payload is dropped gracefully',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      // Send malformed payload.
      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {'invalid': true},
      ));

      await Future<void>.delayed(Duration.zero);

      // State should still be initial (not crash).
      expect(gameBloc.state, isA<GameInitial>());

      listener.dispose();
    });

    test('gameTurnComplete generates score event feed item for made shot',
        () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'made',
          'pointsAwarded': 3,
          'newScore': 3,
          'newStreak': 1,
          'currentShooterHash': 'hash-a',
          'currentRound': 1,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 3,
              'streak': 1,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'routine',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      expect(eventFeedCubit.state.events, hasLength(1));
      expect(eventFeedCubit.state.events.first.text, contains('Alice scored'));
      expect(eventFeedCubit.state.events.first.category,
          EventFeedCategory.score);

      listener.dispose();
    });

    test('gameTurnComplete generates missed event for missed shot', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 1,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Bob',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'routine',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      expect(eventFeedCubit.state.events.first.text, 'Bob missed');

      listener.dispose();
    });

    test('gameTurnComplete generates streak event on milestone', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'made',
          'pointsAwarded': 4,
          'newScore': 7,
          'newStreak': 3,
          'currentShooterHash': 'hash-a',
          'currentRound': 1,
          'isGameOver': false,
          'streakLabel': 'on_fire',
          'streakMilestone': true,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 7,
              'streak': 3,
              'rank': 1,
              'streakLabel': 'on_fire',
            },
          ],
          'cascadeProfile': 'streak_milestone',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Should have score + streak events.
      expect(eventFeedCubit.state.events.length, 2);
      final streakEvent = eventFeedCubit.state.events.first;
      expect(streakEvent.text, contains('ON FIRE'));
      expect(streakEvent.category, EventFeedCategory.streak);

      listener.dispose();
    });

    test('gameTurnComplete generates game over event', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'made',
          'pointsAwarded': 3,
          'newScore': 30,
          'newStreak': 1,
          'currentShooterHash': 'hash-a',
          'currentRound': 10,
          'isGameOver': true,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 30,
              'streak': 1,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'routine',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Should have score + game over events.
      expect(eventFeedCubit.state.events.length, 2);
      final gameOverEvent = eventFeedCubit.state.events.first;
      expect(gameOverEvent.text, 'GAME OVER');
      expect(gameOverEvent.category, EventFeedCategory.system);

      listener.dispose();
    });

    test('game.game_ended dispatches GameEndReceived', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(const Message(
        action: 'game.game_ended',
        payload: {'gameOver': true},
      ));

      await Future<void>.delayed(Duration.zero);

      // GameEndReceived should transition GameActive to GameEnded.
      expect(gameBloc.state, isA<GameEnded>());

      listener.dispose();
    });

    test('recordThis dispatches RecordThisReceived when not target', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 3,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'record_this',
          'recordThis': true,
          'recordThisSubtext': "Alice's streak just got broken!",
          'recordThisTargetHash': 'hash-a',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      final state = gameBloc.state as GameActive;
      expect(state.showRecordThis, isTrue);
      expect(state.recordThisSubtext, "Alice's streak just got broken!");

      listener.dispose();
    });

    test('recordThis NOT dispatched when local device is target', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'hash-a', // matches target
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 3,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'record_this',
          'recordThis': true,
          'recordThisSubtext': "Alice's streak just got broken!",
          'recordThisTargetHash': 'hash-a',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      final state = gameBloc.state as GameActive;
      expect(state.showRecordThis, isFalse);

      listener.dispose();
    });

    test('recordThis NOT dispatched when isGameOver is true', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 10,
          'isGameOver': true,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'record_this',
          'recordThis': true,
          'recordThisSubtext': "Alice's streak just got broken!",
          'recordThisTargetHash': 'hash-a',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Should be GameEnded, not showing record this.
      expect(gameBloc.state, isA<GameEnded>());

      listener.dispose();
    });

    test('recordThis event feed excluded for target player', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'hash-a', // matches target
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 3,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'record_this',
          'recordThis': true,
          'recordThisSubtext': "Alice's streak just got broken!",
          'recordThisTargetHash': 'hash-a',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Only score event — no recordThis event for target player.
      expect(eventFeedCubit.state.events.length, 1);
      expect(eventFeedCubit.state.events.first.text, 'Alice missed');

      listener.dispose();
    });

    test('recordThis event feed excluded when isGameOver', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 10,
          'isGameOver': true,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'record_this',
          'recordThis': true,
          'recordThisSubtext': "Alice's streak just got broken!",
          'recordThisTargetHash': 'hash-a',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Score event + game over event — no recordThis event.
      expect(eventFeedCubit.state.events.length, 2);
      final texts = eventFeedCubit.state.events.map((e) => e.text).toList();
      expect(texts, isNot(contains(contains('streak just got broken'))));

      listener.dispose();
    });

    test('recordThis adds event feed entry', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 3,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'record_this',
          'recordThis': true,
          'recordThisSubtext': "Alice's streak just got broken!",
          'recordThisTargetHash': 'hash-a',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Should have recordThis event + score event (newest first).
      expect(eventFeedCubit.state.events.length, 2);
      // Score event is newest (added last) → index 0.
      // RecordThis event is older → index 1.
      final recordEvent = eventFeedCubit.state.events[1];
      expect(recordEvent.text, contains("Alice's streak just got broken!"));
      expect(recordEvent.category, EventFeedCategory.system);

      listener.dispose();
    });

    test('punishment in turn_complete generates punishment event feed item',
        () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-a',
          'currentRound': 1,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'streak_milestone',
          'punishment': {
            'text': 'Speak in an accent',
            'tier': 'MILD',
          },
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Should have score event + punishment event (newest first).
      expect(eventFeedCubit.state.events.length, 2);
      // Punishment event is added after score → newest = index 0.
      final punishmentEvent = eventFeedCubit.state.events[0];
      expect(punishmentEvent.text, contains('Speak in an accent'));
      expect(punishmentEvent.text, contains('Alice'));
      expect(
          punishmentEvent.category, EventFeedCategory.punishment);

      listener.dispose();
    });

    test('no punishment event when punishment is null', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'made',
          'pointsAwarded': 3,
          'newScore': 3,
          'newStreak': 1,
          'currentShooterHash': 'hash-a',
          'currentRound': 1,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 3,
              'streak': 1,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'routine',
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Only score event, no punishment.
      expect(eventFeedCubit.state.events.length, 1);
      expect(eventFeedCubit.state.events.first.category,
          EventFeedCategory.score);

      listener.dispose();
    });

    test('PunishmentPayload deserializes from JSON', () {
      final json = {
        'shooterHash': 'hash-a',
        'result': 'missed',
        'pointsAwarded': 0,
        'newScore': 0,
        'newStreak': 0,
        'currentShooterHash': 'hash-a',
        'currentRound': 1,
        'isGameOver': false,
        'punishment': {
          'text': 'Do 5 jumping jacks',
          'tier': 'MILD',
        },
      };
      final payload = TurnCompletePayload.fromJson(json);
      expect(payload.punishment, isNotNull);
      expect(payload.punishment!.text, 'Do 5 jumping jacks');
      expect(payload.punishment!.tier, 'MILD');
    });

    test('PunishmentPayload is null when absent from JSON', () {
      final json = {
        'shooterHash': 'hash-a',
        'result': 'made',
        'pointsAwarded': 3,
        'newScore': 3,
        'newStreak': 1,
        'currentShooterHash': 'hash-a',
        'currentRound': 1,
        'isGameOver': false,
      };
      final payload = TurnCompletePayload.fromJson(json);
      expect(payload.punishment, isNull);
    });

    test('itemDrop dispatches ItemReceived to ItemBloc for matching player',
        () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'hash-a',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-b',
          'currentRound': 2,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'item_punishment',
          'itemDrop': {
            'item': 'shield',
            'playerId': 'hash-a',
          },
        },
      ));

      await Future<void>.delayed(Duration.zero);

      expect(itemBloc.state, isA<ItemHeld>());
      final held = itemBloc.state as ItemHeld;
      expect(held.item.type, 'shield');

      listener.dispose();
    });

    test('itemDrop does NOT dispatch ItemReceived for non-matching player',
        () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'hash-b', // different player
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-b',
          'currentRound': 2,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'item_punishment',
          'itemDrop': {
            'item': 'shield',
            'playerId': 'hash-a',
          },
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // ItemBloc should remain in ItemEmpty state.
      expect(itemBloc.state, isA<ItemEmpty>());

      listener.dispose();
    });

    test('itemDrop creates event feed entry for all players', () async {
      gameBloc.add(const GameInitialized(
        roundCount: 10,
        refereeDeviceIdHash: 'ref-hash',
        turnOrder: ['hash-a'],
        currentShooterDeviceIdHash: 'hash-a',
        players: [],
      ));
      await Future<void>.delayed(Duration.zero);

      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'hash-b', // different player
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'hash-a',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 0,
          'newStreak': 0,
          'currentShooterHash': 'hash-b',
          'currentRound': 2,
          'isGameOver': false,
          'leaderboard': [
            {
              'deviceIdHash': 'hash-a',
              'displayName': 'Alice',
              'score': 0,
              'streak': 0,
              'rank': 1,
              'streakLabel': '',
            },
          ],
          'cascadeProfile': 'item_punishment',
          'itemDrop': {
            'item': 'shield',
            'playerId': 'hash-a',
          },
        },
      ));

      await Future<void>.delayed(Duration.zero);

      // Should have score event + item event.
      final itemEvents = eventFeedCubit.state.events
          .where((e) => e.category == EventFeedCategory.item)
          .toList();
      expect(itemEvents, hasLength(1));
      expect(itemEvents.first.text, contains('pool gods'));
      expect(itemEvents.first.text, contains('Alice'));
      expect(itemEvents.first.text, contains('Shield'));

      listener.dispose();
    });

    test('ItemDropPayload deserializes from JSON', () {
      final json = {
        'shooterHash': 'hash-a',
        'result': 'missed',
        'pointsAwarded': 0,
        'newScore': 0,
        'newStreak': 0,
        'currentShooterHash': 'hash-b',
        'currentRound': 2,
        'isGameOver': false,
        'itemDrop': {
          'item': 'blue_shell',
          'playerId': 'hash-a',
        },
      };
      final payload = TurnCompletePayload.fromJson(json);
      expect(payload.itemDrop, isNotNull);
      expect(payload.itemDrop!.item, 'blue_shell');
      expect(payload.itemDrop!.playerId, 'hash-a');
    });

    test('ItemDropPayload is null when absent from JSON', () {
      final json = {
        'shooterHash': 'hash-a',
        'result': 'made',
        'pointsAwarded': 3,
        'newScore': 3,
        'newStreak': 1,
        'currentShooterHash': 'hash-a',
        'currentRound': 1,
        'isGameOver': false,
      };
      final payload = TurnCompletePayload.fromJson(json);
      expect(payload.itemDrop, isNull);
    });

    test('item.deployed dispatches ItemDeployConfirmed for local player',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      // Put itemBloc in deploying state first.
      itemBloc.add(ItemReceived(
        item: Item.registry['shield']!,
      ));
      await Future<void>.delayed(Duration.zero);
      itemBloc.add(const DeployItem());
      await Future<void>.delayed(Duration.zero);

      mockWsCubit.emitMessage(Message(
        action: 'item.deployed',
        payload: {
          'item': 'shield',
          'deployerId': 'local-hash',
          'leaderboard': [
            {
              'deviceIdHash': 'local-hash',
              'displayName': 'Me',
              'score': 10,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
            },
          ],
        },
      ));
      await Future<void>.delayed(Duration.zero);

      expect(itemBloc.state, isA<ItemEmpty>());
      listener.dispose();
    });

    test('item.deployed dispatches LeaderboardUpdated', () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'other-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'item.deployed',
        payload: {
          'item': 'shield',
          'deployerId': 'deployer-hash',
          'leaderboard': [
            {
              'deviceIdHash': 'p1',
              'displayName': 'Alice',
              'score': 10,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
            },
          ],
        },
      ));
      await Future<void>.delayed(Duration.zero);

      expect(leaderboardBloc.state, isA<LeaderboardActive>());
      listener.dispose();
    });

    test('item.deployed creates event feed entry', () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'other-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'item.deployed',
        payload: {
          'item': 'blue_shell',
          'deployerId': 'deployer-hash',
          'targetId': 'target-hash',
          'leaderboard': [
            {
              'deviceIdHash': 'deployer-hash',
              'displayName': 'Alice',
              'score': 10,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
            },
            {
              'deviceIdHash': 'target-hash',
              'displayName': 'Bob',
              'score': 5,
              'streak': 0,
              'streakLabel': '',
              'rank': 2,
            },
          ],
        },
      ));
      await Future<void>.delayed(Duration.zero);

      expect(eventFeedCubit.state.events, isNotEmpty);
      final event = eventFeedCubit.state.events.first;
      expect(event.text, contains('Alice'));
      expect(event.text, contains('Blue Shell'));
      expect(event.text, contains('Bob'));
      listener.dispose();
    });

    test('item.fizzled dispatches ItemDeployRejected', () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      // Put itemBloc in deploying state.
      itemBloc.add(ItemReceived(
        item: Item.registry['shield']!,
      ));
      await Future<void>.delayed(Duration.zero);
      itemBloc.add(const DeployItem());
      await Future<void>.delayed(Duration.zero);

      mockWsCubit.emitMessage(Message(
        action: 'item.fizzled',
        payload: {
          'item': 'shield',
          'reason': 'ITEM_CONSUMED',
        },
      ));
      await Future<void>.delayed(Duration.zero);

      expect(itemBloc.state, isA<ItemFizzled>());
      listener.dispose();
    });

    test('item.fizzled creates event feed entry', () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'item.fizzled',
        payload: {
          'item': 'shield',
          'reason': 'ITEM_CONSUMED',
        },
      ));
      await Future<void>.delayed(Duration.zero);

      expect(eventFeedCubit.state.events, isNotEmpty);
      final event = eventFeedCubit.state.events.first;
      expect(event.text, contains('Shield'));
      expect(event.text, contains('fizzled'));
      listener.dispose();
    });

    // --- Story 5.3: Offensive Item Effects ---

    test('item.deployed Blue Shell event feed text describes effect',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'other-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'item.deployed',
        payload: {
          'item': 'blue_shell',
          'deployerId': 'deployer-hash',
          'targetId': 'target-hash',
          'leaderboard': [
            {
              'deviceIdHash': 'deployer-hash',
              'displayName': 'Alice',
              'score': 10,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
            },
            {
              'deviceIdHash': 'target-hash',
              'displayName': 'Bob',
              'score': 7,
              'streak': 0,
              'streakLabel': '',
              'rank': 2,
              'activeEffects': ['off_handed'],
            },
          ],
          'effectResult': {
            'effectType': 'blue_shell',
            'scoreChanges': {'target-hash': -3},
            'statusEffects': {
              'target-hash': ['off_handed'],
            },
          },
        },
      ));
      await Future<void>.delayed(Duration.zero);

      expect(eventFeedCubit.state.events, isNotEmpty);
      final event = eventFeedCubit.state.events.first;
      expect(event.text, contains('Bob'));
      expect(event.text, contains('Blue Shell'));
      expect(event.text, contains('off-handed'));
      listener.dispose();
    });

    test('item.deployed Score Steal event feed text describes amount',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'other-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'item.deployed',
        payload: {
          'item': 'score_steal',
          'deployerId': 'deployer-hash',
          'targetId': 'target-hash',
          'leaderboard': [
            {
              'deviceIdHash': 'deployer-hash',
              'displayName': 'Alice',
              'score': 9,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
            },
            {
              'deviceIdHash': 'target-hash',
              'displayName': 'Bob',
              'score': 7,
              'streak': 0,
              'streakLabel': '',
              'rank': 2,
            },
          ],
          'effectResult': {
            'effectType': 'score_steal',
            'scoreChanges': {
              'deployer-hash': 5,
              'target-hash': -5,
            },
          },
        },
      ));
      await Future<void>.delayed(Duration.zero);

      final event = eventFeedCubit.state.events.first;
      expect(event.text, contains('Alice'));
      expect(event.text, contains('5'));
      expect(event.text, contains('Bob'));
      listener.dispose();
    });

    test('item.deployed updates leaderboard entries with active effects',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'other-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'item.deployed',
        payload: {
          'item': 'blue_shell',
          'deployerId': 'deployer-hash',
          'targetId': 'target-hash',
          'leaderboard': [
            {
              'deviceIdHash': 'target-hash',
              'displayName': 'Bob',
              'score': 7,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
              'activeEffects': ['off_handed'],
            },
          ],
        },
      ));
      await Future<void>.delayed(Duration.zero);

      final state = leaderboardBloc.state;
      expect(state, isA<LeaderboardActive>());
      final active = state as LeaderboardActive;
      expect(active.entries.first.activeEffects, contains('off_handed'));
      listener.dispose();
    });

    test('turn_complete with trapCardActivated emits trap event feed entry',
        () async {
      final listener = GameMessageListener(
        webSocketCubit: mockWsCubit,
        gameBloc: gameBloc,
        leaderboardBloc: leaderboardBloc,
        eventFeedCubit: eventFeedCubit,
        itemBloc: itemBloc,
        itemDeploymentEventsCubit: itemDeploymentEventsCubit,
        localDeviceIdHash: 'local-hash',
        soundManager: soundManager,
      );

      mockWsCubit.emitMessage(Message(
        action: 'game.turn_complete',
        payload: {
          'shooterHash': 'victim-hash',
          'result': 'missed',
          'pointsAwarded': 0,
          'newScore': 4,
          'newStreak': 0,
          'currentShooterHash': 'next-hash',
          'currentRound': 3,
          'isGameOver': false,
          'streakLabel': '',
          'streakMilestone': false,
          'leaderboard': [
            {
              'deviceIdHash': 'victim-hash',
              'displayName': 'Victim',
              'score': 4,
              'streak': 0,
              'streakLabel': '',
              'rank': 2,
            },
            {
              'deviceIdHash': 'deployer-hash',
              'displayName': 'Trapper',
              'score': 9,
              'streak': 0,
              'streakLabel': '',
              'rank': 1,
            },
          ],
          'cascadeProfile': 'spicy',
          'isTriplePoints': false,
          'punishment': {
            'text': 'Sing happy birthday to a stranger',
            'tier': 'spicy',
          },
          'trapCardActivated': true,
          'trapCardDeployerHash': 'deployer-hash',
        },
      ));
      await Future<void>.delayed(Duration.zero);

      // Two events expected: trap trigger + punishment text.
      final texts = eventFeedCubit.state.events.map((e) => e.text).toList();
      final trapText = texts.firstWhere(
        (t) => t.contains('Trap Card'),
        orElse: () => '',
      );
      expect(trapText, isNot(isEmpty));
      expect(trapText, contains('Victim'));
      expect(trapText, contains('Trapper'));
      listener.dispose();
    });

    test('eventFeedTextForDeploy maps each offensive item type', () {
      final blueShell = ItemDeployedPayload(
        item: 'blue_shell',
        deployerId: 'd',
        targetId: 't',
        effectResult: const EffectResultPayload(
          effectType: 'blue_shell',
          scoreChanges: {'t': -3},
        ),
      );
      expect(
        GameMessageListener.eventFeedTextForDeployForTest(
          payload: blueShell,
          deployerName: 'D',
          targetName: 'T',
        ),
        contains('Blue Shell'),
      );

      final streakBreaker = ItemDeployedPayload(
        item: 'streak_breaker',
        deployerId: 'd',
        targetId: 't',
        effectResult: const EffectResultPayload(effectType: 'streak_breaker'),
      );
      expect(
        GameMessageListener.eventFeedTextForDeployForTest(
          payload: streakBreaker,
          deployerName: 'D',
          targetName: 'T',
        ),
        contains('streak'),
      );

      final reverse = ItemDeployedPayload(
        item: 'reverse',
        deployerId: 'd',
        targetId: 't',
        effectResult: const EffectResultPayload(effectType: 'reverse'),
      );
      expect(
        GameMessageListener.eventFeedTextForDeployForTest(
          payload: reverse,
          deployerName: 'D',
          targetName: 'T',
        ),
        contains('swapped'),
      );

      final trap = ItemDeployedPayload(
        item: 'trap_card',
        deployerId: 'd',
        effectResult: const EffectResultPayload(effectType: 'trap_card'),
      );
      expect(
        GameMessageListener.eventFeedTextForDeployForTest(
          payload: trap,
          deployerName: 'D',
          targetName: '',
        ),
        contains('Trap Card'),
      );
    });

    test(
        'EffectResultPayload round-trips through ItemDeployedPayload JSON',
        () {
      final json = {
        'item': 'blue_shell',
        'deployerId': 'd',
        'targetId': 't',
        'leaderboard': <Map<String, dynamic>>[],
        'effectResult': {
          'effectType': 'blue_shell',
          'scoreChanges': {'t': -3},
          'statusEffects': {
            't': ['off_handed'],
          },
        },
      };
      final decoded = ItemDeployedPayload.fromJson(json);
      expect(decoded.effectResult, isNotNull);
      expect(decoded.effectResult!.effectType, 'blue_shell');
      expect(decoded.effectResult!.scoreChanges['t'], -3);
      expect(decoded.effectResult!.statusEffects['t']!.first, 'off_handed');
    });
  });
}
