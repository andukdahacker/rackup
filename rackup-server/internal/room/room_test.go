package room

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/ducdo/rackup-server/internal/game"
	"github.com/ducdo/rackup-server/internal/protocol"
	"nhooyr.io/websocket"
)

func newTestRoom(t *testing.T) (*Room, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := NewRoom("TEST", "host-hash", cancel, nil)
	go r.Run(ctx)
	return r, cancel
}

func TestAddPlayer(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	conn, _ := newWSPair(t)
	pc := NewPlayerConn(conn, "player1", "")
	if err := r.AddPlayer("player1", pc); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	if r.PlayerCount() != 1 {
		t.Errorf("expected 1 player, got %d", r.PlayerCount())
	}
}

func TestAddPlayer_MaxEnforcement(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	for i := 0; i < MaxPlayers; i++ {
		conn, _ := newWSPair(t)
		pc := NewPlayerConn(conn, "", "")
		hash := string(rune('A'+i)) + "hash"
		if err := r.AddPlayer(hash, pc); err != nil {
			t.Fatalf("AddPlayer failed at %d: %v", i, err)
		}
	}

	conn, _ := newWSPair(t)
	pc := NewPlayerConn(conn, "", "")
	err := r.AddPlayer("extra-player", pc)
	if err == nil {
		t.Fatal("expected ErrRoomFull")
	}
	if err != ErrRoomFull {
		t.Errorf("expected ErrRoomFull, got %v", err)
	}
}

func TestAddPlayer_Reconnection(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	conn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(conn1, "player1", "")
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	conn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(conn2, "player1", "")
	if err := r.AddPlayer("player1", pc2); err != nil {
		t.Fatalf("AddPlayer reconnection failed: %v", err)
	}

	if r.PlayerCount() != 1 {
		t.Errorf("expected 1 player after reconnection, got %d", r.PlayerCount())
	}
}

func TestRemovePlayer(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	conn, _ := newWSPair(t)
	pc := NewPlayerConn(conn, "player1", "")
	if err := r.AddPlayer("player1", pc); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	r.RemovePlayer("player1")
	if r.PlayerCount() != 0 {
		t.Errorf("expected 0 players, got %d", r.PlayerCount())
	}
}

func TestBroadcastMessage(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	var serverConns []*websocket.Conn
	for i := 0; i < 3; i++ {
		clientConn, serverConn := newWSPair(t)
		pc := NewPlayerConn(clientConn, string(rune('A'+i)), "")
		go pc.WritePump(pumpCtx)
		r.mu.Lock()
		r.players[string(rune('A'+i))] = pc
		r.mu.Unlock()
		serverConns = append(serverConns, serverConn)
	}

	msg := protocol.Message{
		Action:  "test.broadcast",
		Payload: json.RawMessage(`{"hello":"world"}`),
	}
	r.BroadcastMessage(msg)

	for i, srv := range serverConns {
		ctx, ctxCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, data, err := srv.Read(ctx)
		ctxCancel()
		if err != nil {
			t.Errorf("server conn %d read error: %v", i, err)
			continue
		}

		var received protocol.Message
		if err := json.Unmarshal(data, &received); err != nil {
			t.Errorf("server conn %d unmarshal error: %v", i, err)
			continue
		}
		if received.Action != "test.broadcast" {
			t.Errorf("server conn %d expected action test.broadcast, got %q", i, received.Action)
		}
	}
}

func TestAddPlayer_BroadcastsPlayerJoined(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	// Add first player with write pump so it can receive broadcasts.
	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain the room_state sent to player1 on join (no self-join broadcast anymore).
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel()
	_, selfData, err := serverConn1.Read(drainCtx)
	if err != nil {
		t.Fatalf("failed to drain room_state: %v", err)
	}
	var selfMsg protocol.Message
	if err := json.Unmarshal(selfData, &selfMsg); err != nil {
		t.Fatalf("failed to unmarshal self room_state: %v", err)
	}
	if selfMsg.Action != protocol.ActionLobbyRoomState {
		t.Errorf("expected first message to be room_state, got %q", selfMsg.Action)
	}

	// Add second player — should trigger player_joined broadcast to player1.
	clientConn2, serverConn2 := newWSPair(t)
	pc2 := NewPlayerConn(clientConn2, "player2", "Bob")
	go pc2.WritePump(pumpCtx)
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Read the player_joined broadcast from player1's server connection.
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()

	_, data, err := serverConn1.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read broadcast from player1: %v", err)
	}

	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal broadcast: %v", err)
	}

	if msg.Action != protocol.ActionLobbyPlayerJoined {
		t.Errorf("expected action %q, got %q", protocol.ActionLobbyPlayerJoined, msg.Action)
	}

	var payload protocol.LobbyPlayerPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}

	if payload.DisplayName != "Bob" {
		t.Errorf("expected displayName 'Bob', got %v", payload.DisplayName)
	}
	if payload.DeviceIDHash != "player2" {
		t.Errorf("expected deviceIdHash 'player2', got %v", payload.DeviceIDHash)
	}
	if payload.Slot != 2 {
		t.Errorf("expected slot 2, got %d", payload.Slot)
	}
	if payload.IsHost {
		t.Errorf("expected isHost false for non-host player")
	}
	if payload.Status != "joining" {
		t.Errorf("expected status 'joining', got %q", payload.Status)
	}

	// Verify player2 received room_state (not player_joined for itself).
	p2ReadCtx, p2ReadCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer p2ReadCancel()
	_, p2Data, err := serverConn2.Read(p2ReadCtx)
	if err != nil {
		t.Fatalf("failed to read room_state from player2: %v", err)
	}
	var p2Msg protocol.Message
	if err := json.Unmarshal(p2Data, &p2Msg); err != nil {
		t.Fatalf("failed to unmarshal player2 message: %v", err)
	}
	if p2Msg.Action != protocol.ActionLobbyRoomState {
		t.Errorf("expected player2 to receive room_state, got %q", p2Msg.Action)
	}
}

func TestSlotAssignment(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	// Add 3 players — each should get sequential slots.
	for i := 0; i < 3; i++ {
		conn, _ := newWSPair(t)
		hash := string(rune('A'+i)) + "hash"
		pc := NewPlayerConn(conn, hash, "Player"+string(rune('A'+i)))
		if err := r.AddPlayer(hash, pc); err != nil {
			t.Fatalf("AddPlayer %d failed: %v", i, err)
		}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.slotAssignments["Ahash"] != 1 {
		t.Errorf("expected slot 1 for Ahash, got %d", r.slotAssignments["Ahash"])
	}
	if r.slotAssignments["Bhash"] != 2 {
		t.Errorf("expected slot 2 for Bhash, got %d", r.slotAssignments["Bhash"])
	}
	if r.slotAssignments["Chash"] != 3 {
		t.Errorf("expected slot 3 for Chash, got %d", r.slotAssignments["Chash"])
	}
}

func TestSlotAssignment_PersistsAfterDisconnect(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	conn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(conn1, "player1", "Alice")
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Disconnect player.
	r.RemovePlayer("player1")

	r.mu.RLock()
	slot := r.slotAssignments["player1"]
	r.mu.RUnlock()

	if slot != 1 {
		t.Errorf("expected slot 1 to persist after disconnect, got %d", slot)
	}

	// Reconnect — should keep same slot.
	conn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(conn2, "player1", "Alice")
	if err := r.AddPlayer("player1", pc2); err != nil {
		t.Fatalf("AddPlayer reconnect failed: %v", err)
	}

	r.mu.RLock()
	slotAfterReconnect := r.slotAssignments["player1"]
	r.mu.RUnlock()

	if slotAfterReconnect != 1 {
		t.Errorf("expected slot 1 after reconnect, got %d", slotAfterReconnect)
	}
}

func TestGetRoomState(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	conn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(conn1, "host-hash", "Host")
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	conn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(conn2, "player2", "Bob")
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	msg, err := r.GetRoomState()
	if err != nil {
		t.Fatalf("GetRoomState failed: %v", err)
	}

	if msg.Action != protocol.ActionLobbyRoomState {
		t.Errorf("expected action %q, got %q", protocol.ActionLobbyRoomState, msg.Action)
	}

	var payload protocol.LobbyRoomStatePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("failed to unmarshal room state: %v", err)
	}

	if payload.RoomCode != "TEST" {
		t.Errorf("expected roomCode 'TEST', got %q", payload.RoomCode)
	}
	if payload.HostDeviceIDHash != "host-hash" {
		t.Errorf("expected hostDeviceIdHash 'host-hash', got %q", payload.HostDeviceIDHash)
	}
	if len(payload.Players) != 2 {
		t.Fatalf("expected 2 players, got %d", len(payload.Players))
	}

	// Check that host is marked correctly.
	hostFound := false
	for _, p := range payload.Players {
		if p.DeviceIDHash == "host-hash" {
			hostFound = true
			if !p.IsHost {
				t.Errorf("host player should have isHost=true")
			}
		} else if p.DeviceIDHash == "player2" {
			if p.IsHost {
				t.Errorf("non-host player should have isHost=false")
			}
		}
	}
	if !hostFound {
		t.Errorf("host player not found in room state")
	}
}

