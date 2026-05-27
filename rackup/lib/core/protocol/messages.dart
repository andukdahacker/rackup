// SYNC WITH: rackup-server/internal/protocol/messages.go
import 'dart:convert';

/// Wire format for all WebSocket communication.
/// All messages use: {"action": "namespace.verb_noun", "payload": {...}}
class Message {
  /// Creates a [Message].
  const Message({required this.action, required this.payload});

  /// Creates a [Message] from a JSON map.
  factory Message.fromJson(Map<String, dynamic> json) {
    return Message(
      action: json['action'] as String,
      payload: json['payload'] as Map<String, dynamic>,
    );
  }

  /// Creates a [Message] from a raw JSON string.
  factory Message.fromRawJson(String raw) {
    final json = jsonDecode(raw) as Map<String, dynamic>;
    return Message.fromJson(json);
  }

  /// The action identifier (e.g., "lobby.player_joined").
  final String action;

  /// The payload data.
  final Map<String, dynamic> payload;

  /// Converts to JSON map.
  Map<String, dynamic> toJson() => {'action': action, 'payload': payload};

  /// Converts to raw JSON string.
  String toRawJson() => jsonEncode(toJson());
}

/// Response from POST /rooms — room creation.
class CreateRoomResponse {
  /// Creates a [CreateRoomResponse].
  const CreateRoomResponse({required this.roomCode, required this.jwt});

  /// Creates from JSON map.
  factory CreateRoomResponse.fromJson(Map<String, dynamic> json) {
    final roomCode = json['roomCode'];
    final jwt = json['jwt'];
    if (roomCode is! String || jwt is! String) {
      throw const FormatException(
        'Invalid CreateRoomResponse: missing roomCode or jwt',
      );
    }
    return CreateRoomResponse(roomCode: roomCode, jwt: jwt);
  }

  /// The 4-character room code.
  final String roomCode;

  /// The JWT for WebSocket authentication.
  final String jwt;
}

/// Response from POST /rooms/:code/join — room joining.
/// SYNC WITH: rackup-server/internal/handler/http.go (joinRoomResponse)
class JoinRoomResponse {
  /// Creates a [JoinRoomResponse].
  const JoinRoomResponse({required this.jwt});

  /// Creates from JSON map.
  factory JoinRoomResponse.fromJson(Map<String, dynamic> json) {
    final jwt = json['jwt'];
    if (jwt is! String) {
      throw const FormatException('Invalid JoinRoomResponse: missing jwt');
    }
    return JoinRoomResponse(jwt: jwt);
  }

  /// The JWT for WebSocket authentication.
  final String jwt;
}

/// Wire payload for a single player in lobby messages.
class LobbyPlayerPayload {
  /// Creates a [LobbyPlayerPayload].
  const LobbyPlayerPayload({
    required this.displayName,
    required this.deviceIdHash,
    required this.slot,
    required this.isHost,
    required this.status,
  });

  /// Creates from JSON map.
  factory LobbyPlayerPayload.fromJson(Map<String, dynamic> json) {
    return LobbyPlayerPayload(
      displayName: json['displayName'] as String,
      deviceIdHash: json['deviceIdHash'] as String,
      slot: json['slot'] as int,
      isHost: json['isHost'] as bool,
      status: json['status'] as String,
    );
  }

  /// The player's display name.
  final String displayName;

  /// SHA-256 hash of the player's device ID.
  final String deviceIdHash;

  /// 1-based slot index (1–8).
  final int slot;

  /// Whether this player is the host.
  final bool isHost;

  /// Status string (e.g., "joining", "writing", "ready").
  final String status;
}

/// Wire payload for lobby.room_state — full room snapshot.
class LobbyRoomStatePayload {
  /// Creates a [LobbyRoomStatePayload].
  const LobbyRoomStatePayload({
    required this.roomCode,
    required this.hostDeviceIdHash,
    required this.players,
    this.allReadyOrTimedOut = false,
  });

