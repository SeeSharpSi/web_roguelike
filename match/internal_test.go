package match

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestTouchRefreshesIdleActivityWithoutChangingRevisionOrChannel(t *testing.T) {
	registry, code := notificationFixture()
	room := registry.rooms[code]
	stale := time.Now().Add(-2 * time.Hour)
	room.mutex.Lock()
	room.lastActivity = stale
	revision := room.revision
	changed := room.changed
	room.mutex.Unlock()

	if err := registry.Touch(code, "host-session"); err != nil {
		t.Fatal(err)
	}
	room.mutex.Lock()
	refreshed := room.lastActivity
	revisionAfter := room.revision
	changedAfter := room.changed
	room.mutex.Unlock()
	if !refreshed.After(stale) {
		t.Fatalf("Touch did not refresh lastActivity: got %v, want after %v", refreshed, stale)
	}
	if revisionAfter != revision {
		t.Fatalf("Touch changed revision from %d to %d", revision, revisionAfter)
	}
	if changedAfter != changed {
		t.Fatal("Touch replaced the broadcast channel")
	}

	registry.Cleanup(time.Now(), time.Hour)
	if _, _, err := registry.Watch(code, "host-session"); err != nil {
		t.Fatalf("touched room was cleaned up as idle: %v", err)
	}

	if err := registry.Touch(code, "stranger"); !errors.Is(err, ErrNotMember) {
		t.Fatalf("Touch stranger error = %v, want ErrNotMember", err)
	}

	closedCode := "CLOSED"
	closedRoom := &match{
		changed:       make(chan struct{}),
		code:          closedCode,
		status:        Closed,
		players:       map[string]*participant{},
		usernameIndex: map[string]string{},
	}
	registry.mutex.Lock()
	registry.rooms[closedCode] = closedRoom
	registry.mutex.Unlock()
	if err := registry.Touch(closedCode, "host-session"); !errors.Is(err, ErrClosed) {
		t.Fatalf("Touch closed room error = %v, want ErrClosed", err)
	}
}

func TestTotalRoomLimitRejectsCreate(t *testing.T) {
	registry := &Registry{rooms: make(map[string]*match, MaxRooms)}
	for i := 0; i < MaxRooms; i++ {
		code := fmt.Sprintf("R%05d", i)
		registry.rooms[code] = &match{
			code:           code,
			ownerSessionID: fmt.Sprintf("owner-%02d", i/MaxRoomsPerSession),
		}
	}
	if _, err := registry.Create("fresh-session", "Fresh"); !errors.Is(err, ErrRoomLimit) {
		t.Fatalf("Create at total room limit error = %v, want ErrRoomLimit", err)
	}
	if len(registry.rooms) != MaxRooms {
		t.Fatalf("room count after rejected create = %d, want %d", len(registry.rooms), MaxRooms)
	}
	delete(registry.rooms, "R00000")
	if _, err := registry.Create("fresh-session", "Fresh"); err != nil {
		t.Fatalf("Create after freeing a total room slot failed: %v", err)
	}
	if len(registry.rooms) != MaxRooms {
		t.Fatalf("room count after accepted create = %d, want %d", len(registry.rooms), MaxRooms)
	}
}

func TestFirstPlayerIDLockedPrefersBoundParticipant(t *testing.T) {
	room := &match{
		players: map[string]*participant{
			"a": {id: "a", usernameKey: "a", activeSessionID: ""},
			"b": {id: "b", usernameKey: "b", activeSessionID: "session-b"},
			"c": {id: "c", usernameKey: "c", activeSessionID: "session-c"},
		},
	}
	if got := room.firstPlayerIDLocked(); got != "b" {
		t.Fatalf("firstPlayerIDLocked with bound b and c = %q, want b", got)
	}
	room.players["b"].activeSessionID = ""
	if got := room.firstPlayerIDLocked(); got != "c" {
		t.Fatalf("firstPlayerIDLocked with bound c only = %q, want c", got)
	}
	room.players["c"].activeSessionID = ""
	if got := room.firstPlayerIDLocked(); got != "a" {
		t.Fatalf("firstPlayerIDLocked with no bound participants = %q, want a", got)
	}
}

func TestLeaveTransfersHostToBoundRemainingParticipant(t *testing.T) {
	registry := NewRegistry()
	host, err := registry.Create("host-session", "Host")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Join(host.Code, "member-a-session", "A"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Join(host.Code, "member-b-session", "B"); err != nil {
		t.Fatal(err)
	}
	room := registry.rooms[host.Code]
	room.mutex.Lock()
	for _, member := range room.players {
		if member.usernameKey == "a" {
			member.activeSessionID = ""
		}
	}
	room.mutex.Unlock()

	if err := registry.Leave(host.Code, "host-session"); err != nil {
		t.Fatal(err)
	}
	remaining, err := registry.Snapshot(host.Code, "member-b-session")
	if err != nil {
		t.Fatal(err)
	}
	if remaining.HostPlayerID != remaining.Viewer.ID {
		t.Fatalf("host transferred to %q, want bound remaining participant %q", remaining.HostPlayerID, remaining.Viewer.ID)
	}
}