func TestRemovePlayer_BroadcastsPlayerLeft(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	// Add two players.
	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain room_state sent to player1 on join.
	drainCtx1, drainCancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel1()
	_, _, _ = serverConn1.Read(drainCtx1)

	clientConn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(clientConn2, "player2", "Bob")
	go pc2.WritePump(pumpCtx)
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain player_joined broadcast from player1's connection.
	drainCtx2, drainCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel2()
	_, _, _ = serverConn1.Read(drainCtx2)

	// Remove player2 — should broadcast player_left to player1.
	r.RemovePlayer("player2")

	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()

	_, data, err := serverConn1.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read player_left broadcast: %v", err)
	}

	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if msg.Action != protocol.ActionLobbyPlayerLeft {
		t.Errorf("expected action %q, got %q", protocol.ActionLobbyPlayerLeft, msg.Action)
	}

	var payload map[string]string
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}

	if payload["deviceIdHash"] != "player2" {
		t.Errorf("expected deviceIdHash 'player2', got %v", payload["deviceIdHash"])
	}
}

func TestSlotReuse_AfterExpiration(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	r := NewRoom("SLOT", "host-hash", cancel, nil)
	defer cancel()

	// Add player and assign slot 1.
	conn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(conn1, "player1", "Alice")
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Disconnect and expire the player.
	r.RemovePlayer("player1")
	r.mu.Lock()
	r.disconnected["player1"] = time.Now().Add(-2 * ReconnectWindow) // force expiry
	r.mu.Unlock()
	r.expireDisconnectedPlayers()

	// Verify slot was reclaimed.
	r.mu.RLock()
	_, hasSlot := r.slotAssignments["player1"]
	r.mu.RUnlock()
	if hasSlot {
		t.Errorf("expected slot assignment to be reclaimed after expiry")
	}

	// New player should get slot 1 (reused).
	conn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(conn2, "player2", "Bob")
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	r.mu.RLock()
	slot := r.slotAssignments["player2"]
	r.mu.RUnlock()
	if slot != 1 {
		t.Errorf("expected reused slot 1, got %d", slot)
	}
}

func TestHandleClientMessage_PunishmentSubmission(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	// Add a player with write pump.
	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain room_state.
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel()
	_, _, _ = serverConn1.Read(drainCtx)

	// Send punishment submission via action channel.
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionLobbyPunishmentSubmitted,
		Payload: json.RawMessage(`{"text":"Do a dance"}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "player1",
		Payload: innerMsg,
	})

	// Read the broadcast status change.
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()
	_, data, err := serverConn1.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read broadcast: %v", err)
	}

	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if msg.Action != protocol.ActionLobbyPlayerStatusChanged {
		t.Errorf("expected action %q, got %q", protocol.ActionLobbyPlayerStatusChanged, msg.Action)
	}

	var payload protocol.PlayerStatusChangedPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	if payload.DeviceIDHash != "player1" {
		t.Errorf("expected deviceIdHash 'player1', got %q", payload.DeviceIDHash)
	}
	if payload.Status != "ready" {
		t.Errorf("expected status 'ready', got %q", payload.Status)
	}

	// Verify punishment stored.
	r.mu.RLock()
	text := r.punishments["player1"]
	r.mu.RUnlock()
	if text != "Do a dance" {
		t.Errorf("expected punishment 'Do a dance', got %q", text)
	}
}

func TestHandleClientMessage_StatusChange(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain room_state.
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel()
	_, _, _ = serverConn1.Read(drainCtx)

	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionLobbyPlayerStatusChanged,
		Payload: json.RawMessage(`{"deviceIdHash":"player1","status":"writing"}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "player1",
		Payload: innerMsg,
	})

	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()
	_, data, err := serverConn1.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read broadcast: %v", err)
	}

	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	if msg.Action != protocol.ActionLobbyPlayerStatusChanged {
		t.Errorf("expected action %q, got %q", protocol.ActionLobbyPlayerStatusChanged, msg.Action)
	}

	// Verify status stored.
	r.mu.RLock()
	status := r.playerStatuses["player1"]
	r.mu.RUnlock()
	if status != "writing" {
		t.Errorf("expected status 'writing', got %q", status)
	}
}

func TestAllPunishmentsSubmitted(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	r := NewRoom("TEST", "host", cancel, nil)
	defer cancel()

	conn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(conn1, "player1", "Alice")
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	conn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(conn2, "player2", "Bob")
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	if r.AllPunishmentsSubmitted() {
		t.Error("expected false when no punishments submitted")
	}

	r.mu.Lock()
	r.punishments["player1"] = "test"
	r.mu.Unlock()

	if r.AllPunishmentsSubmitted() {
		t.Error("expected false when only one player submitted")
	}

	r.mu.Lock()
	r.punishments["player2"] = "test2"
	r.mu.Unlock()

	if !r.AllPunishmentsSubmitted() {
		t.Error("expected true when all players submitted")
	}
}

func TestHandleClientMessage_PunishmentTooLong(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain room_state.
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel()
	_, _, _ = serverConn1.Read(drainCtx)

	// Send punishment with text longer than 140 chars.
	longText := ""
	for i := 0; i < 150; i++ {
		longText += "A"
	}
	payloadJSON := `{"text":"` + longText + `"}`
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionLobbyPunishmentSubmitted,
		Payload: json.RawMessage(payloadJSON),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "player1",
		Payload: innerMsg,
	})

	// Should receive an error message.
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()
	_, data, err := serverConn1.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read error message: %v", err)
	}

	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	if msg.Action != protocol.ActionError {
		t.Errorf("expected action %q, got %q", protocol.ActionError, msg.Action)
	}

	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("failed to unmarshal error payload: %v", err)
	}
	if errPayload.Code != "PUNISHMENT_TOO_LONG" {
		t.Errorf("expected error code PUNISHMENT_TOO_LONG, got %q", errPayload.Code)
	}

	// Verify punishment NOT stored.
	r.mu.RLock()
	_, exists := r.punishments["player1"]
	r.mu.RUnlock()
	if exists {
		t.Error("punishment should not be stored when text is too long")
	}
}