  /// Creates from JSON map.
  factory LobbyRoomStatePayload.fromJson(Map<String, dynamic> json) {
    final playersList = (json['players'] as List<dynamic>)
        .map(
          (e) => LobbyPlayerPayload.fromJson(e as Map<String, dynamic>),
        )
        .toList();
    return LobbyRoomStatePayload(
      roomCode: json['roomCode'] as String,
      hostDeviceIdHash: json['hostDeviceIdHash'] as String,
      players: playersList,
      allReadyOrTimedOut: json['allReadyOrTimedOut'] as bool? ?? false,
    );
  }

  /// The room code.
  final String roomCode;

  /// The host's device ID hash.
  final String hostDeviceIdHash;

  /// All players currently in the room.
  final List<LobbyPlayerPayload> players;

  /// Whether all punishments are submitted or the timeout has elapsed.
  final bool allReadyOrTimedOut;
}

/// Wire payload for client→server punishment submission.
class PunishmentSubmitPayload {
  /// Creates a [PunishmentSubmitPayload].
  const PunishmentSubmitPayload({required this.text});

  /// Creates from JSON map.
  factory PunishmentSubmitPayload.fromJson(Map<String, dynamic> json) {
    return PunishmentSubmitPayload(text: json['text'] as String);
  }

  /// The punishment text.
  final String text;

  /// Converts to JSON map.
  Map<String, dynamic> toJson() => {'text': text};
}

/// Wire payload for server→client player status change broadcast.
class PlayerStatusChangedPayload {
  /// Creates a [PlayerStatusChangedPayload].
  const PlayerStatusChangedPayload({
    required this.deviceIdHash,
    required this.status,
  });

  /// Creates from JSON map.
  factory PlayerStatusChangedPayload.fromJson(Map<String, dynamic> json) {
    return PlayerStatusChangedPayload(
      deviceIdHash: json['deviceIdHash'] as String,
      status: json['status'] as String,
    );
  }

  /// SHA-256 hash of the player's device ID.
  final String deviceIdHash;

  /// Status string (e.g., "writing", "ready").
  final String status;

  /// Converts to JSON map.
  Map<String, dynamic> toJson() => {
        'deviceIdHash': deviceIdHash,
        'status': status,
      };
}

/// Wire payload for client→server game start request.
class StartGamePayload {
  /// Creates a [StartGamePayload].
  const StartGamePayload({required this.roundCount});

  /// The number of rounds (5, 10, or 15).
  final int roundCount;

  /// Converts to JSON map.
  Map<String, dynamic> toJson() => {'roundCount': roundCount};
}

/// Wire payload for server→client game started broadcast.
class GameStartedPayload {
  /// Creates a [GameStartedPayload].
  const GameStartedPayload({required this.roundCount});

  /// Creates from JSON map.
  factory GameStartedPayload.fromJson(Map<String, dynamic> json) {
    return GameStartedPayload(
      roundCount: (json['roundCount'] as num?)?.toInt() ?? 10,
    );
  }

  /// The number of rounds.
  final int roundCount;
}

/// Wire payload for a single player in game initialization messages.
class GamePlayerPayload {
  /// Creates a [GamePlayerPayload].
  const GamePlayerPayload({
    required this.deviceIdHash,
    required this.displayName,
    required this.slot,
    required this.score,
    required this.streak,
    required this.isReferee,
  });

  /// Creates from JSON map.
  factory GamePlayerPayload.fromJson(Map<String, dynamic> json) {
    return GamePlayerPayload(
      deviceIdHash: json['deviceIdHash'] as String,
      displayName: json['displayName'] as String,
      slot: json['slot'] as int,
      score: json['score'] as int,
      streak: json['streak'] as int,
      isReferee: json['isReferee'] as bool,
    );
  }

  /// SHA-256 hash of the player's device ID.
  final String deviceIdHash;

  /// The player's display name.
  final String displayName;

  /// 1-based slot index (1–8).
  final int slot;

  /// The player's current score.
  final int score;

  /// The player's current streak.
  final int streak;

