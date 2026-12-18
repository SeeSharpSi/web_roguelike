package match

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	mathrand "math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"seesharpsi/web_roguelike/game"
)

type Status string

const (
	Lobby    Status = "lobby"
	Active   Status = "active"
	Finished Status = "finished"
	Closed   Status = "closed"

	MaxPlayers = 8

	MaxRooms           = 500
	MaxRoomsPerSession = 20
)

var (
	ErrRoomNotFound    = errors.New("room not found")
	ErrNotMember       = errors.New("session is not an active room member")
	ErrInvalidUsername = errors.New("username must contain 1 to 32 non-control characters")
	ErrRoomFull        = errors.New("room is full")
	ErrGameStarted     = errors.New("game has already started; new players cannot join")
	ErrNotHost         = errors.New("only the host can perform this action")
	ErrNotActive       = errors.New("game is not active")
	ErrClosed          = errors.New("room is closed")
	ErrAlreadyInRoom   = errors.New("session already controls another player in this room")
	ErrRoomLimit       = errors.New("room limit reached")
)

type ParticipantView struct {
	ID                string
	Username          string
	Seat              int
	Player            game.Player
	Locked            bool
	LastActionOutcome string
	LastActionRound   int
	ObjectiveComplete bool
	Winner            bool
}

type Snapshot struct {
	Code         string
	Status       Status
	HostPlayerID string
	Players      []ParticipantView
	Viewer       ParticipantView
	World        game.Map
	Revision     uint64
	Moves        game.PossibleMoves
	Round        int
	MaxRounds    int
	Log          []string
	Noise        map[game.Pos]int
	Intruders    []game.Enemy
	ArmedCharges []ArmedCharge
	EndReason    string
}

type Registry struct {
	mutex sync.Mutex
	rooms map[string]*match

	seeded  bool
	seedMu  sync.Mutex
	seedRng *mathrand.Rand
}

type match struct {
	mutex          sync.Mutex
	changed        chan struct{}
	code           string
	ownerSessionID string
	status         Status
	hostPlayerID   string
	players        map[string]*participant
	usernameIndex  map[string]string
	world          game.Map
	rng            *mathrand.Rand
	revision       uint64
	lastActivity   time.Time
	round          int
	maxRounds      int
	noise          map[game.Pos]int
	log            []string
	intruders      []game.Enemy
	armedCharges   []ArmedCharge
	endReason      string
}

type participant struct {
	id                string
	username          string
	usernameKey       string
	Seat              int
	player            game.Player
	activeSessionID   string
	locked            *Action
	lastOutcome       string
	lastOutcomeRound  int
	objectiveComplete bool
	winner            bool
}

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewRegistry creates an empty in-memory match registry.
func NewRegistry() *Registry {
	return &Registry{rooms: make(map[string]*match)}
}

// NewSeededRegistry creates an empty in-memory match registry whose room codes,
// map generation, character generation, and role assignment are deterministic
// for the given seed. It is intended for local dev servers and reproducible
// playtests; production uses NewRegistry.
func NewSeededRegistry(seed uint64) *Registry {
	return &Registry{
		rooms:   make(map[string]*match),
		seeded:  true,
		seedRng: newSeededRand(seed),
	}
}