func TestRoomState_IncludesPlayerStatuses(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	r := NewRoom("TEST", "host-hash", cancel, nil)
	defer cancel()

	conn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(conn1, "host-hash", "Host")
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Set a custom status.
	r.mu.Lock()
	r.playerStatuses["host-hash"] = "writing"
	r.mu.Unlock()

	msg, err := r.GetRoomState()
	if err != nil {
		t.Fatalf("GetRoomState failed: %v", err)
	}

	var payload protocol.LobbyRoomStatePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(payload.Players) != 1 {
		t.Fatalf("expected 1 player, got %d", len(payload.Players))
	}
	if payload.Players[0].Status != "writing" {
		t.Errorf("expected status 'writing', got %q", payload.Players[0].Status)
	}
}

func TestHandleClientMessage_PunishmentEmpty(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Drain room_state.
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel()
	_, _, _ = serverConn1.Read(drainCtx)

	// Send whitespace-only punishment.
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionLobbyPunishmentSubmitted,
		Payload: json.RawMessage(`{"text":"   "}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "player1",
		Payload: innerMsg,
	})

	// Should receive error.
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()
	_, data, err := serverConn1.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read error message: %v", err)
	}

	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	if msg.Action != protocol.ActionError {
		t.Errorf("expected action %q, got %q", protocol.ActionError, msg.Action)
	}

	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("failed to unmarshal error payload: %v", err)
	}
	if errPayload.Code != "PUNISHMENT_EMPTY" {
		t.Errorf("expected error code PUNISHMENT_EMPTY, got %q", errPayload.Code)
	}

	// Verify punishment NOT stored.
	r.mu.RLock()
	_, exists := r.punishments["player1"]
	r.mu.RUnlock()
	if exists {
		t.Error("punishment should not be stored when text is whitespace-only")
	}
}

func TestHandleClientMessage_InvalidStatusRejected(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, _ := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "player1", "Alice")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("player1", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}

	// Send invalid status.
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionLobbyPlayerStatusChanged,
		Payload: json.RawMessage(`{"deviceIdHash":"player1","status":"hacker"}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "player1",
		Payload: innerMsg,
	})

	// Wait for action to be processed.
	time.Sleep(100 * time.Millisecond)

	// Verify status NOT stored.
	r.mu.RLock()
	status := r.playerStatuses["player1"]
	r.mu.RUnlock()
	if status == "hacker" {
		t.Error("invalid status should not be stored")
	}
}

func TestExpireDisconnectedPlayers_CleansPunishments(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	r := NewRoom("TEST", "host", cancel, nil)
	defer cancel()

	// Directly set up maps to simulate a player who disconnected with state.
	r.mu.Lock()
	r.punishments["player1"] = "test punishment"
	r.playerStatuses["player1"] = "ready"
	r.slotAssignments["player1"] = 1
	r.disconnected["player1"] = time.Now().Add(-2 * ReconnectWindow)
	r.mu.Unlock()

	r.expireDisconnectedPlayers()

	// Verify all state cleaned up.
	r.mu.RLock()
	_, hasPunishment := r.punishments["player1"]
	_, hasStatus := r.playerStatuses["player1"]
	_, hasSlot := r.slotAssignments["player1"]
	r.mu.RUnlock()
	if hasPunishment {
		t.Error("punishment should be cleaned up after player expiration")
	}
	if hasStatus {
		t.Error("player status should be cleaned up after player expiration")
	}
	if hasSlot {
		t.Error("slot should be cleaned up after player expiration")
	}
}

func TestRoomCode(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	r := NewRoom("ABCD", "host", cancel, nil)
	defer cancel()

	if r.Code() != "ABCD" {
		t.Errorf("expected code ABCD, got %q", r.Code())
	}
}

func TestRoomGoroutineStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := NewRoom("STOP", "host", cancel, nil)

	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("room goroutine did not stop after context cancel")
	}
}

// --- Story 2.3: Game Start Tests ---

// setupTwoPlayerRoom creates a room with two players (host + one other),
// both with write pumps running, and returns the room, server connections,
// and a cleanup function.
func setupTwoPlayerRoom(t *testing.T) (*Room, context.CancelFunc, *websocket.Conn, *websocket.Conn) {
	t.Helper()
	r, cancel := newTestRoom(t)

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	t.Cleanup(pumpCancel)

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "host-hash", "Host")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer host failed: %v", err)
	}
	// Drain room_state for host.
	drainCtx1, drainCancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel1()
	_, _, _ = serverConn1.Read(drainCtx1)

	clientConn2, serverConn2 := newWSPair(t)
	pc2 := NewPlayerConn(clientConn2, "player2", "Bob")
	go pc2.WritePump(pumpCtx)
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer player2 failed: %v", err)
	}
	// Drain room_state for player2 and player_joined for host.
	drainCtx2, drainCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel2()
	_, _, _ = serverConn2.Read(drainCtx2)
	drainCtx3, drainCancel3 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel3()
	_, _, _ = serverConn1.Read(drainCtx3)

	// Submit punishments for both players so start is allowed.
	r.mu.Lock()
	r.punishments["host-hash"] = "test"
	r.punishments["player2"] = "test2"
	r.playerStatuses["host-hash"] = "ready"
	r.playerStatuses["player2"] = "ready"
	r.mu.Unlock()

	return r, cancel, serverConn1, serverConn2
}

func sendStartGame(t *testing.T, r *Room, deviceHash string, roundCount int) {
	t.Helper()
	payload := fmt.Sprintf(`{"roundCount":%d}`, roundCount)
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionLobbyStartGame,
		Payload: json.RawMessage(payload),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  deviceHash,
		Payload: innerMsg,
	})
}

func readMessage(t *testing.T, conn *websocket.Conn) protocol.Message {
	t.Helper()
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()
	_, data, err := conn.Read(readCtx)
	if err != nil {
		t.Fatalf("failed to read message: %v", err)
	}
	var msg protocol.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	return msg
}

func TestStartGame_NotHost(t *testing.T) {
	r, cancel, _, serverConn2 := setupTwoPlayerRoom(t)
	defer cancel()

	sendStartGame(t, r, "player2", 10)

	msg := readMessage(t, serverConn2)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "NOT_HOST" {
		t.Errorf("expected NOT_HOST, got %q", errPayload.Code)
	}
}

func TestStartGame_NotEnoughPlayers(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "host-hash", "Host")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}
	// Drain room_state.
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel()
	_, _, _ = serverConn1.Read(drainCtx)

	// Submit punishment.
	r.mu.Lock()
	r.punishments["host-hash"] = "test"
	r.playerStatuses["host-hash"] = "ready"
	r.mu.Unlock()

	sendStartGame(t, r, "host-hash", 10)

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "NOT_ENOUGH_PLAYERS" {
		t.Errorf("expected NOT_ENOUGH_PLAYERS, got %q", errPayload.Code)
	}
}

func TestStartGame_PunishmentsPending(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "host-hash", "Host")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}
	drainCtx1, drainCancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel1()
	_, _, _ = serverConn1.Read(drainCtx1)

	clientConn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(clientConn2, "player2", "Bob")
	go pc2.WritePump(pumpCtx)
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}
	// Drain player_joined for host.
	drainCtx2, drainCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel2()
	_, _, _ = serverConn1.Read(drainCtx2)

	// Only host submitted — not all.
	r.mu.Lock()
	r.punishments["host-hash"] = "test"
	r.mu.Unlock()

	sendStartGame(t, r, "host-hash", 10)

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "PUNISHMENTS_PENDING" {
		t.Errorf("expected PUNISHMENTS_PENDING, got %q", errPayload.Code)
	}
}