  /// Whether this player is the referee.
  final bool isReferee;
}

/// Wire payload for server→client game.initialized broadcast.
class GameInitializedPayload {
  /// Creates a [GameInitializedPayload].
  const GameInitializedPayload({
    required this.roundCount,
    required this.refereeDeviceIdHash,
    required this.turnOrder,
    required this.currentShooterDeviceIdHash,
    required this.players,
  });

  /// Creates from JSON map.
  factory GameInitializedPayload.fromJson(Map<String, dynamic> json) {
    final playersList = (json['players'] as List<dynamic>)
        .map((e) => GamePlayerPayload.fromJson(e as Map<String, dynamic>))
        .toList();
    return GameInitializedPayload(
      roundCount: json['roundCount'] as int,
      refereeDeviceIdHash: json['refereeDeviceIdHash'] as String,
      turnOrder:
          (json['turnOrder'] as List<dynamic>).cast<String>(),
      currentShooterDeviceIdHash:
          json['currentShooterDeviceIdHash'] as String,
      players: playersList,
    );
  }

  /// The number of rounds.
  final int roundCount;

  /// The referee's device ID hash.
  final String refereeDeviceIdHash;

  /// Device ID hashes in play order.
  final List<String> turnOrder;

  /// The current shooter's device ID hash.
  final String currentShooterDeviceIdHash;

  /// All players with their game state.
  final List<GamePlayerPayload> players;
}

/// Wire payload for client→server referee.confirm_shot.
/// SYNC WITH: rackup-server/internal/protocol/messages.go (ConfirmShotPayload)
class ConfirmShotPayload {
  /// Creates a [ConfirmShotPayload].
  const ConfirmShotPayload({required this.result});

  /// The shot result: "made" or "missed".
  final String result;

  /// Converts to JSON map.
  Map<String, dynamic> toJson() => {'result': result};
}

/// Nested item drop payload in turn_complete.
/// Null when no item dropped.
/// SYNC WITH: rackup-server/internal/protocol/messages.go (ItemDropPayload)
class ItemDropPayload {
  /// Creates an [ItemDropPayload].
  const ItemDropPayload({required this.item, required this.playerId});

  /// Creates from JSON map.
  factory ItemDropPayload.fromJson(Map<String, dynamic> json) {
    return ItemDropPayload(
      item: json['item'] as String,
      playerId: json['playerId'] as String,
    );
  }

  /// The item type key (e.g., "blue_shell").
  final String item;

  /// Device ID hash of the player who received the item.
  final String playerId;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ItemDropPayload &&
          item == other.item &&
          playerId == other.playerId;

  @override
  int get hashCode => Object.hash(item, playerId);
}

/// Nested punishment payload in turn_complete.
/// Null when no punishment is drawn (on MADE shots).
/// SYNC WITH: rackup-server/internal/protocol/messages.go (PunishmentPayload)
class PunishmentPayload {
  /// Creates a [PunishmentPayload].
  const PunishmentPayload({required this.text, required this.tier});

  /// Creates from JSON map.
  factory PunishmentPayload.fromJson(Map<String, dynamic> json) {
    return PunishmentPayload(
      text: json['text'] as String,
      tier: json['tier'] as String,
    );
  }

  /// The punishment text.
  final String text;

  /// The punishment tier: "mild", "medium", "spicy", "custom".
  final String tier;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is PunishmentPayload && text == other.text && tier == other.tier;

  @override
  int get hashCode => Object.hash(text, tier);
}

/// Wire payload for server→client game.turn_complete.
/// SYNC WITH: rackup-server/internal/protocol/messages.go (TurnCompletePayload)
class TurnCompletePayload {
  /// Creates a [TurnCompletePayload].
  const TurnCompletePayload({
    required this.shooterHash,
    required this.result,
    required this.pointsAwarded,
    required this.newScore,
    required this.newStreak,
    required this.currentShooterHash,
    required this.currentRound,
    required this.isGameOver,
    this.streakLabel = '',
    this.streakMilestone = false,
    this.leaderboard = const [],
    this.cascadeProfile = 'routine',
    this.isTriplePoints = false,
    this.triplePointsActivated = false,
    this.punishment,
    this.itemDrop,
    this.recordThis = false,
    this.recordThisSubtext = '',
    this.recordThisTargetHash = '',
    this.trapCardActivated = false,
    this.trapCardDeployerHash = '',
  });