func newSeededRand(seed uint64) *mathrand.Rand {
	return mathrand.New(mathrand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

func (r *Registry) nextSeededSeed() (uint64, bool) {
	if r == nil || !r.seeded || r.seedRng == nil {
		return 0, false
	}
	r.seedMu.Lock()
	defer r.seedMu.Unlock()
	return r.seedRng.Uint64(), true
}

func (r *Registry) nextRoomCode() (string, error) {
	if r == nil || !r.seeded || r.seedRng == nil {
		return newRoomCode()
	}
	r.seedMu.Lock()
	defer r.seedMu.Unlock()
	var code [6]byte
	for i := range code {
		code[i] = codeAlphabet[r.seedRng.IntN(len(codeAlphabet))]
	}
	return string(code[:]), nil
}

// NormalizeCode trims surrounding whitespace and uppercases a room code.
func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func normalizeUsername(username string) (key, display string, err error) {
	display = strings.TrimSpace(username)
	runeCount := 0
	for _, r := range display {
		runeCount++
		if unicode.IsControl(r) {
			return "", "", ErrInvalidUsername
		}
	}
	if runeCount < 1 || runeCount > 32 {
		return "", "", ErrInvalidUsername
	}
	return strings.ToLower(display), display, nil
}

func newPlayerID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return "p_" + hex.EncodeToString(bytes), nil
}

func newRoomCode() (string, error) {
	var code [6]byte
	alphabetSize := big.NewInt(int64(len(codeAlphabet)))
	for i := range code {
		index, err := rand.Int(rand.Reader, alphabetSize)
		if err != nil {
			return "", err
		}
		code[i] = codeAlphabet[index.Int64()]
	}
	return string(code[:]), nil
}

func (r *Registry) room(code string) (*match, error) {
	code = NormalizeCode(code)
	r.mutex.Lock()
	room := r.rooms[code]
	r.mutex.Unlock()
	if room == nil {
		return nil, ErrRoomNotFound
	}
	return room, nil
}

func (r *Registry) removeIfSame(code string, room *match) {
	r.mutex.Lock()
	if r.rooms[code] == room {
		delete(r.rooms, code)
	}
	r.mutex.Unlock()
}

// Create creates a lobby and adds its creator as host.
func (r *Registry) Create(sessionID, username string) (Snapshot, error) {
	if sessionID == "" {
		return Snapshot{}, ErrNotMember
	}
	usernameKey, displayName, err := normalizeUsername(username)
	if err != nil {
		return Snapshot{}, err
	}

	world := game.Map{}
	player := game.Player{}
	var roomRng *mathrand.Rand
	if seed, ok := r.nextSeededSeed(); ok {
		generationRng := newSeededRand(seed)
		world.Generate_map(generationRng)
		player.Generate_player(generationRng)
		roomRng = newSeededRand(seed ^ 0xa5a5a5a5a5a5a5a5)
	} else {
		world.Generate_map()
		player.Generate_player()
	}
	player.Position = world.StartPos
	playerID, err := newPlayerID()
	if err != nil {
		return Snapshot{}, fmt.Errorf("generate player ID: %w", err)
	}
	now := time.Now()
	member := &participant{
		id:              playerID,
		username:        displayName,
		usernameKey:     usernameKey,
		Seat:            1,
		player:          player,
		activeSessionID: sessionID,
	}

	for {
		code, err := r.nextRoomCode()
		if err != nil {
			return Snapshot{}, fmt.Errorf("generate room code: %w", err)
		}
		room := &match{
			code:           code,
			ownerSessionID: sessionID,
			changed:        make(chan struct{}),
			status:         Lobby,
			hostPlayerID:   playerID,
			players:        map[string]*participant{playerID: member},
			usernameIndex:  map[string]string{usernameKey: playerID},
			world:          world,
			rng:            roomRng,
			revision:       1,
			lastActivity:   now,
		}

		r.mutex.Lock()
		if _, collision := r.rooms[code]; collision {
			r.mutex.Unlock()
			continue
		}
		if len(r.rooms) >= MaxRooms {
			r.mutex.Unlock()
			return Snapshot{}, ErrRoomLimit
		}
		owned := 0
		for _, existing := range r.rooms {
			if existing.ownerSessionID != sessionID {
				continue
			}
			owned++
			if owned >= MaxRoomsPerSession {
				r.mutex.Unlock()
				return Snapshot{}, ErrRoomLimit
			}
		}
		r.rooms[code] = room
		r.mutex.Unlock()

		room.mutex.Lock()
		snapshot := room.snapshotLocked(member)
		room.mutex.Unlock()
		return snapshot, nil
	}
}

func (room *match) participantForSessionLocked(sessionID string) *participant {
	if sessionID == "" {
		return nil
	}
	for _, member := range room.players {
		if member.activeSessionID == sessionID {
			return member
		}
	}
	return nil
}

// notifyChangedLocked wakes watchers of the current revision and prepares the
// broadcast channel for the next revision. The caller must hold room.mutex.
func (room *match) notifyChangedLocked() {
	if room.changed == nil {
		room.changed = make(chan struct{})
	}
	close(room.changed)
	room.changed = make(chan struct{})
}

func (room *match) orderedParticipantsLocked() []*participant {
	ordered := make([]*participant, 0, len(room.players))
	for _, member := range room.players {
		ordered = append(ordered, member)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Seat != ordered[j].Seat {
			return ordered[i].Seat < ordered[j].Seat
		}
		if ordered[i].usernameKey != ordered[j].usernameKey {
			return ordered[i].usernameKey < ordered[j].usernameKey
		}
		return ordered[i].id < ordered[j].id
	})
	return ordered
}

func (room *match) nextSeatLocked() int {
	used := make([]bool, MaxPlayers+1)
	for _, member := range room.players {
		if member.Seat >= 1 && member.Seat <= MaxPlayers {
			used[member.Seat] = true
		}
	}
	for seat := 1; seat <= MaxPlayers; seat++ {
		if !used[seat] {
			return seat
		}
	}
	return len(room.players) + 1
}

func clonePlayer(player game.Player) game.Player {
	cloned := player
	if player.Inventory != nil {
		cloned.Inventory = make([]game.Item, len(player.Inventory))
		copy(cloned.Inventory, player.Inventory)
	}
	return cloned
}

func (room *match) participantViewLocked(member, viewer *participant) ParticipantView {
	player := clonePlayer(member.player)
	revive := room.status == Finished
	if member.id != viewer.id && !revive {
		player.Role = game.Role{}
		player.FoundKeycard = false
		player.IntrudersKilled = 0
	}
	view := ParticipantView{
		ID:       member.id,
		Username: member.username,
		Seat:     member.Seat,
		Player:   player,
		Locked:   member.locked != nil,
	}
	if member.id == viewer.id {
		view.LastActionOutcome = member.lastOutcome
		view.LastActionRound = member.lastOutcomeRound
	}
	if revive {
		view.ObjectiveComplete = member.objectiveComplete
		view.Winner = member.winner
	}
	return view
}