func TestStartGame_AllPunishmentsSubmitted(t *testing.T) {
	r, cancel, serverConn1, serverConn2 := setupTwoPlayerRoom(t)
	defer cancel()

	sendStartGame(t, r, "host-hash", 10)

	// Both players should receive game_started broadcast.
	msg1 := readMessage(t, serverConn1)
	if msg1.Action != protocol.ActionLobbyGameStarted {
		t.Errorf("host expected game_started, got %q", msg1.Action)
	}
	var payload1 protocol.GameStartedPayload
	if err := json.Unmarshal(msg1.Payload, &payload1); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload1.RoundCount != 10 {
		t.Errorf("expected roundCount 10, got %d", payload1.RoundCount)
	}

	msg2 := readMessage(t, serverConn2)
	if msg2.Action != protocol.ActionLobbyGameStarted {
		t.Errorf("player2 expected game_started, got %q", msg2.Action)
	}
	// Drain game.initialized broadcasts.
	readMessage(t, serverConn1)
	readMessage(t, serverConn2)
}

func TestStartGame_TimeoutElapsed(t *testing.T) {
	r, cancel := newTestRoom(t)
	defer cancel()

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	defer pumpCancel()

	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "host-hash", "Host")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}
	drainCtx1, drainCancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel1()
	_, _, _ = serverConn1.Read(drainCtx1)

	clientConn2, _ := newWSPair(t)
	pc2 := NewPlayerConn(clientConn2, "player2", "Bob")
	go pc2.WritePump(pumpCtx)
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer failed: %v", err)
	}
	drainCtx2, drainCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel2()
	_, _, _ = serverConn1.Read(drainCtx2)

	// Force timeout elapsed — no punishments, but timeout passed.
	r.mu.Lock()
	r.punishmentPhaseStartedAt = time.Now().Add(-3 * time.Minute)
	r.mu.Unlock()

	sendStartGame(t, r, "host-hash", 10)

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionLobbyGameStarted {
		t.Errorf("expected game_started, got %q", msg.Action)
	}
	// Drain game.initialized broadcast.
	readMessage(t, serverConn1)
}

func TestStartGame_InvalidRoundCount(t *testing.T) {
	r, cancel, serverConn1, _ := setupTwoPlayerRoom(t)
	defer cancel()

	sendStartGame(t, r, "host-hash", 7)

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "INVALID_ROUND_COUNT" {
		t.Errorf("expected INVALID_ROUND_COUNT, got %q", errPayload.Code)
	}
}

func TestStartGame_BroadcastsToAll(t *testing.T) {
	r, cancel, serverConn1, serverConn2 := setupTwoPlayerRoom(t)
	defer cancel()

	sendStartGame(t, r, "host-hash", 15)

	msg1 := readMessage(t, serverConn1)
	msg2 := readMessage(t, serverConn2)

	if msg1.Action != protocol.ActionLobbyGameStarted {
		t.Errorf("host: expected game_started, got %q", msg1.Action)
	}
	if msg2.Action != protocol.ActionLobbyGameStarted {
		t.Errorf("player2: expected game_started, got %q", msg2.Action)
	}
	// Drain game.initialized broadcasts.
	readMessage(t, serverConn1)
	readMessage(t, serverConn2)
}