  /// Creates from JSON map.
  factory TurnCompletePayload.fromJson(Map<String, dynamic> json) {
    final leaderboardList = (json['leaderboard'] as List<dynamic>?)
            ?.map(
              (e) =>
                  LeaderboardEntryPayload.fromJson(e as Map<String, dynamic>),
            )
            .toList() ??
        const [];
    final punishmentJson = json['punishment'] as Map<String, dynamic>?;
    final itemDropJson = json['itemDrop'] as Map<String, dynamic>?;
    return TurnCompletePayload(
      shooterHash: json['shooterHash'] as String,
      result: json['result'] as String,
      pointsAwarded: json['pointsAwarded'] as int,
      newScore: json['newScore'] as int,
      newStreak: json['newStreak'] as int,
      currentShooterHash: json['currentShooterHash'] as String,
      currentRound: json['currentRound'] as int,
      isGameOver: json['isGameOver'] as bool,
      streakLabel: json['streakLabel'] as String? ?? '',
      streakMilestone: json['streakMilestone'] as bool? ?? false,
      leaderboard: leaderboardList,
      cascadeProfile: json['cascadeProfile'] as String? ?? 'routine',
      isTriplePoints: json['isTriplePoints'] as bool? ?? false,
      triplePointsActivated: json['triplePointsActivated'] as bool? ?? false,
      punishment: punishmentJson != null
          ? PunishmentPayload.fromJson(punishmentJson)
          : null,
      itemDrop: itemDropJson != null
          ? ItemDropPayload.fromJson(itemDropJson)
          : null,
      recordThis: json['recordThis'] as bool? ?? false,
      recordThisSubtext: json['recordThisSubtext'] as String? ?? '',
      recordThisTargetHash: json['recordThisTargetHash'] as String? ?? '',
      trapCardActivated: json['trapCardActivated'] as bool? ?? false,
      trapCardDeployerHash: json['trapCardDeployerHash'] as String? ?? '',
    );
  }

  /// The shooter's device ID hash.
  final String shooterHash;

  /// The shot result: "made" or "missed".
  final String result;

  /// Points awarded for this shot.
  final int pointsAwarded;

  /// The shooter's new total score.
  final int newScore;

  /// The shooter's new streak count.
  final int newStreak;

  /// The next shooter's device ID hash.
  final String currentShooterHash;

  /// The current round number.
  final int currentRound;

  /// Whether the game has ended.
  final bool isGameOver;

  /// Streak label: "", "warming_up", "on_fire", "unstoppable".
  final String streakLabel;

  /// True when streak threshold was just crossed (2, 3, or 4).
  final bool streakMilestone;

  /// Leaderboard snapshot sorted by score descending.
  final List<LeaderboardEntryPayload> leaderboard;

  /// Cascade timing profile: "routine", "streak_milestone", "triple_points", etc.
  final String cascadeProfile;

  /// Whether the game is in the final 3 rounds (triple-point territory).
  final bool isTriplePoints;

  /// Whether triple points just activated this turn (fires once).
  final bool triplePointsActivated;

  /// Punishment drawn on missed shot. Null when shot was made.
  final PunishmentPayload? punishment;

  /// Item dropped on missed shot. Null when no item dropped.
  final ItemDropPayload? itemDrop;

  /// Whether a RECORD THIS moment was detected.
  final bool recordThis;

  /// Descriptive text for the RECORD THIS alert.
  final String recordThisSubtext;

  /// Device ID hash of the player to exclude from the alert.
  final String recordThisTargetHash;

