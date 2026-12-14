package match

import (
	"fmt"
	"strings"
	"time"

	"seesharpsi/web_roguelike/game"
)

// Join adds a lobby participant or reconnects an existing username.
func (r *Registry) Join(code, sessionID, username string) (Snapshot, error) {
	if sessionID == "" {
		return Snapshot{}, ErrNotMember
	}
	usernameKey, displayName, err := normalizeUsername(username)
	if err != nil {
		return Snapshot{}, err
	}
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, ErrClosed
	}

	bound := room.participantForSessionLocked(sessionID)
	if playerID, exists := room.usernameIndex[usernameKey]; exists {
		member := room.players[playerID]
		if bound != nil && bound.id != member.id {
			return Snapshot{}, ErrAlreadyInRoom
		}
		changed := false
		if member.activeSessionID != sessionID {
			member.activeSessionID = sessionID
			changed = true
		}
		if changed {
			room.revision++
			room.notifyChangedLocked()
		}
		room.lastActivity = time.Now()
		return room.snapshotLocked(member), nil
	}
	if room.status != Lobby {
		return Snapshot{}, ErrGameStarted
	}
	if bound != nil {
		return Snapshot{}, ErrAlreadyInRoom
	}
	if len(room.players) >= MaxPlayers {
		return Snapshot{}, ErrRoomFull
	}

	playerID, err := newPlayerID()
	if err != nil {
		return Snapshot{}, fmt.Errorf("generate player ID: %w", err)
	}
	player := game.Player{}
	player.Generate_player()
	player.Position = room.world.StartPos
	member := &participant{
		id:              playerID,
		username:        displayName,
		usernameKey:     usernameKey,
		player:          player,
		activeSessionID: sessionID,
	}
	room.players[playerID] = member
	room.usernameIndex[usernameKey] = playerID
	room.revision++
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	return room.snapshotLocked(member), nil
}

// Snapshot returns an authorized, deeply independent view of a match.
func (r *Registry) Snapshot(code, sessionID string) (Snapshot, error) {
	snapshot, _, err := r.Watch(code, sessionID)
	return snapshot, err
}

// Watch returns an authorized snapshot and the broadcast channel for its next
// revision. Snapshot and channel are captured atomically under the match lock.
func (r *Registry) Watch(code, sessionID string) (Snapshot, <-chan struct{}, error) {
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, nil, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, nil, ErrClosed
	}
	viewer := room.participantForSessionLocked(sessionID)
	if viewer == nil {
		return Snapshot{}, nil, ErrNotMember
	}
	room.lastActivity = time.Now()
	if room.changed == nil {
		room.changed = make(chan struct{})
	}
	return room.snapshotLocked(viewer), room.changed, nil
}

// Touch refreshes room activity for the session-bound participant without
// advancing the revision or notifying watchers.
func (r *Registry) Touch(code, sessionID string) error {
	room, err := r.room(code)
	if err != nil {
		return err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return ErrClosed
	}
	if room.participantForSessionLocked(sessionID) == nil {
		return ErrNotMember
	}
	room.lastActivity = time.Now()
	return nil
}

// Start transitions a host-owned lobby to active play.
func (r *Registry) Start(code, sessionID string) (Snapshot, error) {
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, ErrClosed
	}
	viewer := room.participantForSessionLocked(sessionID)
	if viewer == nil {
		return Snapshot{}, ErrNotMember
	}
	if viewer.id != room.hostPlayerID {
		return Snapshot{}, ErrNotHost
	}
	if room.status == Active {
		room.lastActivity = time.Now()
		return room.snapshotLocked(viewer), nil
	}
	if room.status != Lobby {
		return Snapshot{}, ErrGameStarted
	}
	room.status = Active
	room.revision++
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	return room.snapshotLocked(viewer), nil
}

// Move moves the session-bound participant through a traversable adjacent wall.
func (r *Registry) Move(code, sessionID, direction string) (Snapshot, error) {
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, ErrClosed
	}
	viewer := room.participantForSessionLocked(sessionID)
	if viewer == nil {
		return Snapshot{}, ErrNotMember
	}
	if room.status != Active {
		return Snapshot{}, ErrNotActive
	}

	direction = strings.ToLower(strings.TrimSpace(direction))
	position := viewer.player.Position
	currentRoom := room.world.Rooms[position]
	if currentRoom == nil {
		return Snapshot{}, ErrInvalidMove
	}
	possibleMoves := room.world.GetPossibleMoves(position)
	var option game.MoveOption
	target := position
	switch direction {
	case "north":
		option = possibleMoves.North
		target.Y++
	case "south":
		option = possibleMoves.South
		target.Y--
	case "east":
		option = possibleMoves.East
		target.X++
	case "west":
		option = possibleMoves.West
		target.X--
	default:
		return Snapshot{}, ErrInvalidMove
	}
	if !option.Possible || room.world.Rooms[target] == nil {
		return Snapshot{}, ErrInvalidMove
	}

	viewer.player.Position = target
	room.world.Explored[target] = room.world.Rooms[target]
	room.revision++
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	return room.snapshotLocked(viewer), nil
}

// Finish marks active play finished. Only the host may finish a match.
func (r *Registry) Finish(code, sessionID string) (Snapshot, error) {
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, ErrClosed
	}
	viewer := room.participantForSessionLocked(sessionID)
	if viewer == nil {
		return Snapshot{}, ErrNotMember
	}
	if viewer.id != room.hostPlayerID {
		return Snapshot{}, ErrNotHost
	}
	if room.status != Active {
		return Snapshot{}, ErrNotActive
	}
	room.status = Finished
	room.revision++
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	return room.snapshotLocked(viewer), nil
}

// Leave explicitly abandons the participant bound to sessionID.
func (r *Registry) Leave(code, sessionID string) error {
	room, err := r.room(code)
	if err != nil {
		return err
	}
	room.mutex.Lock()
	if room.status == Closed {
		room.mutex.Unlock()
		return ErrClosed
	}
	member := room.participantForSessionLocked(sessionID)
	if member == nil {
		room.mutex.Unlock()
		return ErrNotMember
	}
	delete(room.players, member.id)
	delete(room.usernameIndex, member.usernameKey)
	room.revision++

	closed := false
	if member.id == room.hostPlayerID {
		if len(room.players) == 0 {
			room.status = Closed
			room.hostPlayerID = ""
			closed = true
		} else {
			room.hostPlayerID = room.firstPlayerIDLocked()
		}
	} else if len(room.players) == 0 {
		room.status = Closed
		room.hostPlayerID = ""
		closed = true
	}
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	room.mutex.Unlock()
	if closed {
		r.removeIfSame(room.code, room)
	}
	return nil
}

func (room *match) firstPlayerIDLocked() string {
	var firstBound, firstAny *participant
	for _, member := range room.players {
		if firstAny == nil || member.usernameKey < firstAny.usernameKey {
			firstAny = member
		}
		if member.activeSessionID == "" {
			continue
		}
		if firstBound == nil || member.usernameKey < firstBound.usernameKey {
			firstBound = member
		}
	}
	if firstBound != nil {
		return firstBound.id
	}
	if firstAny == nil {
		return ""
	}
	return firstAny.id
}