func TestStartGame_DoubleStart(t *testing.T) {
	r, cancel, serverConn1, _ := setupTwoPlayerRoom(t)
	defer cancel()

	// First start — succeeds (two broadcasts: lobby.game_started + game.initialized).
	sendStartGame(t, r, "host-hash", 10)
	msg1 := readMessage(t, serverConn1)
	if msg1.Action != protocol.ActionLobbyGameStarted {
		t.Fatalf("first start: expected game_started, got %q", msg1.Action)
	}
	// Drain game.initialized broadcast.
	gameInitMsg := readMessage(t, serverConn1)
	if gameInitMsg.Action != protocol.ActionGameInitialized {
		t.Fatalf("expected game.initialized, got %q", gameInitMsg.Action)
	}

	// Second start — should fail.
	sendStartGame(t, r, "host-hash", 10)
	msg2 := readMessage(t, serverConn1)
	if msg2.Action != protocol.ActionError {
		t.Fatalf("double start: expected error, got %q", msg2.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg2.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "GAME_ALREADY_STARTED" {
		t.Errorf("expected GAME_ALREADY_STARTED, got %q", errPayload.Code)
	}
}

// --- Story 3.1: Game Initialization & Referee Tests ---

func setupThreePlayerRoom(t *testing.T) (*Room, context.CancelFunc, *websocket.Conn, *websocket.Conn, *websocket.Conn) {
	t.Helper()
	r, cancel := newTestRoom(t)

	pumpCtx, pumpCancel := context.WithCancel(context.Background())
	t.Cleanup(pumpCancel)

	// Host — slot 1.
	clientConn1, serverConn1 := newWSPair(t)
	pc1 := NewPlayerConn(clientConn1, "host-hash", "Host")
	go pc1.WritePump(pumpCtx)
	if err := r.AddPlayer("host-hash", pc1); err != nil {
		t.Fatalf("AddPlayer host failed: %v", err)
	}
	drainCtx1, drainCancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel1()
	_, _, _ = serverConn1.Read(drainCtx1) // drain room_state

	// Player2 — slot 2.
	clientConn2, serverConn2 := newWSPair(t)
	pc2 := NewPlayerConn(clientConn2, "player2", "Bob")
	go pc2.WritePump(pumpCtx)
	if err := r.AddPlayer("player2", pc2); err != nil {
		t.Fatalf("AddPlayer player2 failed: %v", err)
	}
	drainCtx2, drainCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel2()
	_, _, _ = serverConn2.Read(drainCtx2) // drain room_state for player2
	drainCtx3, drainCancel3 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel3()
	_, _, _ = serverConn1.Read(drainCtx3) // drain player_joined for host

	// Player3 — slot 3.
	clientConn3, serverConn3 := newWSPair(t)
	pc3 := NewPlayerConn(clientConn3, "player3", "Carol")
	go pc3.WritePump(pumpCtx)
	if err := r.AddPlayer("player3", pc3); err != nil {
		t.Fatalf("AddPlayer player3 failed: %v", err)
	}
	// Drain room_state for player3 and player_joined for host + player2.
	drainCtx4, drainCancel4 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel4()
	_, _, _ = serverConn3.Read(drainCtx4)
	drainCtx5, drainCancel5 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel5()
	_, _, _ = serverConn1.Read(drainCtx5)
	drainCtx6, drainCancel6 := context.WithTimeout(context.Background(), 2*time.Second)
	defer drainCancel6()
	_, _, _ = serverConn2.Read(drainCtx6)

	// Submit punishments for all.
	r.mu.Lock()
	r.punishments["host-hash"] = "test1"
	r.punishments["player2"] = "test2"
	r.punishments["player3"] = "test3"
	r.playerStatuses["host-hash"] = "ready"
	r.playerStatuses["player2"] = "ready"
	r.playerStatuses["player3"] = "ready"
	r.mu.Unlock()

	return r, cancel, serverConn1, serverConn2, serverConn3
}

func TestGameInitialized_RefereeActionRejected(t *testing.T) {
	r, cancel, serverConn1, serverConn2, _ := setupThreePlayerRoom(t)
	defer cancel()

	sendStartGame(t, r, "host-hash", 10)

	// Drain lobby.game_started and game.initialized for host.
	readMessage(t, serverConn1) // lobby.game_started
	readMessage(t, serverConn1) // game.initialized

	// Non-referee (host) sends a referee action.
	refereeMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionRefereeConfirmShot,
		Payload: json.RawMessage(`{}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "host-hash",
		Payload: refereeMsg,
	})

	// Drain lobby.game_started and game.initialized for player2, then read error.
	readMessage(t, serverConn2) // lobby.game_started
	readMessage(t, serverConn2) // game.initialized

	// Host should receive NOT_REFEREE error.
	errMsg := readMessage(t, serverConn1)
	if errMsg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %q", errMsg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(errMsg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "NOT_REFEREE" {
		t.Errorf("expected NOT_REFEREE, got %q", errPayload.Code)
	}
}

func TestGameInitialized_PayloadBroadcast(t *testing.T) {
	r, cancel, serverConn1, _, _ := setupThreePlayerRoom(t)
	defer cancel()

	sendStartGame(t, r, "host-hash", 10)

	// Drain lobby.game_started.
	readMessage(t, serverConn1)

	// Read game.initialized.
	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionGameInitialized {
		t.Fatalf("expected game.initialized, got %q", msg.Action)
	}

	var payload protocol.GameInitializedPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if payload.RoundCount != 10 {
		t.Errorf("expected roundCount 10, got %d", payload.RoundCount)
	}
	// Referee should be the first non-host player in slot order.
	// In setupThreePlayerRoom: host-hash=slot1, player2=slot2, player3=slot3.
	// So the first non-host is player2.
	if payload.RefereeDeviceIDHash == "host-hash" {
		t.Errorf("referee should not be host in 3-player game, got %q", payload.RefereeDeviceIDHash)
	}
	if payload.RefereeDeviceIDHash == "" {
		t.Error("referee device ID hash should be set")
	}
	if len(payload.TurnOrder) != 3 {
		t.Fatalf("expected 3 players in turn order, got %d", len(payload.TurnOrder))
	}
	if len(payload.Players) != 3 {
		t.Fatalf("expected 3 players, got %d", len(payload.Players))
	}
	if payload.CurrentShooterDeviceIDHash == "" {
		t.Error("expected current shooter to be set")
	}

	// Verify all expected fields in player payloads.
	for _, p := range payload.Players {
		if p.DeviceIDHash == "" || p.DisplayName == "" || p.Slot == 0 {
			t.Errorf("player payload missing fields: %+v", p)
		}
		if p.Score != 0 || p.Streak != 0 {
			t.Errorf("expected initial score=0 streak=0, got score=%d streak=%d", p.Score, p.Streak)
		}
	}
}

// --- Story 3.2: Shot Confirmation Tests ---

// setupStartedThreePlayerRoom creates a 3-player room with the game started.
// Returns the room, cancel, server connections, and the referee's device hash.
// Turn order: host-hash(slot1), player2(slot2), player3(slot3).
// Referee: player2 (first non-host). Current shooter: host-hash.
func setupStartedThreePlayerRoom(t *testing.T) (*Room, context.CancelFunc, *websocket.Conn, *websocket.Conn, *websocket.Conn, string) {
	t.Helper()
	r, cancel, serverConn1, serverConn2, serverConn3 := setupThreePlayerRoom(t)

	sendStartGame(t, r, "host-hash", 10)

	// Drain lobby.game_started and game.initialized for all 3 players.
	readMessage(t, serverConn1) // lobby.game_started
	readMessage(t, serverConn1) // game.initialized
	readMessage(t, serverConn2) // lobby.game_started
	readMessage(t, serverConn2) // game.initialized
	readMessage(t, serverConn3) // lobby.game_started
	readMessage(t, serverConn3) // game.initialized

	refereeHash := r.gameState.RefereeDeviceIDHash // player2
	return r, cancel, serverConn1, serverConn2, serverConn3, refereeHash
}

func sendConfirmShot(t *testing.T, r *Room, refereeHash, result string) {
	t.Helper()
	payload := fmt.Sprintf(`{"result":"%s"}`, result)
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionRefereeConfirmShot,
		Payload: json.RawMessage(payload),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  refereeHash,
		Payload: innerMsg,
	})
}

func sendUndoShot(t *testing.T, r *Room, refereeHash string) {
	t.Helper()
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionRefereeUndoShot,
		Payload: json.RawMessage(`{}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  refereeHash,
		Payload: innerMsg,
	})
}

func TestConfirmShot_MadeBroadcastsTurnComplete(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	sendConfirmShot(t, r, refereeHash, "made")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionGameTurnComplete {
		t.Fatalf("expected game.turn_complete, got %q", msg.Action)
	}

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if payload.Result != "made" {
		t.Errorf("expected result 'made', got %q", payload.Result)
	}
	if payload.PointsAwarded != 3 {
		t.Errorf("expected 3 points, got %d", payload.PointsAwarded)
	}
	if payload.NewScore != 3 {
		t.Errorf("expected newScore 3, got %d", payload.NewScore)
	}
	if payload.NewStreak != 1 {
		t.Errorf("expected newStreak 1, got %d", payload.NewStreak)
	}
}

func TestConfirmShot_MissedBroadcastsTurnComplete(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	sendConfirmShot(t, r, refereeHash, "missed")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionGameTurnComplete {
		t.Fatalf("expected game.turn_complete, got %q", msg.Action)
	}

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if payload.Result != "missed" {
		t.Errorf("expected result 'missed', got %q", payload.Result)
	}
	if payload.PointsAwarded != 0 {
		t.Errorf("expected 0 points, got %d", payload.PointsAwarded)
	}
	if payload.NewStreak != 0 {
		t.Errorf("expected streak 0, got %d", payload.NewStreak)
	}
}

func TestConfirmShot_NonRefereeRejected(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	// Non-referee (host) tries to confirm shot.
	sendConfirmShot(t, r, "host-hash", "made")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "NOT_REFEREE" {
		t.Errorf("expected NOT_REFEREE, got %q", errPayload.Code)
	}
}

func TestConfirmShot_TurnAdvancesToNextPlayer(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	// First shooter is host-hash (slot 1). After shot, next should be player2 (slot 2)
	// — but player2 is the referee, so the turn order includes everyone in slot order.
	sendConfirmShot(t, r, refereeHash, "made")

	msg := readMessage(t, serverConn1)
	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	// ShooterHash should be the first player.
	if payload.ShooterHash != "host-hash" {
		t.Errorf("expected shooter 'host-hash', got %q", payload.ShooterHash)
	}
	// CurrentShooterHash should be the next in turn order.
	if payload.CurrentShooterHash == "host-hash" {
		t.Error("current shooter should have advanced from host-hash")
	}
}

func TestUndoShot_WithinWindow(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	// Confirm shot.
	sendConfirmShot(t, r, refereeHash, "made")
	readMessage(t, serverConn1) // turn_complete

	// Immediately undo (within 5s window).
	sendUndoShot(t, r, refereeHash)

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionGameTurnComplete {
		t.Fatalf("expected game.turn_complete (undo correction), got %q", msg.Action)
	}

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	// After undo, the score should be reverted.
	if payload.NewScore != 0 {
		t.Errorf("expected score reverted to 0, got %d", payload.NewScore)
	}
	if payload.NewStreak != 0 {
		t.Errorf("expected streak reverted to 0, got %d", payload.NewStreak)
	}
	// Current shooter should be back to the original.
	if payload.CurrentShooterHash != "host-hash" {
		t.Errorf("expected shooter reverted to host-hash, got %q", payload.CurrentShooterHash)
	}
}

func TestUndoShot_AfterWindowExpired(t *testing.T) {
	r, cancel, _, serverConn2, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	// Confirm shot.
	sendConfirmShot(t, r, refereeHash, "made")
	readMessage(t, serverConn2) // turn_complete (broadcast to referee too)

	// Manually set LastShotTime to 6 seconds ago to simulate expired window.
	r.mu.Lock()
	r.gameState.LastShotTime = time.Now().Add(-6 * time.Second)
	r.mu.Unlock()

	sendUndoShot(t, r, refereeHash)

	// Error goes to the referee (player2 = serverConn2).
	msg := readMessage(t, serverConn2)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error action for expired undo, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errPayload.Code != "UNDO_EXPIRED" {
		t.Errorf("expected UNDO_EXPIRED, got %q", errPayload.Code)
	}
}

func TestConfirmShot_BroadcastsToAllPlayers(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	sendConfirmShot(t, r, refereeHash, "made")

	// All 3 players should receive the turn_complete broadcast.
	msg1 := readMessage(t, serverConn1)
	msg2 := readMessage(t, serverConn2)
	msg3 := readMessage(t, serverConn3)

	for i, m := range []protocol.Message{msg1, msg2, msg3} {
		if m.Action != protocol.ActionGameTurnComplete {
			t.Errorf("player %d: expected game.turn_complete, got %q", i+1, m.Action)
		}
	}
}

// --- Integration tests for enriched turn_complete payload (Story 3.3) ---

func TestConfirmShot_EnrichedPayloadHasLeaderboard(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	sendConfirmShot(t, r, refereeHash, "made")
	msg := readMessage(t, serverConn1)

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	// Leaderboard should be populated (non-referee players only).
	if len(payload.Leaderboard) == 0 {
		t.Fatal("expected non-empty leaderboard in turn_complete")
	}

	// Verify entries have display names and ranks.
	for _, entry := range payload.Leaderboard {
		if entry.DisplayName == "" {
			t.Errorf("leaderboard entry %s has empty DisplayName", entry.DeviceIDHash)
		}
		if entry.Rank == 0 {
			t.Errorf("leaderboard entry %s has zero rank", entry.DeviceIDHash)
		}
	}

	// Referee should NOT be in leaderboard.
	for _, entry := range payload.Leaderboard {
		if entry.DeviceIDHash == refereeHash {
			t.Error("referee should be excluded from leaderboard")
		}
	}
}

func TestConfirmShot_EnrichedPayloadHasStreakFields(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	// First shot: streak=1, no milestone, routine cascade.
	sendConfirmShot(t, r, refereeHash, "made")
	msg := readMessage(t, serverConn1)

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if payload.StreakLabel != "" {
		t.Errorf("expected empty streak label for streak=1, got %q", payload.StreakLabel)
	}
	if payload.StreakMilestone {
		t.Error("expected streakMilestone=false for streak=1")
	}
	if payload.CascadeProfile != "routine" {
		t.Errorf("expected cascade profile 'routine', got %q", payload.CascadeProfile)
	}
}

func TestConfirmShot_StreakMilestoneAtTwoConsecutive(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	// Shot 1: streak=1.
	sendConfirmShot(t, r, refereeHash, "made")
	readMessage(t, serverConn1) // consume

	// Other players' turns (miss).
	for i := 0; i < 2; i++ {
		sendConfirmShot(t, r, refereeHash, "missed")
		readMessage(t, serverConn1) // consume
	}

	// Shot 2 for same player: streak=2, should be milestone.
	sendConfirmShot(t, r, refereeHash, "made")
	msg := readMessage(t, serverConn1)

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if payload.StreakLabel != "warming_up" {
		t.Errorf("expected streak label 'warming_up', got %q", payload.StreakLabel)
	}
	if !payload.StreakMilestone {
		t.Error("expected streakMilestone=true for streak=2")
	}
	if payload.CascadeProfile != "streak_milestone" {
		t.Errorf("expected cascade profile 'streak_milestone', got %q", payload.CascadeProfile)
	}
}

func TestConfirmShot_LeaderboardHasStreakLabels(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	sendConfirmShot(t, r, refereeHash, "made")
	msg := readMessage(t, serverConn1)

	var payload protocol.TurnCompletePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	// Verify leaderboard entries have streakLabel populated.
	found := false
	for _, entry := range payload.Leaderboard {
		if entry.Score > 0 {
			found = true
			// streak=1, label should be empty.
			if entry.StreakLabel != "" {
				t.Errorf("expected empty streak label for streak=1, got %q", entry.StreakLabel)
			}
		}
	}
	if !found {
		t.Error("expected at least one entry with score > 0")
	}
}

// --- Story 5.2: Item Deployment Tests ---

// sendItemDeploy sends an `item.deploy` action to the room. The targetID
// may be the empty string for non-targeted items.
func sendItemDeploy(t *testing.T, r *Room, deviceHash, item, targetID string) {
	t.Helper()
	deployBytes, err := json.Marshal(protocol.ItemDeployPayload{
		Item:     item,
		TargetID: targetID,
	})
	if err != nil {
		t.Fatalf("marshal deploy payload: %v", err)
	}
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  protocol.ActionItemDeploy,
		Payload: deployBytes,
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  deviceHash,
		Payload: innerMsg,
	})
}