  /// True when this missed shot triggered an active Trap Card (Story 5.3).
  final bool trapCardActivated;

  /// Device ID hash of the player whose Trap Card was triggered.
  final String trapCardDeployerHash;
}

/// Wire payload for a single leaderboard entry.
/// SYNC WITH: rackup-server/internal/protocol/messages.go (LeaderboardEntry)
class LeaderboardEntryPayload {
  /// Creates a [LeaderboardEntryPayload].
  const LeaderboardEntryPayload({
    required this.deviceIdHash,
    required this.displayName,
    required this.score,
    required this.streak,
    required this.streakLabel,
    required this.rank,
    this.rankChanged = false,
    this.activeEffects = const [],
  });

  /// Creates from JSON map.
  factory LeaderboardEntryPayload.fromJson(Map<String, dynamic> json) {
    return LeaderboardEntryPayload(
      deviceIdHash: json['deviceIdHash'] as String,
      displayName: json['displayName'] as String? ?? '',
      score: json['score'] as int,
      streak: json['streak'] as int,
      streakLabel: json['streakLabel'] as String? ?? '',
      rank: json['rank'] as int,
      rankChanged: json['rankChanged'] as bool? ?? false,
      activeEffects: (json['activeEffects'] as List<dynamic>?)
              ?.cast<String>() ??
          const [],
    );
  }

  /// The player's device ID hash.
  final String deviceIdHash;

  /// The player's display name.
  final String displayName;

  /// The player's current score.
  final int score;

  /// The player's current streak.
  final int streak;

  /// Streak label: "", "warming_up", "on_fire", "unstoppable".
  final String streakLabel;

  /// The player's rank (1-based).
  final int rank;

  /// Whether the player's rank changed this turn.
  final bool rankChanged;

  /// Status flags currently applied to the player (e.g. "off_handed").
  /// Surfaced on every leaderboard broadcast so reconnecting clients
  /// can render statuses without replaying message history.
  final List<String> activeEffects;
}

/// Effect outcome for an item deployment (Story 5.3).
/// SYNC WITH: rackup-server/internal/protocol/messages.go (EffectResultPayload)
class EffectResultPayload {
  /// Creates an [EffectResultPayload].
  const EffectResultPayload({
    required this.effectType,
    this.scoreChanges = const {},
    this.streakChanges = const {},
    this.statusEffects = const {},
  });

  /// Creates from JSON map.
  ///
  /// Defensively tolerates null/missing values matching the rest of the
  /// codebase's parsing style — Go marshals nil slice/map values inside a
  /// map as JSON `null`, so a future effect emitting `{hash: null}` for
  /// statusEffects must not crash the message subscription
  /// (Story 5.3 review fixes #8/#9).
  factory EffectResultPayload.fromJson(Map<String, dynamic> json) {
    Map<String, int> mapInt(String key) {
      final raw = json[key] as Map<String, dynamic>?;
      if (raw == null) return const {};
      final result = <String, int>{};
      raw.forEach((k, v) {
        if (v is num) result[k] = v.toInt();
      });
      return result;
    }

    Map<String, List<String>> mapListString(String key) {
      final raw = json[key] as Map<String, dynamic>?;
      if (raw == null) return const {};
      final result = <String, List<String>>{};
      raw.forEach((k, v) {
        final list = v as List<dynamic>?;
        result[k] = list == null ? const <String>[] : list.cast<String>();
      });
      return result;
    }

    return EffectResultPayload(
      effectType: json['effectType'] as String? ?? '',
      scoreChanges: mapInt('scoreChanges'),
      streakChanges: mapInt('streakChanges'),
      statusEffects: mapListString('statusEffects'),
    );
  }

  /// Item type constant (e.g. "blue_shell").
  final String effectType;

  /// Score deltas keyed by device ID hash.
  final Map<String, int> scoreChanges;

  /// Streak deltas keyed by device ID hash (negative on resets).
  final Map<String, int> streakChanges;

  /// Status effect flags keyed by device ID hash.
  final Map<String, List<String>> statusEffects;
}