func (room *match) snapshotLocked(viewer *participant) Snapshot {
	ordered := room.orderedParticipantsLocked()
	players := make([]ParticipantView, 0, len(ordered))
	for _, member := range ordered {
		players = append(players, room.participantViewLocked(member, viewer))
	}

	noise := make(map[game.Pos]int)
	for pos, amount := range room.noise {
		if _, explored := room.world.Explored[pos]; explored {
			noise[pos] = amount
		}
	}
	intruders := make([]game.Enemy, 0, len(room.intruders))
	for _, intruder := range room.intruders {
		if !intruder.Alive {
			continue
		}
		if _, explored := room.world.Explored[intruder.Position]; explored {
			view := intruder
			if view.Type == game.EnemyCyborg {
				view.DisguiseSeat = room.cyborgDisplaySeatLocked(intruder, viewer.Seat)
			} else {
				view.DisguiseSeat = 0
			}
			view.AlternateDisguiseSeat = 0
			intruders = append(intruders, view)
		}
	}
	var logCopy []string
	if room.log != nil {
		logCopy = make([]string, len(room.log))
		copy(logCopy, room.log)
	}
	var armedCharges []ArmedCharge
	if room.armedCharges != nil {
		armedCharges = make([]ArmedCharge, len(room.armedCharges))
		copy(armedCharges, room.armedCharges)
	}
	return Snapshot{
		Code:         room.code,
		Status:       room.status,
		HostPlayerID: room.hostPlayerID,
		Players:      players,
		Viewer:       room.participantViewLocked(viewer, viewer),
		World:        cloneMap(room.world),
		Revision:     room.revision,
		Moves:        room.world.GetPossibleMoves(viewer.player.Position),
		Round:        room.round,
		MaxRounds:    room.maxRounds,
		Log:          logCopy,
		Noise:        noise,
		Intruders:    intruders,
		ArmedCharges: armedCharges,
		EndReason:    room.endReason,
	}
}

// cyborgDisplaySeatLocked resolves the player seat a cyborg should look like
// for viewerSeat. The chosen seat must belong to a current participant and must
// never match the viewer's own seat.
func (room *match) cyborgDisplaySeatLocked(enemy game.Enemy, viewerSeat int) int {
	if enemy.Type != game.EnemyCyborg {
		return 0
	}
	seatExists := func(seat int) bool {
		for _, member := range room.players {
			if member.Seat == seat {
				return true
			}
		}
		return false
	}
	baseSeat := enemy.DisguiseSeat
	if !seatExists(baseSeat) {
		baseSeat = 0
		for _, member := range room.orderedParticipantsLocked() {
			if member.Seat > 0 && (baseSeat == 0 || member.Seat < baseSeat) {
				baseSeat = member.Seat
			}
		}
	}
	if baseSeat == 0 {
		return 0
	}
	if viewerSeat != baseSeat {
		return baseSeat
	}
	if alt := enemy.AlternateDisguiseSeat; alt != 0 && alt != baseSeat && seatExists(alt) {
		return alt
	}
	for _, member := range room.orderedParticipantsLocked() {
		if member.Seat != viewerSeat {
			return member.Seat
		}
	}
	return 0
}

func cloneMap(source game.Map) game.Map {
	clones := make(map[*game.Room]*game.Room)
	cloneRoom := func(source *game.Room) *game.Room {
		if source == nil {
			return nil
		}
		if existing, ok := clones[source]; ok {
			return existing
		}
		copied := *source
		if source.Items != nil {
			copied.Items = make([]game.Item, len(source.Items))
			copy(copied.Items, source.Items)
		}
		clones[source] = &copied
		return &copied
	}

	cloned := game.Map{
		Width:    source.Width,
		Length:   source.Length,
		StartPos: source.StartPos,
	}
	if source.Rooms != nil {
		cloned.Rooms = make(map[game.Pos]*game.Room, len(source.Rooms))
		for pos, room := range source.Rooms {
			cloned.Rooms[pos] = cloneRoom(room)
		}
	}
	if source.Explored != nil {
		cloned.Explored = make(map[game.Pos]*game.Room, len(source.Explored))
		for pos, room := range source.Explored {
			cloned.Explored[pos] = cloneRoom(room)
		}
	}
	return cloned
}

// Cleanup closes and removes matches idle for at least maxIdle.
func (r *Registry) Cleanup(now time.Time, maxIdle time.Duration) {
	type entry struct {
		code string
		room *match
	}
	r.mutex.Lock()
	entries := make([]entry, 0, len(r.rooms))
	for code, room := range r.rooms {
		entries = append(entries, entry{code: code, room: room})
	}
	r.mutex.Unlock()

	for _, entry := range entries {
		entry.room.mutex.Lock()
		idle := entry.room.status != Closed && now.Sub(entry.room.lastActivity) >= maxIdle
		if idle {
			entry.room.status = Closed
			entry.room.revision++
			entry.room.notifyChangedLocked()
		}
		entry.room.mutex.Unlock()
		if idle {
			r.removeIfSame(entry.code, entry.room)
		}
	}
}