// giveHeldItem assigns a held item directly on a non-referee player. Used
// in tests because the natural drop path is randomized through the
// consequence chain.
func giveHeldItem(t *testing.T, r *Room, deviceHash, item string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	player, ok := r.gameState.Players[deviceHash]
	if !ok || player == nil {
		t.Fatalf("giveHeldItem: player %q not found", deviceHash)
	}
	itemCopy := item
	player.HeldItem = &itemCopy
}

func TestItemDeploy_NonTargetedSucceedsBroadcastsToAll(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemShield)

	sendItemDeploy(t, r, "host-hash", game.ItemShield, "")

	for i, conn := range []*websocket.Conn{serverConn1, serverConn2, serverConn3} {
		msg := readMessage(t, conn)
		if msg.Action != protocol.ActionItemDeployed {
			t.Errorf("conn %d: expected item.deployed, got %q", i, msg.Action)
			continue
		}
		var payload protocol.ItemDeployedPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			t.Errorf("conn %d: unmarshal item.deployed: %v", i, err)
			continue
		}
		if payload.Item != game.ItemShield {
			t.Errorf("conn %d: expected item %q, got %q", i, game.ItemShield, payload.Item)
		}
		if payload.DeployerID != "host-hash" {
			t.Errorf("conn %d: expected deployerId 'host-hash', got %q", i, payload.DeployerID)
		}
		if payload.TargetID != "" {
			t.Errorf("conn %d: expected empty targetId for non-targeted item, got %q", i, payload.TargetID)
		}
	}

	// Verify the item was actually consumed on the server.
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.Players["host-hash"].HeldItem != nil {
		t.Error("expected HeldItem to be cleared after deploy")
	}
}

func TestItemDeploy_TargetedSucceedsBroadcastsTarget(t *testing.T) {
	r, cancel, serverConn1, _, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemBlueshell)

	// Target player3 (slot 3, non-referee).
	sendItemDeploy(t, r, "host-hash", game.ItemBlueshell, "player3")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemDeployed {
		t.Fatalf("expected item.deployed, got %q", msg.Action)
	}
	var payload protocol.ItemDeployedPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.TargetID != "player3" {
		t.Errorf("expected targetId 'player3', got %q", payload.TargetID)
	}

	// Drain target's broadcast too — proves the target receives the news.
	targetMsg := readMessage(t, serverConn3)
	if targetMsg.Action != protocol.ActionItemDeployed {
		t.Errorf("target should receive item.deployed, got %q", targetMsg.Action)
	}
}

func TestItemDeploy_NoItemHeldReturnsError(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	// host-hash holds nothing — should get an error, not a fizzle.
	sendItemDeploy(t, r, "host-hash", game.ItemShield, "")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errPayload.Code != "NO_ITEM_HELD" {
		t.Errorf("expected NO_ITEM_HELD, got %q", errPayload.Code)
	}
}

func TestItemDeploy_RefereeRejected(t *testing.T) {
	r, cancel, _, serverConn2, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	sendItemDeploy(t, r, refereeHash, game.ItemShield, "")

	msg := readMessage(t, serverConn2)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errPayload.Code != "REFEREE_CANNOT_DEPLOY" {
		t.Errorf("expected REFEREE_CANNOT_DEPLOY, got %q", errPayload.Code)
	}
}