/// Wire payload for client→server item.deploy.
/// SYNC WITH: rackup-server/internal/protocol/messages.go (ItemDeployPayload)
class ItemDeployPayload {
  /// Creates an [ItemDeployPayload].
  const ItemDeployPayload({required this.item, this.targetId});

  /// The item type key (e.g., "blue_shell").
  final String item;

  /// Device ID hash of the target player. Null for non-targeted items.
  final String? targetId;

  /// Converts to JSON map.
  Map<String, dynamic> toJson() => {
        'item': item,
        if (targetId != null) 'targetId': targetId,
      };
}

/// Wire payload for server→client item.deployed broadcast.
/// SYNC WITH: rackup-server/internal/protocol/messages.go (ItemDeployedPayload)
class ItemDeployedPayload {
  /// Creates an [ItemDeployedPayload].
  const ItemDeployedPayload({
    required this.item,
    required this.deployerId,
    this.targetId,
    this.leaderboard = const [],
    this.effectResult,
    this.cascadeProfile = 'routine',
  });

  /// Creates from JSON map.
  ///
  /// Required fields tolerate null defensively so a malformed broadcast
  /// cannot crash the WebSocket subscription (Story 5.3 review fix #11).
  factory ItemDeployedPayload.fromJson(Map<String, dynamic> json) {
    final leaderboardList = (json['leaderboard'] as List<dynamic>?)
            ?.map(
              (e) =>
                  LeaderboardEntryPayload.fromJson(e as Map<String, dynamic>),
            )
            .toList() ??
        const [];
    final effectJson = json['effectResult'] as Map<String, dynamic>?;
    return ItemDeployedPayload(
      item: json['item'] as String? ?? '',
      deployerId: json['deployerId'] as String? ?? '',
      targetId: json['targetId'] as String?,
      leaderboard: leaderboardList,
      effectResult: effectJson != null
          ? EffectResultPayload.fromJson(effectJson)
          : null,
      cascadeProfile: json['cascadeProfile'] as String? ?? 'routine',
    );
  }

  /// The item type key.
  final String item;

  /// Device ID hash of the deploying player.
  final String deployerId;

  /// Device ID hash of the target player. Null for non-targeted items.
  final String? targetId;

  /// Current leaderboard snapshot.
  final List<LeaderboardEntryPayload> leaderboard;

  /// Server-applied effect outcome (Story 5.3). Null when the deployed item
  /// has no registered effect implementation (e.g. defensive items in 5.4).
  final EffectResultPayload? effectResult;

  /// Cascade timing profile that drives client-side cinematic overlays.
  /// Defaults to "routine"; Blue Shell escalates to "spicy" so the
  /// existing Eruption-pattern overlays fire on impact (AC#1).
  final String cascadeProfile;
}

/// Wire payload for server→client item.fizzled (deployer only).
/// SYNC WITH: rackup-server/internal/protocol/messages.go (ItemFizzledPayload)
class ItemFizzledPayload {
  /// Creates an [ItemFizzledPayload].
  const ItemFizzledPayload({required this.item, required this.reason});

  /// Creates from JSON map.
  factory ItemFizzledPayload.fromJson(Map<String, dynamic> json) {
    return ItemFizzledPayload(
      item: json['item'] as String,
      reason: json['reason'] as String,
    );
  }

  /// The item type key.
  final String item;

  /// Reason code (e.g., "ITEM_CONSUMED", "INVALID_TARGET").
  final String reason;
}

/// Error response payload.
class ErrorResponse {
  /// Creates an [ErrorResponse].
  const ErrorResponse({required this.code, required this.message});

  /// Creates from JSON map.
  factory ErrorResponse.fromJson(Map<String, dynamic> json) {
    return ErrorResponse(
      code: json['code'] as String,
      message: json['message'] as String,
    );
  }

  /// Error code constant (e.g., "ROOM_FULL").
  final String code;

  /// Human-readable error message.
  final String message;
}
