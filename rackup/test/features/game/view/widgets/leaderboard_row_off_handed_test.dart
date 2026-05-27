import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:rackup/features/game/bloc/game_event.dart';
import 'package:rackup/features/game/view/widgets/leaderboard_row.dart';

import '../../../../helpers/helpers.dart';

void main() {
  group('LeaderboardRow off-handed indicator (Story 5.3)', () {
    LeaderboardEntry entry({List<String> activeEffects = const []}) {
      return LeaderboardEntry(
        deviceIdHash: 'p1',
        displayName: 'Bob',
        score: 7,
        streak: 0,
        streakLabel: '',
        rank: 1,
        activeEffects: activeEffects,
      );
    }

    testWidgets('renders off-handed icon when entry has off_handed effect',
        (tester) async {
      await tester.pumpApp(
        Scaffold(
          body: LeaderboardRow(
            entry: entry(activeEffects: const ['off_handed']),
            players: const [],
            isSelf: false,
            isShooter: false,
            isLeader: false,
            isMilestone: false,
            scoreDelta: 0,
            rankImproved: null,
            rankChanged: false,
          ),
        ),
      );

      expect(find.byIcon(Icons.back_hand), findsOneWidget);
      expect(
        find.bySemanticsLabel('Off-handed'),
        findsOneWidget,
      );
    });

    testWidgets('does NOT render off-handed icon when no active effect',
        (tester) async {
      await tester.pumpApp(
        Scaffold(
          body: LeaderboardRow(
            entry: entry(),
            players: const [],
            isSelf: false,
            isShooter: false,
            isLeader: false,
            isMilestone: false,
            scoreDelta: 0,
            rankImproved: null,
            rankChanged: false,
          ),
        ),
      );

      expect(find.byIcon(Icons.back_hand), findsNothing);
    });
  });
}