func TestItemDeploy_NonPlayerReturnsError(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	// "ghost" is not in the room — should be rejected before any phase check.
	sendItemDeploy(t, r, "ghost-hash", game.ItemShield, "")

	// The ghost has no PlayerConn, so the error is sent via the lookup path
	// — there's no connection to read it from. We instead verify that the
	// real players receive nothing (no broadcast happened) by attempting a
	// short read with a timeout.
	readCtx, readCancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer readCancel()
	if _, _, err := serverConn1.Read(readCtx); err == nil {
		t.Error("expected no broadcast for ghost deploy attempt, got a message")
	}
}

func TestItemDeploy_TargetedWithoutTargetIDFizzles(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemBlueshell)

	sendItemDeploy(t, r, "host-hash", game.ItemBlueshell, "")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemFizzled {
		t.Fatalf("expected item.fizzled, got %q", msg.Action)
	}
	var payload protocol.ItemFizzledPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Reason != "INVALID_TARGET" {
		t.Errorf("expected INVALID_TARGET, got %q", payload.Reason)
	}
	// Item should NOT be consumed on a fizzle.
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.Players["host-hash"].HeldItem == nil {
		t.Error("expected HeldItem to remain after a fizzle")
	}
}

func TestItemDeploy_SelfTargetFizzles(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemScoreSteal)

	// Self-target with a targeted item.
	sendItemDeploy(t, r, "host-hash", game.ItemScoreSteal, "host-hash")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemFizzled {
		t.Fatalf("expected item.fizzled, got %q", msg.Action)
	}
	var payload protocol.ItemFizzledPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Reason != "INVALID_TARGET" {
		t.Errorf("expected INVALID_TARGET for self-target, got %q", payload.Reason)
	}
}

func TestItemDeploy_RefereeAsTargetFizzles(t *testing.T) {
	r, cancel, serverConn1, _, _, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemScoreSteal)

	sendItemDeploy(t, r, "host-hash", game.ItemScoreSteal, refereeHash)

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemFizzled {
		t.Fatalf("expected item.fizzled, got %q", msg.Action)
	}
	var payload protocol.ItemFizzledPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Reason != "INVALID_TARGET" {
		t.Errorf("expected INVALID_TARGET for referee target, got %q", payload.Reason)
	}
}

func TestItemDeploy_NonTargetedWithTargetIDStillSucceeds(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemShield)

	// Send a stray targetId — server should strip it and succeed.
	sendItemDeploy(t, r, "host-hash", game.ItemShield, "player3")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemDeployed {
		t.Fatalf("expected item.deployed, got %q", msg.Action)
	}
	var payload protocol.ItemDeployedPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.TargetID != "" {
		t.Errorf("expected stray targetId to be cleared, got %q", payload.TargetID)
	}
}

func TestItemDeploy_ItemMismatchFizzlesItemConsumed(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemShield)

	// Try to deploy a different item than what is held.
	sendItemDeploy(t, r, "host-hash", game.ItemDoubleUp, "")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemFizzled {
		t.Fatalf("expected item.fizzled, got %q", msg.Action)
	}
	var payload protocol.ItemFizzledPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Reason != "ITEM_CONSUMED" {
		t.Errorf("expected ITEM_CONSUMED, got %q", payload.Reason)
	}
}

func TestItemDeploy_UnknownItemTypeReturnsError(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", "phantom_item")

	sendItemDeploy(t, r, "host-hash", "phantom_item", "")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errPayload.Code != "UNKNOWN_ITEM" {
		t.Errorf("expected UNKNOWN_ITEM, got %q", errPayload.Code)
	}
}

func TestItemDeploy_EmptyItemTypeReturnsError(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemShield)

	// Send empty item type.
	sendItemDeploy(t, r, "host-hash", "", "")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errPayload.Code != "INVALID_PAYLOAD" {
		t.Errorf("expected INVALID_PAYLOAD, got %q", errPayload.Code)
	}
}

func TestItemDeploy_AnytimeNonShooterCanDeploy(t *testing.T) {
	// player3 (slot 3) is NOT the current shooter on round 1 (host-hash is).
	// They should still be able to deploy at any time.
	r, cancel, _, _, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "player3", game.ItemShield)

	sendItemDeploy(t, r, "player3", game.ItemShield, "")

	msg := readMessage(t, serverConn3)
	if msg.Action != protocol.ActionItemDeployed {
		t.Fatalf("expected item.deployed for non-shooter deploy, got %q", msg.Action)
	}
}

func TestItemDeploy_TargetDisconnectedFizzles(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemScoreSteal)

	// Forcibly drop player3's connection from the room (simulate disconnect)
	// while keeping them in gameState.Players (per Story 5.2 spec — players
	// remain in game state during reconnect window).
	r.mu.Lock()
	if conn, ok := r.players["player3"]; ok {
		conn.Close()
		delete(r.players, "player3")
	}
	r.mu.Unlock()

	sendItemDeploy(t, r, "host-hash", game.ItemScoreSteal, "player3")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionItemFizzled {
		t.Fatalf("expected item.fizzled, got %q", msg.Action)
	}
	var payload protocol.ItemFizzledPayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Reason != "INVALID_TARGET" {
		t.Errorf("expected INVALID_TARGET, got %q", payload.Reason)
	}
}

func TestItemDeploy_GameNotPlayingReturnsError(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemShield)

	// Force the game phase to ended.
	r.mu.Lock()
	r.gameState.GamePhase = game.PhaseEnded
	r.mu.Unlock()

	sendItemDeploy(t, r, "host-hash", game.ItemShield, "")

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errPayload.Code != "GAME_NOT_PLAYING" {
		t.Errorf("expected GAME_NOT_PLAYING, got %q", errPayload.Code)
	}
}

func TestItemDeploy_UnknownItemActionReturnsError(t *testing.T) {
	r, cancel, serverConn1, _, _, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	giveHeldItem(t, r, "host-hash", game.ItemShield)

	// Send a bogus item.* action.
	innerMsg, _ := json.Marshal(protocol.Message{
		Action:  "item.bogus",
		Payload: json.RawMessage(`{}`),
	})
	r.SendAction(Action{
		Type:    "client_message",
		Player:  "host-hash",
		Payload: innerMsg,
	})

	msg := readMessage(t, serverConn1)
	if msg.Action != protocol.ActionError {
		t.Fatalf("expected error, got %q", msg.Action)
	}
	var errPayload protocol.ErrorPayload
	if err := json.Unmarshal(msg.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if errPayload.Code != "UNKNOWN_ACTION" {
		t.Errorf("expected UNKNOWN_ACTION, got %q", errPayload.Code)
	}
}

// --- Story 5.3: Offensive Item Effects Integration Tests ---

// drainItemDeployedFromAll consumes the item.deployed broadcast from all
// three test connections and returns the deployer's payload for inspection.
func drainItemDeployedFromAll(t *testing.T, conns ...*websocket.Conn) protocol.ItemDeployedPayload {
	t.Helper()
	var payload protocol.ItemDeployedPayload
	for i, conn := range conns {
		msg := readMessage(t, conn)
		if msg.Action != protocol.ActionItemDeployed {
			t.Fatalf("conn %d: expected item.deployed, got %q", i, msg.Action)
		}
		if i == 0 {
			if err := json.Unmarshal(msg.Payload, &payload); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
		}
	}
	return payload
}

func TestItemDeploy_BlueShellAppliesEffect(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	// Pre-load player3's score so we can verify the -3 deduction.
	r.mu.Lock()
	r.gameState.Players["player3"].Score = 10
	r.mu.Unlock()

	giveHeldItem(t, r, "host-hash", game.ItemBlueshell)
	sendItemDeploy(t, r, "host-hash", game.ItemBlueshell, "player3")

	payload := drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)

	if payload.EffectResult == nil {
		t.Fatal("expected EffectResult on item.deployed")
	}
	if payload.EffectResult.EffectType != game.ItemBlueshell {
		t.Errorf("EffectType: got %q", payload.EffectResult.EffectType)
	}
	if payload.EffectResult.ScoreChanges["player3"] != -3 {
		t.Errorf("expected ScoreChanges[player3] = -3, got %d", payload.EffectResult.ScoreChanges["player3"])
	}

	// Confirm server state was actually mutated.
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.Players["player3"].Score != 7 {
		t.Errorf("expected player3.Score = 7, got %d", r.gameState.Players["player3"].Score)
	}
	if !r.gameState.Players["player3"].OffHanded {
		t.Error("expected player3.OffHanded = true")
	}
	// Leaderboard broadcast should carry the off-handed flag too.
	var foundOff bool
	for _, e := range payload.Leaderboard {
		if e.DeviceIDHash == "player3" {
			for _, eff := range e.ActiveEffects {
				if eff == "off_handed" {
					foundOff = true
				}
			}
		}
	}
	if !foundOff {
		t.Error("expected leaderboard entry for player3 to include off_handed in ActiveEffects")
	}
}

func TestItemDeploy_ScoreStealTransfersPoints(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	r.mu.Lock()
	r.gameState.Players["host-hash"].Score = 4
	r.gameState.Players["player3"].Score = 12
	r.mu.Unlock()

	giveHeldItem(t, r, "host-hash", game.ItemScoreSteal)
	sendItemDeploy(t, r, "host-hash", game.ItemScoreSteal, "player3")

	payload := drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)
	if payload.EffectResult == nil {
		t.Fatal("expected EffectResult")
	}
	if payload.EffectResult.ScoreChanges["host-hash"] != 5 || payload.EffectResult.ScoreChanges["player3"] != -5 {
		t.Errorf("unexpected ScoreChanges: %v", payload.EffectResult.ScoreChanges)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.Players["host-hash"].Score != 9 {
		t.Errorf("expected host score 9, got %d", r.gameState.Players["host-hash"].Score)
	}
	if r.gameState.Players["player3"].Score != 7 {
		t.Errorf("expected player3 score 7, got %d", r.gameState.Players["player3"].Score)
	}
}

func TestItemDeploy_StreakBreakerResetsTargetStreak(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	r.mu.Lock()
	r.gameState.Players["player3"].Streak = 4
	r.mu.Unlock()

	giveHeldItem(t, r, "host-hash", game.ItemStreakBreaker)
	sendItemDeploy(t, r, "host-hash", game.ItemStreakBreaker, "player3")

	payload := drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)
	if payload.EffectResult == nil || payload.EffectResult.StreakChanges["player3"] != -4 {
		t.Errorf("expected streak change -4, got %+v", payload.EffectResult)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.Players["player3"].Streak != 0 {
		t.Errorf("expected player3 streak 0, got %d", r.gameState.Players["player3"].Streak)
	}
}

func TestItemDeploy_ReverseSwapsScores(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	r.mu.Lock()
	r.gameState.Players["host-hash"].Score = 3
	r.gameState.Players["player3"].Score = 17
	r.mu.Unlock()

	giveHeldItem(t, r, "host-hash", game.ItemReverse)
	sendItemDeploy(t, r, "host-hash", game.ItemReverse, "player3")

	drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)

	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.Players["host-hash"].Score != 17 {
		t.Errorf("expected host 17, got %d", r.gameState.Players["host-hash"].Score)
	}
	if r.gameState.Players["player3"].Score != 3 {
		t.Errorf("expected player3 3, got %d", r.gameState.Players["player3"].Score)
	}
}

func TestItemDeploy_TrapCardArmsAndOverwrites(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, _ := setupStartedThreePlayerRoom(t)
	defer cancel()

	// First trap by host.
	giveHeldItem(t, r, "host-hash", game.ItemTrapCard)
	sendItemDeploy(t, r, "host-hash", game.ItemTrapCard, "")
	drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)

	r.mu.RLock()
	if r.gameState.ActiveTrapCard == nil || r.gameState.ActiveTrapCard.DeployerHash != "host-hash" {
		r.mu.RUnlock()
		t.Fatalf("expected host trap, got %+v", r.gameState.ActiveTrapCard)
	}
	r.mu.RUnlock()

	// Second trap by player3 should overwrite.
	giveHeldItem(t, r, "player3", game.ItemTrapCard)
	sendItemDeploy(t, r, "player3", game.ItemTrapCard, "")
	drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)

	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.ActiveTrapCard == nil || r.gameState.ActiveTrapCard.DeployerHash != "player3" {
		t.Errorf("expected player3 trap after overwrite, got %+v", r.gameState.ActiveTrapCard)
	}
}

func TestItemDeploy_TrapCardFiresOnNextMissBroadcast(t *testing.T) {
	r, cancel, serverConn1, serverConn2, serverConn3, refereeHash := setupStartedThreePlayerRoom(t)
	defer cancel()

	// Explicit setup preconditions — guard against future helper changes
	// that could silently invert the test invariants (Story 5.3 review
	// fix #13). The test assumes:
	//   - Host (host-hash) is the current shooter on round 1.
	//   - Player3 is the trap deployer; must NOT be referee or shooter so
	//     the trap is armed BEFORE host's miss is processed.
	r.mu.RLock()
	if got := r.gameState.CurrentShooterDeviceIDHash(); got != "host-hash" {
		r.mu.RUnlock()
		t.Fatalf("precondition: expected current shooter 'host-hash', got %q", got)
	}
	if r.gameState.Players["player3"].IsReferee {
		r.mu.RUnlock()
		t.Fatal("precondition: player3 must not be referee for this test")
	}
	if "player3" == r.gameState.CurrentShooterDeviceIDHash() {
		r.mu.RUnlock()
		t.Fatal("precondition: player3 must not be the current shooter")
	}
	if refereeHash == "host-hash" {
		r.mu.RUnlock()
		t.Fatal("precondition: referee must not be the host (would prevent host from being shooter)")
	}
	r.mu.RUnlock()

	// Player3 deploys trap. (Host is current shooter; deployer must be a
	// non-referee non-shooter so the trap is set BEFORE the host's miss.)
	giveHeldItem(t, r, "player3", game.ItemTrapCard)
	sendItemDeploy(t, r, "player3", game.ItemTrapCard, "")
	drainItemDeployedFromAll(t, serverConn1, serverConn2, serverConn3)

	// Referee confirms the host's missed shot — should trigger the trap.
	sendConfirmShot(t, r, refereeHash, "missed")

	// Drain turn_complete from all 3 connections; check the trap fields.
	var captured *protocol.TurnCompletePayload
	for i, conn := range []*websocket.Conn{serverConn1, serverConn2, serverConn3} {
		msg := readMessage(t, conn)
		if msg.Action != protocol.ActionGameTurnComplete {
			t.Fatalf("conn %d: expected game.turn_complete, got %q", i, msg.Action)
		}
		if i == 0 {
			var p protocol.TurnCompletePayload
			if err := json.Unmarshal(msg.Payload, &p); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			captured = &p
		}
	}

	if captured == nil {
		t.Fatal("no turn_complete captured")
	}
	if !captured.TrapCardActivated {
		t.Error("expected TrapCardActivated true")
	}
	if captured.TrapCardDeployerHash != "player3" {
		t.Errorf("expected deployer player3, got %q", captured.TrapCardDeployerHash)
	}
	if captured.Punishment == nil || captured.Punishment.Tier != game.TierSpicy {
		t.Errorf("expected spicy-tier punishment from trap, got %+v", captured.Punishment)
	}

	// Trap should now be cleared on the server.
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.gameState.ActiveTrapCard != nil {
		t.Error("expected ActiveTrapCard to be cleared after firing")
	}
}
