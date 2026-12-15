package match

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"seesharpsi/web_roguelike/game"
)

func mvpOpenRoom() *game.Room {
	return &game.Room{
		NWall: game.Wall{Type: game.WallEmpty},
		SWall: game.Wall{Type: game.WallEmpty},
		EWall: game.Wall{Type: game.WallEmpty},
		WWall: game.Wall{Type: game.WallEmpty},
	}
}

func mvpGridWorld(width, height int, start game.Pos) game.Map {
	rooms := make(map[game.Pos]*game.Room, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			rooms[game.Pos{X: x, Y: y}] = mvpOpenRoom()
		}
	}
	return game.Map{
		Width:    width,
		Length:   height,
		StartPos: start,
		Rooms:    rooms,
		Explored: map[game.Pos]*game.Room{start: rooms[start]},
	}
}

func mvpLobbyFixture(t *testing.T, count int, world game.Map) (*Registry, *match, []*participant, []string) {
	t.Helper()
	room := &match{
		changed:       make(chan struct{}),
		code:          "TEST01",
		status:        Lobby,
		players:       make(map[string]*participant, count),
		usernameIndex: make(map[string]string, count),
		world:         world,
		revision:      1,
		lastActivity:  time.Now(),
		noise:         make(map[game.Pos]int),
	}
	participants := make([]*participant, 0, count)
	sessions := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		id := fmt.Sprintf("p%d", i)
		username := fmt.Sprintf("Player %d", i)
		key := fmt.Sprintf("player %d", i)
		session := fmt.Sprintf("s%d", i)
		member := &participant{
			id:              id,
			username:        username,
			usernameKey:     key,
			Seat:            i,
			activeSessionID: session,
			player: game.Player{
				Name:     fmt.Sprintf("Character %d", i),
				Alive:    true,
				Health:   100,
				Strength: 1,
				Stamina:  100,
				Position: world.StartPos,
			},
		}
		room.players[id] = member
		room.usernameIndex[key] = id
		if i == 1 {
			room.hostPlayerID = id
		}
		participants = append(participants, member)
		sessions = append(sessions, session)
	}
	registry := &Registry{rooms: map[string]*match{"TEST01": room}}
	return registry, room, participants, sessions
}

func mvpActiveFixture(t *testing.T, count int, world game.Map) (*Registry, *match, []*participant, []string) {
	t.Helper()
	registry, room, participants, sessions := mvpLobbyFixture(t, count, world)
	room.status = Active
	room.round = 1
	room.maxRounds = DefaultMaxRounds
	room.noise = make(map[game.Pos]int)
	room.log = nil
	for _, member := range participants {
		member.player.Role = game.Role{Kind: game.RoleSurvive}
	}
	return registry, room, participants, sessions
}

func mvpSubmit(t *testing.T, registry *Registry, session string, action Action) Snapshot {
	t.Helper()
	snapshot, err := registry.SubmitAction("TEST01", session, action)
	if err != nil {
		t.Fatalf("SubmitAction(%+v) error: %v", action, err)
	}
	return snapshot
}

func mvpFindPlayer(t *testing.T, snapshot Snapshot, id string) ParticipantView {
	t.Helper()
	for _, player := range snapshot.Players {
		if player.ID == id {
			return player
		}
	}
	t.Fatalf("player %q missing from snapshot", id)
	return ParticipantView{}
}

func TestStartAssignsRolesSpawnsIntrudersAndInitializesRound(t *testing.T) {
	expectedCorners := []game.Pos{{X: 0, Y: 0}, {X: 0, Y: 2}, {X: 2, Y: 0}, {X: 2, Y: 2}}
	for count := 1; count <= 8; count++ {
		world := mvpGridWorld(3, 3, game.Pos{X: 1, Y: 1})
		registry, room, participants, sessions := mvpLobbyFixture(t, count, world)
		lobby, err := registry.Snapshot("TEST01", sessions[0])
		if err != nil {
			t.Fatal(err)
		}
		if lobby.Viewer.Player.Role != (game.Role{}) {
			t.Fatalf("count %d: lobby viewer role = %+v, want zero", count, lobby.Viewer.Player.Role)
		}
		for _, member := range participants {
			if member.player.Role != (game.Role{}) {
				t.Fatalf("count %d: join assigned role before Start: %+v", count, member.player.Role)
			}
		}

		started, err := registry.Start("TEST01", sessions[0])
		if err != nil {
			t.Fatal(err)
		}
		if started.Status != Active || started.Round != 1 || started.MaxRounds != DefaultMaxRounds {
			t.Fatalf("count %d: started status=%v round=%d max=%d", count, started.Status, started.Round, started.MaxRounds)
		}
		if len(started.Log) < 2 || started.Log[0] != "Game started." || started.Log[1] != "Round 1 begins." {
			t.Fatalf("count %d: start log = %v", count, started.Log)
		}

		expectedIntruders := 1 + (count-1)/2
		if len(room.intruders) != expectedIntruders {
			t.Fatalf("count %d: intruder count = %d, want %d", count, len(room.intruders), expectedIntruders)
		}
		seenPositions := map[game.Pos]bool{}
		for i, intruder := range room.intruders {
			if intruder.ID != fmt.Sprintf("intruder-%d", i+1) {
				t.Fatalf("count %d: intruder %d ID = %q", count, i, intruder.ID)
			}
			if !intruder.Alive {
				t.Fatalf("count %d: intruder %s spawned dead", count, intruder.ID)
			}
			if intruder.Position == world.StartPos {
				t.Fatalf("count %d: intruder %s spawned at start", count, intruder.ID)
			}
			if intruder.Position != expectedCorners[i] {
				t.Fatalf("count %d: intruder %d position = %+v, want %+v", count, i, intruder.Position, expectedCorners[i])
			}
			if seenPositions[intruder.Position] {
				t.Fatalf("count %d: duplicate intruder position %+v", count, intruder.Position)
			}
			seenPositions[intruder.Position] = true
		}

		seats := map[int]bool{}
		for _, member := range participants {
			seats[member.Seat] = true
			role := member.player.Role
			if role.Kind == "" {
				t.Fatalf("count %d seat %d missing role", count, member.Seat)
			}
			switch role.Kind {
			case game.RoleKillPlayer:
				if count < 2 {
					t.Fatalf("single player received kill player role")
				}
				if role.TargetSeat < 1 || role.TargetSeat == member.Seat {
					t.Fatalf("count %d seat %d has invalid target %d", count, member.Seat, role.TargetSeat)
				}
			case game.RoleKillIntruder, game.RoleExploreSector, game.RoleFindKeycard, game.RoleSurvive:
				if role.TargetSeat != 0 {
					t.Fatalf("count %d seat %d non-target role has target %d", count, member.Seat, role.TargetSeat)
				}
			default:
				t.Fatalf("count %d seat %d has unknown role %q", count, member.Seat, role.Kind)
			}
		}
		for _, member := range participants {
			if member.player.Role.Kind == game.RoleKillPlayer && !seats[member.player.Role.TargetSeat] {
				t.Fatalf("count %d seat %d targets missing seat %d", count, member.Seat, member.player.Role.TargetSeat)
			}
			if member.player.Role.Kind == game.RoleFindKeycard {
				found := false
				for pos, roomAt := range world.Rooms {
					if pos == world.StartPos {
						continue
					}
					for _, item := range roomAt.Items {
						if item.Type == game.ItemKeycard {
							found = true
						}
					}
				}
				if !found {
					t.Fatalf("count %d: FindKeycard role had no non-start keycard", count)
				}
			}
		}
	}
}

func TestEnsureKeycardPlacesFeasibleKeycardOnce(t *testing.T) {
	world := mvpGridWorld(3, 3, game.Pos{X: 1, Y: 1})
	_, room, participants, _ := mvpLobbyFixture(t, 2, world)
	participants[0].player.Role = game.Role{Kind: game.RoleFindKeycard}
	participants[1].player.Role = game.Role{Kind: game.RoleSurvive}
	room.ensureKeycardLocked()
	keycardCount := 0
	var keycardPos game.Pos
	for pos, roomAt := range world.Rooms {
		for _, item := range roomAt.Items {
			if item.Type == game.ItemKeycard {
				keycardCount++
				keycardPos = pos
			}
		}
	}
	if keycardCount != 1 {
		t.Fatalf("keycard count = %d, want 1", keycardCount)
	}
	if keycardPos == world.StartPos {
		t.Fatal("keycard placed in start room")
	}
	distance, reachable := room.shortestPassableDistanceLocked(world.StartPos, keycardPos)
	if !reachable || distance != 1 {
		t.Fatalf("keycard distance = %d, %v; want nearest reachable distance 1", distance, reachable)
	}
	if distance+1 > DefaultMaxRounds {
		t.Fatalf("keycard BFS distance + pickup action = %d exceeds %d rounds", distance+1, DefaultMaxRounds)
	}
	room.ensureKeycardLocked()
	keycardCount = 0
	for _, roomAt := range world.Rooms {
		for _, item := range roomAt.Items {
			if item.Type == game.ItemKeycard {
				keycardCount++
			}
		}
	}
	if keycardCount != 1 {
		t.Fatalf("second ensure duplicated keycard: count = %d", keycardCount)
	}

	worldWithKeycard := mvpGridWorld(3, 3, game.Pos{X: 1, Y: 1})
	worldWithKeycard.Rooms[game.Pos{X: 2, Y: 2}].Items = []game.Item{{Type: game.ItemKeycard}}
	_, room2, participants2, _ := mvpLobbyFixture(t, 1, worldWithKeycard)
	participants2[0].player.Role = game.Role{Kind: game.RoleFindKeycard}
	room2.ensureKeycardLocked()
	total := 0
	for _, roomAt := range worldWithKeycard.Rooms {
		for _, item := range roomAt.Items {
			if item.Type == game.ItemKeycard {
				total++
			}
		}
	}
	if total != 1 {
		t.Fatalf("existing keycard led to total %d keycards, want 1", total)
	}
}

func TestEnsureKeycardUsesShortestPassablePath(t *testing.T) {
	world := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
	start := world.Rooms[game.Pos{X: 0, Y: 0}]
	unreachable := world.Rooms[game.Pos{X: 0, Y: 1}]
	start.NWall = game.Wall{Type: game.WallIndestructible}
	unreachable.SWall = game.Wall{Type: game.WallIndestructible}
	unreachable.EWall = game.Wall{Type: game.WallIndestructible}
	world.Rooms[game.Pos{X: 1, Y: 1}].WWall = game.Wall{Type: game.WallIndestructible}
	_, room, participants, _ := mvpLobbyFixture(t, 1, world)
	participants[0].player.Role = game.Role{Kind: game.RoleFindKeycard}
	if _, ok := room.shortestPassableDistanceLocked(world.StartPos, game.Pos{X: 0, Y: 1}); ok {
		t.Fatal("unreachable room reported reachable")
	}
	room.ensureKeycardLocked()
	if len(world.Rooms[game.Pos{X: 0, Y: 1}].Items) != 0 {
		t.Fatal("keycard placed in unreachable Manhattan-nearest room")
	}
	target := world.Rooms[game.Pos{X: 1, Y: 0}]
	found := false
	for _, item := range target.Items {
		if item.Type == game.ItemKeycard {
			found = true
		}
	}
	if !found {
		t.Fatalf("keycard not placed in reachable nearest room: %+v", target.Items)
	}
	distance, reachable := room.shortestPassableDistanceLocked(world.StartPos, game.Pos{X: 1, Y: 0})
	if !reachable || distance != 1 || distance+1 > DefaultMaxRounds {
		t.Fatalf("placed keycard distance=%d reachable=%v, want usable <=%d", distance, reachable, DefaultMaxRounds-1)
	}

	detourWorld := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
	detourWorld.Rooms[game.Pos{X: 0, Y: 0}].NWall = game.Wall{Type: game.WallIndestructible}
	detourWorld.Rooms[game.Pos{X: 0, Y: 1}].SWall = game.Wall{Type: game.WallIndestructible}
	_, detourRoom, _, _ := mvpLobbyFixture(t, 1, detourWorld)
	distance, reachable = detourRoom.shortestPassableDistanceLocked(game.Pos{X: 0, Y: 0}, game.Pos{X: 0, Y: 1})
	if !reachable || distance != 3 {
		t.Fatalf("detour BFS distance = %d, %v; want 3, true", distance, reachable)
	}
}

func TestEnsureKeycardFallsBackToStartWhenNonStartReachableAbsent(t *testing.T) {
	t.Run("sealed start map", func(t *testing.T) {
		world := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
		start := world.Rooms[game.Pos{X: 0, Y: 0}]
		start.NWall = game.Wall{Type: game.WallIndestructible}
		start.EWall = game.Wall{Type: game.WallIndestructible}
		world.Rooms[game.Pos{X: 1, Y: 0}].WWall = game.Wall{Type: game.WallIndestructible}
		world.Rooms[game.Pos{X: 0, Y: 1}].SWall = game.Wall{Type: game.WallIndestructible}
		_, room, participants, _ := mvpLobbyFixture(t, 1, world)
		participants[0].player.Role = game.Role{Kind: game.RoleFindKeycard}
		room.ensureKeycardLocked()
		if _, reachable := room.shortestPassableDistanceLocked(world.StartPos, game.Pos{X: 1, Y: 0}); reachable {
			t.Fatal("test map unexpectedly has a reachable non-start room")
		}
		keycardInStart := 0
		for _, item := range start.Items {
			if item.Type == game.ItemKeycard {
				keycardInStart++
			}
		}
		if keycardInStart != 1 {
			t.Fatalf("sealed map start keycard count = %d, want 1", keycardInStart)
		}
		total := 0
		for pos, roomAt := range world.Rooms {
			for _, item := range roomAt.Items {
				if item.Type == game.ItemKeycard {
					total++
					if pos != world.StartPos {
						t.Fatalf("keycard placed in unreachable room %+v", pos)
					}
				}
			}
		}
		if total != 1 {
			t.Fatalf("sealed map total keycards = %d, want 1", total)
		}
	})

	t.Run("single room map", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		_, room, participants, _ := mvpLobbyFixture(t, 1, world)
		participants[0].player.Role = game.Role{Kind: game.RoleFindKeycard}
		room.ensureKeycardLocked()
		start := world.Rooms[game.Pos{X: 0, Y: 0}]
		if len(start.Items) != 1 || start.Items[0].Type != game.ItemKeycard {
			t.Fatalf("single-room map start items = %+v, want one keycard", start.Items)
		}
		room.ensureKeycardLocked()
		if len(start.Items) != 1 {
			t.Fatalf("single-room ensure duplicated keycard: %+v", start.Items)
		}
	})
}

func TestSubmitActionLocksThenResolvesRoundSimultaneously(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	registry, _, participants, sessions := mvpActiveFixture(t, 2, world)
	participants[0].player.Position = game.Pos{X: 0, Y: 0}
	participants[1].player.Position = game.Pos{X: 1, Y: 0}

	before, changed, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if before.Viewer.Seat != 1 || before.Players[0].Seat != 1 || before.Players[1].Seat != 2 {
		t.Fatalf("seats not populated/sorted: viewer=%d players=%+v", before.Viewer.Seat, before.Players)
	}

	first := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionMove, Direction: " East "})
	if first.Revision != before.Revision+1 {
		t.Fatalf("revision after first lock = %d, want %d", first.Revision, before.Revision+1)
	}
	assertClosed(t, changed)
	if !first.Viewer.Locked || !first.Players[0].Locked {
		t.Fatalf("first player not shown locked: viewer=%v players=%+v", first.Viewer.Locked, first.Players)
	}
	if first.Viewer.Player.Position != (game.Pos{X: 0, Y: 0}) {
		t.Fatalf("first player moved before resolution: %+v", first.Viewer.Player.Position)
	}
	if first.Round != 1 {
		t.Fatalf("round advanced before all locked: %d", first.Round)
	}
	peer, between, err := registry.Watch("TEST01", sessions[1])
	if err != nil {
		t.Fatal(err)
	}
	if peer.Revision != first.Revision {
		t.Fatalf("peer revision = %d, want %d", peer.Revision, first.Revision)
	}
	if !mvpFindPlayer(t, peer, participants[0].id).Locked || peer.Viewer.Locked {
		t.Fatalf("peer lock visibility wrong: player=%+v viewer=%+v", peer.Players, peer.Viewer)
	}
	if peer.Viewer.Player.Position != (game.Pos{X: 1, Y: 0}) {
		t.Fatalf("peer moved early: %+v", peer.Viewer.Player.Position)
	}

	second := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionMove, Direction: "west"})
	assertClosed(t, between)
	if second.Revision != first.Revision+1 {
		t.Fatalf("revision after resolution = %d, want %d", second.Revision, first.Revision+1)
	}
	if second.Viewer.Player.Position != (game.Pos{X: 0, Y: 0}) {
		t.Fatalf("second player swap position = %+v, want {0,0}", second.Viewer.Player.Position)
	}
	firstAfter := mvpFindPlayer(t, second, participants[0].id)
	if firstAfter.Player.Position != (game.Pos{X: 1, Y: 0}) {
		t.Fatalf("first player swap position = %+v, want {1,0}", firstAfter.Player.Position)
	}
	if second.Round != 2 {
		t.Fatalf("round after resolution = %d, want 2", second.Round)
	}
	for _, player := range second.Players {
		if player.Locked {
			t.Fatalf("lock not cleared after resolution for %q", player.ID)
		}
	}
	if len(second.Log) < 3 || second.Log[len(second.Log)-1] != "Round 2 begins." {
		t.Fatalf("resolution log = %v", second.Log)
	}
	if len(second.Noise) != 0 {
		t.Fatalf("move noise not decayed: %+v", second.Noise)
	}
}

func mvpValidationFixture(t *testing.T) (*Registry, *match, []*participant, []string) {
	t.Helper()
	world := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
	start := world.Rooms[game.Pos{X: 0, Y: 0}]
	start.SWall = game.Wall{Type: game.WallIndestructible}
	start.WWall = game.Wall{Type: game.WallIndestructible}
	start.EWall = game.Wall{Type: game.WallDestructible, Health: 50}
	world.Rooms[game.Pos{X: 1, Y: 0}].WWall = game.Wall{Type: game.WallDestructible, Health: 50}
	start.Items = []game.Item{{Type: game.ItemMedGel}}
	registry, room, participants, sessions := mvpActiveFixture(t, 3, world)
	participants[0].player.Position = game.Pos{X: 0, Y: 0}
	participants[1].player.Position = game.Pos{X: 0, Y: 0}
	participants[2].player.Position = game.Pos{X: 1, Y: 0}
	participants[0].player.Inventory = []game.Item{
		{Type: game.ItemMedGel},
		{Type: game.ItemCharge},
		{Type: game.ItemClapper},
		{Type: game.ItemKeycard},
		{Type: game.ItemType("mystery")},
	}
	return registry, room, participants, sessions
}

func TestSubmitActionValidationErrors(t *testing.T) {
	type testCase struct {
		name   string
		setup  func(room *match, parts []*participant)
		action Action
		want   error
	}
	cases := []testCase{
		{name: "unknown kind", action: Action{Kind: "dance"}, want: ErrInvalidAction},
		{name: "move bad direction", action: Action{Kind: ActionMove, Direction: "up"}, want: ErrInvalidAction},
		{name: "move blocked", action: Action{Kind: ActionMove, Direction: "south"}, want: ErrInvalidAction},
		{name: "move missing room", action: Action{Kind: ActionMove, Direction: "west"}, want: ErrInvalidAction},
		{name: "pickup empty item", action: Action{Kind: ActionPickup}, want: ErrInvalidAction},
		{name: "pickup missing item", action: Action{Kind: ActionPickup, Item: game.ItemCharge}, want: ErrInvalidAction},
		{name: "pickup inventory full", setup: func(_ *match, parts []*participant) {
			parts[0].player.Inventory = make([]game.Item, game.MaxInventory)
			for i := range parts[0].player.Inventory {
				parts[0].player.Inventory[i] = game.Item{Type: game.ItemClapper}
			}
		}, action: Action{Kind: ActionPickup, Item: game.ItemMedGel}, want: ErrInvalidAction},
		{name: "drop empty item", action: Action{Kind: ActionDropItem}, want: ErrInvalidAction},
		{name: "drop missing item", action: Action{Kind: ActionDropItem, Item: game.ItemType("absent")}, want: ErrInvalidAction},
		{name: "use empty item", action: Action{Kind: ActionUseItem}, want: ErrInvalidAction},
		{name: "use missing item", action: Action{Kind: ActionUseItem, Item: game.ItemClapper}, want: ErrInvalidAction},
		{name: "use keycard", action: Action{Kind: ActionUseItem, Item: game.ItemKeycard}, want: ErrInvalidAction},
		{name: "use unknown item", action: Action{Kind: ActionUseItem, Item: game.ItemType("mystery")}, want: ErrInvalidAction},
		{name: "charge bad direction", action: Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "up"}, want: ErrInvalidAction},
		{name: "charge non-destructible wall", action: Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "north"}, want: ErrInvalidAction},
		{name: "clapper bad direction", action: Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "up"}, want: ErrInvalidAction},
		{name: "clapper blocked wall", action: Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "south"}, want: ErrInvalidAction},
		{name: "attack empty target id", action: Action{Kind: ActionAttack, TargetKind: TargetPlayer}, want: ErrInvalidAction},
		{name: "attack empty target kind", action: Action{Kind: ActionAttack, TargetID: "p2"}, want: ErrInvalidAction},
		{name: "attack bad target kind", action: Action{Kind: ActionAttack, TargetKind: "nobody", TargetID: "p2"}, want: ErrInvalidAction},
		{name: "attack self", action: Action{Kind: ActionAttack, TargetKind: TargetPlayer, TargetID: "p1"}, want: ErrInvalidAction},
		{name: "attack missing player", action: Action{Kind: ActionAttack, TargetKind: TargetPlayer, TargetID: "ghost"}, want: ErrInvalidAction},
		{name: "attack dead player", setup: func(_ *match, parts []*participant) {
			parts[1].player.Alive = false
		}, action: Action{Kind: ActionAttack, TargetKind: TargetPlayer, TargetID: "p2"}, want: ErrInvalidAction},
		{name: "attack distant player", action: Action{Kind: ActionAttack, TargetKind: TargetPlayer, TargetID: "p3"}, want: ErrInvalidAction},
		{name: "attack same-room player", action: Action{Kind: ActionAttack, TargetKind: TargetPlayer, TargetID: "p2"}, want: ErrInvalidAction},
		{name: "attack missing intruder", action: Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"}, want: ErrInvalidAction},
		{name: "attack dead intruder", setup: func(room *match, _ []*participant) {
			intruder := game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})
			intruder.Alive = false
			room.intruders = []game.Enemy{intruder}
		}, action: Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"}, want: ErrInvalidAction},
		{name: "attack distant intruder", setup: func(room *match, _ []*participant) {
			room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 1, Y: 0})}
		}, action: Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"}, want: ErrInvalidAction},
		{name: "dead actor", setup: func(_ *match, parts []*participant) {
			parts[0].player.Alive = false
		}, action: Action{Kind: ActionWait}, want: ErrInvalidAction},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, room, participants, sessions := mvpValidationFixture(t)
			if tc.setup != nil {
				tc.setup(room, participants)
			}
			before := room.revision
			_, err := registry.SubmitAction("TEST01", sessions[0], tc.action)
			if !errors.Is(err, tc.want) {
				t.Fatalf("SubmitAction error = %v, want %v", err, tc.want)
			}
			if room.revision != before {
				t.Fatalf("invalid action changed revision from %d to %d", before, room.revision)
			}
			if participants[0].locked != nil {
				t.Fatalf("invalid action locked actor: %+v", participants[0].locked)
			}
		})
	}

	registry, room, participants, sessions := mvpValidationFixture(t)
	if _, err := registry.SubmitAction("NOPE", sessions[0], Action{Kind: ActionWait}); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("missing room error = %v, want ErrRoomNotFound", err)
	}
	if _, err := registry.SubmitAction("TEST01", "stranger", Action{Kind: ActionWait}); !errors.Is(err, ErrNotMember) {
		t.Fatalf("stranger error = %v, want ErrNotMember", err)
	}
	if err := registry.Leave("TEST01", sessions[2]); err != nil {
		t.Fatal(err)
	}
	parts := participants[:2]
	sess := sessions[:2]
	room.status = Lobby
	if _, err := registry.SubmitAction("TEST01", sess[0], Action{Kind: ActionWait}); !errors.Is(err, ErrNotActive) {
		t.Fatalf("lobby action error = %v, want ErrNotActive", err)
	}
	room.status = Active
	mvpSubmit(t, registry, sess[0], Action{Kind: ActionWait})
	beforeRevision := room.revision
	if _, err := registry.SubmitAction("TEST01", sess[0], Action{Kind: ActionWait}); !errors.Is(err, ErrAlreadyLocked) {
		t.Fatalf("second lock error = %v, want ErrAlreadyLocked", err)
	}
	if room.revision != beforeRevision {
		t.Fatalf("already locked changed revision from %d to %d", beforeRevision, room.revision)
	}
	if parts[0].locked == nil {
		t.Fatal("first valid lock was not stored")
	}
	room.status = Closed
	if _, err := registry.SubmitAction("TEST01", sess[1], Action{Kind: ActionWait}); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed action error = %v, want ErrClosed", err)
	}
}

func TestSubmitActionNormalizesActionFields(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Position = game.Pos{X: 0, Y: 0}
	snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: " MOVE ", Direction: " East "})
	if snapshot.Viewer.Player.Position != (game.Pos{X: 1, Y: 0}) {
		t.Fatalf("normalized move position = %+v, want {1,0}", snapshot.Viewer.Player.Position)
	}

	registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Position = game.Pos{X: 0, Y: 0}
	room.world.Rooms[game.Pos{X: 0, Y: 0}].Items = []game.Item{{Type: game.ItemMedGel}}
	participants[0].player.Inventory = nil
	snapshot = mvpSubmit(t, registry, sessions[0], Action{Kind: " PICKUP ", Item: " med_gel "})
	if len(snapshot.Viewer.Player.Inventory) != 1 || snapshot.Viewer.Player.Inventory[0].Type != game.ItemMedGel {
		t.Fatalf("normalized pickup inventory = %+v", snapshot.Viewer.Player.Inventory)
	}
}

func TestPickupDropKeycardAndContestedPickup(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
	startPos := game.Pos{X: 0, Y: 0}
	room.world.Rooms[startPos].Items = []game.Item{{Type: game.ItemKeycard}, {Type: game.ItemMedGel}}
	snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionPickup, Item: game.ItemKeycard})
	viewer := snapshot.Viewer.Player
	if !viewer.FoundKeycard || !viewer.HasItem(game.ItemKeycard) || len(viewer.Inventory) != 1 {
		t.Fatalf("after keycard pickup: %+v", viewer)
	}
	if len(room.world.Rooms[startPos].Items) != 1 || room.world.Rooms[startPos].Items[0].Type != game.ItemMedGel {
		t.Fatalf("room items after pickup = %+v", room.world.Rooms[startPos].Items)
	}
	assertLogHasGenericItemEvent(t, snapshot.Log, "Seat 1 picked up an item.")

	snapshot = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionDropItem, Item: game.ItemKeycard})
	assertLogHasGenericItemEvent(t, snapshot.Log, "Seat 1 dropped an item.")
	viewer = snapshot.Viewer.Player
	if viewer.FoundKeycard || viewer.HasItem(game.ItemKeycard) || len(viewer.Inventory) != 0 {
		t.Fatalf("after keycard drop: %+v", viewer)
	}
	foundKeycard := false
	for _, item := range room.world.Rooms[startPos].Items {
		if item.Type == game.ItemKeycard {
			foundKeycard = true
		}
	}
	if !foundKeycard {
		t.Fatalf("dropped keycard missing from room: %+v", room.world.Rooms[startPos].Items)
	}
	snapshot = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionPickup, Item: game.ItemKeycard})
	if !snapshot.Viewer.Player.FoundKeycard {
		t.Fatal("re-picked keycard did not set FoundKeycard")
	}
	if !participants[0].player.FoundKeycard {
		t.Fatal("internal FoundKeycard false after re-pickup")
	}

	contestedRegistry, contestedRoom, contestedParts, contestedSessions := mvpActiveFixture(t, 2, world)
	contestedRoom.world.Rooms[startPos].Items = []game.Item{{Type: game.ItemMedGel}}
	mvpSubmit(t, contestedRegistry, contestedSessions[0], Action{Kind: ActionPickup, Item: game.ItemMedGel})
	after := mvpSubmit(t, contestedRegistry, contestedSessions[1], Action{Kind: ActionPickup, Item: game.ItemMedGel})
	if !contestedParts[0].player.HasItem(game.ItemMedGel) || contestedParts[1].player.HasItem(game.ItemMedGel) {
		t.Fatalf("contested pickup inventories: p1=%+v p2=%+v", contestedParts[0].player.Inventory, contestedParts[1].player.Inventory)
	}
	if len(contestedRoom.world.Rooms[startPos].Items) != 0 {
		t.Fatalf("contested pickup left room items: %+v", contestedRoom.world.Rooms[startPos].Items)
	}
	foundFailure := false
	for _, entry := range after.Log {
		if entry == "Seat 2 failed to pick up an item." {
			foundFailure = true
		}
	}
	if !foundFailure {
		t.Fatalf("contested pickup log missing failure: %v", after.Log)
	}

	capRegistry, capRoom, capParts, capSessions := mvpActiveFixture(t, 1, world)
	capRoom.world.Rooms[startPos].Items = []game.Item{{Type: game.ItemMedGel}}
	capParts[0].player.Inventory = make([]game.Item, game.MaxInventory)
	before := capRoom.revision
	if _, err := capRegistry.SubmitAction("TEST01", capSessions[0], Action{Kind: ActionPickup, Item: game.ItemMedGel}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("full inventory pickup error = %v, want ErrInvalidAction", err)
	}
	if capRoom.revision != before || len(capRoom.world.Rooms[startPos].Items) != 1 {
		t.Fatal("full inventory pickup mutated state")
	}
}

func TestUseItemEffects(t *testing.T) {
	t.Run("med_gel capped heal", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Health = 90
		participants[0].player.Inventory = []game.Item{{Type: game.ItemMedGel}}
		snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemMedGel})
		if snapshot.Viewer.Player.Health != 100 {
			t.Fatalf("capped heal health = %d, want 100", snapshot.Viewer.Player.Health)
		}
		if len(snapshot.Viewer.Player.Inventory) != 0 {
			t.Fatalf("med_gel not consumed: %+v", snapshot.Viewer.Player.Inventory)
		}
		registry, _, participants, sessions = mvpActiveFixture(t, 1, world)
		participants[0].player.Health = 50
		participants[0].player.Inventory = []game.Item{{Type: game.ItemMedGel}}
		snapshot = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemMedGel})
		if snapshot.Viewer.Player.Health != 50+game.HealAmount {
			t.Fatalf("uncapped heal health = %d, want %d", snapshot.Viewer.Player.Health, 50+game.HealAmount)
		}
	})

	t.Run("charge destroys shared wall and makes noise", func(t *testing.T) {
		world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
		start := world.Rooms[game.Pos{X: 0, Y: 0}]
		east := world.Rooms[game.Pos{X: 1, Y: 0}]
		start.EWall = game.Wall{Type: game.WallDestructible, Health: 30}
		east.WWall = game.Wall{Type: game.WallDestructible, Health: 30}
		registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Inventory = []game.Item{{Type: game.ItemCharge}}
		snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"})
		if start.EWall.Type != game.WallEmpty || start.EWall.Health != 0 {
			t.Fatalf("start east wall = %+v, want empty", start.EWall)
		}
		if east.WWall.Type != game.WallEmpty || east.WWall.Health != 0 {
			t.Fatalf("neighbor west wall = %+v, want empty", east.WWall)
		}
		if len(snapshot.Viewer.Player.Inventory) != 0 {
			t.Fatalf("charge not consumed: %+v", snapshot.Viewer.Player.Inventory)
		}
		if room.noise[game.Pos{X: 0, Y: 0}] != game.ChargeNoise-1 {
			t.Fatalf("charge noise = %d, want %d", room.noise[game.Pos{X: 0, Y: 0}], game.ChargeNoise-1)
		}
		if snapshot.Noise[game.Pos{X: 0, Y: 0}] != game.ChargeNoise-1 {
			t.Fatalf("snapshot charge noise = %+v", snapshot.Noise)
		}
		foundLog := false
		for _, entry := range snapshot.Log {
			if entry == "Seat 1 blasted the east wall." {
				foundLog = true
			}
		}
		if !foundLog {
			t.Fatalf("charge success log missing: %v", snapshot.Log)
		}
	})

	t.Run("contested charges only one breaks wall", func(t *testing.T) {
		world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
		start := world.Rooms[game.Pos{X: 0, Y: 0}]
		east := world.Rooms[game.Pos{X: 1, Y: 0}]
		start.EWall = game.Wall{Type: game.WallDestructible, Health: 30}
		east.WWall = game.Wall{Type: game.WallDestructible, Health: 30}
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		participants[0].player.Inventory = []game.Item{{Type: game.ItemCharge}}
		participants[1].player.Inventory = []game.Item{{Type: game.ItemCharge}}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"})
		after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"})
		if len(participants[0].player.Inventory) != 0 || len(participants[1].player.Inventory) != 0 {
			t.Fatal("contested charges did not consume both charges")
		}
		if room.noise[game.Pos{X: 0, Y: 0}] != game.ChargeNoise-1 {
			t.Fatalf("contested charge noise = %d, want %d", room.noise[game.Pos{X: 0, Y: 0}], game.ChargeNoise-1)
		}
		foundFailure := false
		for _, entry := range after.Log {
			if entry == "Seat 2 failed to blast the east wall." {
				foundFailure = true
			}
		}
		if !foundFailure {
			t.Fatalf("second charge failure log missing: %v", after.Log)
		}
	})

	t.Run("clapper adds noise to adjacent room", func(t *testing.T) {
		world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Inventory = []game.Item{{Type: game.ItemClapper}}
		snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "east"})
		if room.noise[game.Pos{X: 1, Y: 0}] != game.ClapperNoise-1 {
			t.Fatalf("clapper neighbor noise = %d, want %d", room.noise[game.Pos{X: 1, Y: 0}], game.ClapperNoise-1)
		}
		if len(snapshot.Viewer.Player.Inventory) != 0 {
			t.Fatalf("clapper not consumed: %+v", snapshot.Viewer.Player.Inventory)
		}
		if len(snapshot.Noise) != 0 {
			t.Fatalf("unexplored neighbor noise leaked into snapshot: %+v", snapshot.Noise)
		}
		room.world.Explored[game.Pos{X: 1, Y: 0}] = world.Rooms[game.Pos{X: 1, Y: 0}]
		revealed, err := registry.Snapshot("TEST01", sessions[0])
		if err != nil {
			t.Fatal(err)
		}
		if revealed.Noise[game.Pos{X: 1, Y: 0}] != game.ClapperNoise-1 {
			t.Fatalf("explored neighbor noise = %+v, want %d", revealed.Noise, game.ClapperNoise-1)
		}
		revealed.Noise[game.Pos{X: 1, Y: 0}] = 99
		actual, _ := registry.Snapshot("TEST01", sessions[0])
		if actual.Noise[game.Pos{X: 1, Y: 0}] != game.ClapperNoise-1 {
			t.Fatal("mutating snapshot Noise changed live noise")
		}
	})
}

func TestCrewCannotDirectlyAttackPlayers(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
	for _, member := range participants {
		member.player.Position = game.Pos{X: 0, Y: 0}
		member.player.Health = 30
		member.player.Strength = 2
	}
	beforeRevision := room.revision
	for i, target := range []string{"p2", "p1"} {
		_, err := registry.SubmitAction("TEST01", sessions[i], Action{Kind: ActionAttack, TargetKind: TargetPlayer, TargetID: target})
		if !errors.Is(err, ErrInvalidAction) {
			t.Fatalf("attack on same-room %s error = %v, want ErrInvalidAction", target, err)
		}
	}
	if room.revision != beforeRevision {
		t.Fatalf("invalid player attack changed revision from %d to %d", beforeRevision, room.revision)
	}
	for _, member := range participants {
		if member.locked != nil {
			t.Fatalf("invalid player attack locked actor: %+v", member.locked)
		}
		if !member.player.Alive || member.player.Health != 30 {
			t.Fatalf("invalid player attack changed health: %+v", member.player)
		}
	}
}

func TestCrewAttacksTargetIntrudersOnly(t *testing.T) {
	t.Run("simultaneous crew attacks kill intruder and credit both", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		for _, member := range participants {
			member.player.Position = game.Pos{X: 0, Y: 0}
			member.player.Health = 100
			member.player.Strength = 2
		}
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
		room.intruders[0].Strength = 0
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"})
		after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"})
		if len(room.intruders) != 0 {
			t.Fatalf("dead intruder remained active: %+v", room.intruders)
		}
		for _, member := range participants {
			if !member.player.Alive || member.player.Health != 100 {
				t.Fatalf("crew attack harmed player: %+v", member.player)
			}
			if member.player.IntrudersKilled != 1 {
				t.Fatalf("Seat %d IntrudersKilled = %d, want 1", member.Seat, member.player.IntrudersKilled)
			}
		}
		if after.Status != Active || after.Round != 2 {
			t.Fatalf("after intruder kill status=%v round=%d, want Active round 2", after.Status, after.Round)
		}
		if len(after.Intruders) != 0 {
			t.Fatalf("snapshot still has intruders: %+v", after.Intruders)
		}
		foundLog := false
		for _, entry := range after.Log {
			if entry == "An intruder died." {
				foundLog = true
			}
		}
		if !foundLog {
			t.Fatalf("intruder death log missing: %v", after.Log)
		}
	})

	t.Run("crew attack adds noise and leaves other players unharmed", func(t *testing.T) {
		world := mvpGridWorld(3, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		participants[0].player.Position = game.Pos{X: 0, Y: 0}
		participants[0].player.Strength = 2
		participants[1].player.Position = game.Pos{X: 1, Y: 0}
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
		room.intruders[0].Strength = 0
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"})
		after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionMove, Direction: "east"})
		if participants[1].player.Position != (game.Pos{X: 2, Y: 0}) {
			t.Fatalf("moving player position = %+v, want {2,0}", participants[1].player.Position)
		}
		if participants[1].player.Health != 100 {
			t.Fatalf("bystander health = %d, want 100", participants[1].player.Health)
		}
		if after.Status != Active || after.Round != 2 {
			t.Fatalf("after attack/move status=%v round=%d", after.Status, after.Round)
		}
		if room.noise[game.Pos{X: 0, Y: 0}] != game.AttackNoise-1 {
			t.Fatalf("attack noise = %d, want %d", room.noise[game.Pos{X: 0, Y: 0}], game.AttackNoise-1)
		}
	})

	t.Run("player kills intruder and receives credit", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Position = game.Pos{X: 0, Y: 0}
		participants[0].player.Strength = 3
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
		room.intruders[0].Strength = 0
		after := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"})
		if len(room.intruders) != 0 {
			t.Fatalf("dead intruder remained active: %+v", room.intruders)
		}
		if participants[0].player.IntrudersKilled != 1 {
			t.Fatalf("IntrudersKilled = %d, want 1", participants[0].player.IntrudersKilled)
		}
		if !participants[0].player.Alive || participants[0].player.Health != 100 {
			t.Fatalf("player harmed by dead intruder: %+v", participants[0].player)
		}
		if len(after.Intruders) != 0 {
			t.Fatalf("snapshot still has intruders: %+v", after.Intruders)
		}
		foundLog := false
		for _, entry := range after.Log {
			if entry == "An intruder died." {
				foundLog = true
			}
		}
		if !foundLog {
			t.Fatalf("intruder death log missing: %v", after.Log)
		}
	})
}

func TestIntrudersAttackMoveAndNoiseDecay(t *testing.T) {
	t.Run("same-room intruder attacks lowest seat only", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		for _, member := range participants {
			member.player.Position = game.Pos{X: 0, Y: 0}
			member.player.Health = 100
		}
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
		after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
		damage := game.IntruderAttackDamage(room.intruders[0].Strength)
		if participants[0].player.Health != 100-damage {
			t.Fatalf("seat 1 health = %d, want %d", participants[0].player.Health, 100-damage)
		}
		if participants[1].player.Health != 100 {
			t.Fatalf("seat 2 health = %d, want 100", participants[1].player.Health)
		}
		if room.intruders[0].Position != (game.Pos{X: 0, Y: 0}) {
			t.Fatalf("attacking intruder moved: %+v", room.intruders[0].Position)
		}
		foundLog := false
		for _, entry := range after.Log {
			if entry == "An intruder attacked Seat 1 for 10 damage." {
				foundLog = true
			}
		}
		if !foundLog {
			t.Fatalf("intruder attack log missing: %v", after.Log)
		}
	})

	t.Run("intruder moves toward noise instead of nearest player", func(t *testing.T) {
		world := mvpGridWorld(3, 3, game.Pos{X: 2, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Position = game.Pos{X: 2, Y: 0}
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
		room.noise = map[game.Pos]int{{X: 0, Y: 2}: 5}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
		if room.intruders[0].Position != (game.Pos{X: 0, Y: 1}) {
			t.Fatalf("noise-chasing intruder position = %+v, want {0,1}", room.intruders[0].Position)
		}
		if room.noise[game.Pos{X: 0, Y: 2}] != 4 {
			t.Fatalf("noise after decay = %+v, want 4", room.noise)
		}
	})

	t.Run("intruder moves toward nearest player without noise", func(t *testing.T) {
		world := mvpGridWorld(4, 1, game.Pos{X: 3, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Position = game.Pos{X: 3, Y: 0}
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
		if room.intruders[0].Position != (game.Pos{X: 1, Y: 0}) {
			t.Fatalf("player-chasing intruder position = %+v, want {1,0}", room.intruders[0].Position)
		}
	})

	t.Run("noise decays and deletes expired entries", func(t *testing.T) {
		world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
		registry, room, _, sessions := mvpActiveFixture(t, 1, world)
		room.noise = map[game.Pos]int{{X: 0, Y: 0}: 2, {X: 1, Y: 0}: 1}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
		if room.noise[game.Pos{X: 0, Y: 0}] != 1 {
			t.Fatalf("decayed noise = %d, want 1", room.noise[game.Pos{X: 0, Y: 0}])
		}
		if _, exists := room.noise[game.Pos{X: 1, Y: 0}]; exists {
			t.Fatalf("expired noise not deleted: %+v", room.noise)
		}
	})

	t.Run("deterministic target tie-breaking", func(t *testing.T) {
		world := mvpGridWorld(3, 3, game.Pos{X: 2, Y: 2})
		_, room, participants, _ := mvpActiveFixture(t, 2, world)
		room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 2, Y: 2})}
		room.noise = map[game.Pos]int{{X: 1, Y: 0}: 3, {X: 0, Y: 1}: 3}
		target, ok := room.intruderTargetLocked(game.Pos{X: 2, Y: 2})
		if !ok || target != (game.Pos{X: 0, Y: 1}) {
			t.Fatalf("noise tie target = %+v, %v; want {0,1}, true", target, ok)
		}
		room.noise = nil
		participants[0].player.Position = game.Pos{X: 0, Y: 2}
		participants[1].player.Position = game.Pos{X: 2, Y: 0}
		target, ok = room.intruderTargetLocked(game.Pos{X: 2, Y: 2})
		if !ok || target != (game.Pos{X: 0, Y: 2}) {
			t.Fatalf("nearest player tie target = %+v, %v; want seat 1 position {0,2}, true", target, ok)
		}
	})
}

func TestSnapshotFiltersNoiseAndIntrudersToExploredRooms(t *testing.T) {
	world := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
	registry, room, _, sessions := mvpActiveFixture(t, 1, world)
	room.world.Explored = map[game.Pos]*game.Room{
		{X: 0, Y: 0}: world.Rooms[game.Pos{X: 0, Y: 0}],
	}
	room.noise = map[game.Pos]int{
		{X: 0, Y: 0}: 4,
		{X: 1, Y: 1}: 5,
	}
	room.intruders = []game.Enemy{
		game.NewIntruder("visible", game.Pos{X: 0, Y: 0}),
		game.NewIntruder("hidden", game.Pos{X: 1, Y: 1}),
		game.NewIntruder("dead-visible", game.Pos{X: 0, Y: 0}),
	}
	room.intruders[2].Alive = false
	snapshot, err := registry.Snapshot("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Noise) != 1 || snapshot.Noise[game.Pos{X: 0, Y: 0}] != 4 {
		t.Fatalf("filtered noise = %+v", snapshot.Noise)
	}
	if len(snapshot.Intruders) != 1 || snapshot.Intruders[0].ID != "visible" {
		t.Fatalf("filtered intruders = %+v", snapshot.Intruders)
	}
}

func TestFinishEvaluatesRolesAndRevealsSnapshot(t *testing.T) {
	t.Run("active redacts and finished reveals", func(t *testing.T) {
		world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		participants[0].player.Role = game.Role{Kind: game.RoleKillIntruder}
		participants[1].player.Role = game.Role{Kind: game.RoleFindKeycard}
		participants[0].player.Inventory = []game.Item{{Type: game.ItemMedGel}}
		participants[0].player.IntrudersKilled = 1
		participants[1].player.Inventory = []game.Item{{Type: game.ItemKeycard}}
		participants[1].player.FoundKeycard = true
		participants[1].player.IntrudersKilled = 2
		participants[0].locked = &Action{Kind: ActionWait}
		participants[0].objectiveComplete = true
		participants[1].winner = true

		active, err := registry.Snapshot("TEST01", sessions[0])
		if err != nil {
			t.Fatal(err)
		}
		if active.Status != Active {
			t.Fatalf("status = %v, want Active", active.Status)
		}
		if active.Viewer.Player.Role.Kind != game.RoleKillIntruder || !active.Viewer.Player.HasItem(game.ItemMedGel) || active.Viewer.Player.IntrudersKilled != 1 {
			t.Fatalf("viewer fields not retained: %+v", active.Viewer.Player)
		}
		if !active.Viewer.Locked || active.Viewer.ObjectiveComplete || active.Viewer.Winner {
			t.Fatalf("active viewer lock/outcome flags = %+v", active.Viewer)
		}
		other := mvpFindPlayer(t, active, "p2")
		if other.Player.Role != (game.Role{}) || other.Player.FoundKeycard || other.Player.IntrudersKilled != 0 {
			t.Fatalf("other player leaked private fields: %+v", other.Player)
		}
		if len(other.Player.Inventory) != 1 || other.Player.Inventory[0].Type != game.ItemKeycard {
			t.Fatalf("other player inventory not copied: %+v", other.Player.Inventory)
		}
		if other.Locked || other.ObjectiveComplete || other.Winner {
			t.Fatalf("active other lock/outcome flags = %+v", other)
		}
		// Locked is public even for a non-viewer.
		peer, err := registry.Snapshot("TEST01", sessions[1])
		if err != nil {
			t.Fatal(err)
		}
		if !mvpFindPlayer(t, peer, "p1").Locked {
			t.Fatal("peer cannot see locked state")
		}
		if mvpFindPlayer(t, peer, "p1").Player.Role != (game.Role{}) {
			t.Fatal("peer sees other role")
		}
		_ = room

		// Unlock before Finish so resolution is not triggered unexpectedly.
		participants[0].locked = nil
		finished, err := registry.Finish("TEST01", sessions[0])
		if err != nil {
			t.Fatal(err)
		}
		if finished.Status != Finished || finished.EndReason != "The host ended the game." {
			t.Fatalf("finished status=%v reason=%q", finished.Status, finished.EndReason)
		}
		for _, id := range []string{"p1", "p2"} {
			view := mvpFindPlayer(t, finished, id)
			if !view.ObjectiveComplete || !view.Winner {
				t.Fatalf("finished player %s outcome = complete=%v winner=%v", id, view.ObjectiveComplete, view.Winner)
			}
		}
		p2 := mvpFindPlayer(t, finished, "p2")
		if p2.Player.Role.Kind != game.RoleFindKeycard || !p2.Player.FoundKeycard || p2.Player.IntrudersKilled != 2 {
			t.Fatalf("finished reveal of p2 fields = %+v", p2.Player)
		}
		foundWinners := false
		for _, entry := range finished.Log {
			if entry == "Winners: Seat 1 (Player 1), Seat 2 (Player 2)." {
				foundWinners = true
			}
		}
		if !foundWinners {
			t.Fatalf("finished winners log missing: %v", finished.Log)
		}
	})

	t.Run("each role evaluates completion", func(t *testing.T) {
		cases := []struct {
			name        string
			role        game.Role
			alive       bool
			explored    int
			kills       int
			found       bool
			targetAlive *bool
			want        bool
		}{
			{name: "kill player target dead", role: game.Role{Kind: game.RoleKillPlayer, TargetSeat: 2}, alive: true, targetAlive: boolPtr(false), want: true},
			{name: "kill player target alive", role: game.Role{Kind: game.RoleKillPlayer, TargetSeat: 2}, alive: true, targetAlive: boolPtr(true), want: false},
			{name: "kill player target missing", role: game.Role{Kind: game.RoleKillPlayer, TargetSeat: 99}, alive: true, want: false},
			{name: "kill intruder zero", role: game.Role{Kind: game.RoleKillIntruder}, alive: true, want: false},
			{name: "kill intruder one", role: game.Role{Kind: game.RoleKillIntruder}, alive: true, kills: 1, want: true},
			{name: "explore below", role: game.Role{Kind: game.RoleExploreSector}, alive: true, explored: game.RequiredExploreRooms - 1, want: false},
			{name: "explore enough", role: game.Role{Kind: game.RoleExploreSector}, alive: true, explored: game.RequiredExploreRooms, want: true},
			{name: "find keycard absent", role: game.Role{Kind: game.RoleFindKeycard}, alive: true, want: false},
			{name: "find keycard found", role: game.Role{Kind: game.RoleFindKeycard}, alive: true, found: true, want: true},
			{name: "survive alive", role: game.Role{Kind: game.RoleSurvive}, alive: true, want: true},
			{name: "survive dead", role: game.Role{Kind: game.RoleSurvive}, alive: false, want: false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				world := mvpGridWorld(5, 5, game.Pos{X: 0, Y: 0})
				registry, room, participants, _ := mvpActiveFixture(t, 2, world)
				room.players["p1"].player.Alive = tc.alive
				room.players["p1"].player.Role = tc.role
				room.players["p1"].player.IntrudersKilled = tc.kills
				room.players["p1"].player.FoundKeycard = tc.found
				if tc.targetAlive != nil {
					room.players["p2"].player.Alive = *tc.targetAlive
				}
				room.playerBySeatForTest(t, 2).Seat = 2
				if tc.explored > 0 {
					room.world.Explored = make(map[game.Pos]*game.Room, tc.explored)
					for i := 0; i < tc.explored; i++ {
						x := i % 25
						y := i / 25
						room.world.Explored[game.Pos{X: x, Y: y}] = &game.Room{}
					}
				}
				room.finishMatchLocked("test finish")
				p1 := participants[0]
				if p1.objectiveComplete != tc.want || p1.winner != tc.want {
					t.Fatalf("objective=%v winner=%v, want %v", p1.objectiveComplete, p1.winner, tc.want)
				}
				if len(room.log) == 0 || room.log[len(room.log)-2] != "test finish" {
					t.Fatalf("finish log = %v", room.log)
				}
				_ = registry
			})
		}
	})
}

func TestKillPlayerDoesNotWinWhenTargetLeaves(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, _, participants, sessions := mvpActiveFixture(t, 2, world)
	participants[0].player.Role = game.Role{Kind: game.RoleKillPlayer, TargetSeat: 2}
	if err := registry.Leave("TEST01", sessions[1]); err != nil {
		t.Fatal(err)
	}
	finished, err := registry.Finish("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != Finished {
		t.Fatalf("status = %v, want Finished", finished.Status)
	}
	if len(finished.Players) != 1 || finished.Players[0].Seat != 1 {
		t.Fatalf("players after target left = %+v", finished.Players)
	}
	if finished.Viewer.ObjectiveComplete || finished.Viewer.Winner {
		t.Fatalf("kill-player target leaving completed objective: complete=%v winner=%v", finished.Viewer.ObjectiveComplete, finished.Viewer.Winner)
	}
}

func TestKillPlayerWinsWhenIntruderKillsTarget(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 1, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
	participants[0].player.Role = game.Role{Kind: game.RoleKillPlayer, TargetSeat: 2}
	participants[0].player.Position = game.Pos{X: 1, Y: 0}
	participants[1].player.Role = game.Role{Kind: game.RoleSurvive}
	participants[1].player.Position = game.Pos{X: 0, Y: 0}
	participants[1].player.Health = 10
	room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
	after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
	if participants[1].player.Alive {
		t.Fatal("target survived lethal intruder attack")
	}
	if after.Status != Active {
		t.Fatalf("status after intruder attack = %v, want Active", after.Status)
	}
	foundLog := false
	for _, entry := range after.Log {
		if entry == "Seat 2 died." {
			foundLog = true
		}
	}
	if !foundLog {
		t.Fatalf("target death log missing: %v", after.Log)
	}
	finished, err := registry.Finish("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if !finished.Viewer.ObjectiveComplete || !finished.Viewer.Winner {
		t.Fatalf("kill-player target dying did not complete objective: complete=%v winner=%v", finished.Viewer.ObjectiveComplete, finished.Viewer.Winner)
	}
	target := mvpFindPlayer(t, finished, "p2")
	if target.Winner {
		t.Fatal("dead survive-role target marked winner")
	}
}

func TestLockedIntruderAttackResolvesWhenAnotherPlayerLeaves(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 3, world)
	for _, member := range participants {
		member.player.Position = game.Pos{X: 0, Y: 0}
		member.player.Health = 100
	}
	participants[0].player.Strength = 3
	room.intruders = []game.Enemy{game.NewIntruder("intruder-1", game.Pos{X: 0, Y: 0})}
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionAttack, TargetKind: TargetIntruder, TargetID: "intruder-1"})
	if err := registry.Leave("TEST01", sessions[2]); err != nil {
		t.Fatal(err)
	}
	after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
	if after.Status != Active || after.Round != 2 {
		t.Fatalf("after locked attack resolution status=%v round=%d, want Active round 2", after.Status, after.Round)
	}
	if len(room.intruders) != 0 {
		t.Fatalf("intruder survived locked attack: %+v", room.intruders)
	}
	if participants[0].player.IntrudersKilled != 1 {
		t.Fatalf("IntrudersKilled = %d, want 1", participants[0].player.IntrudersKilled)
	}
	for _, member := range participants[:2] {
		if !member.player.Alive || member.player.Health != 100 {
			t.Fatalf("crew harmed by intruder kill: %+v", member.player)
		}
	}
	foundLog := false
	for _, entry := range after.Log {
		if entry == "An intruder died." {
			foundLog = true
		}
	}
	if !foundLog {
		t.Fatalf("missing intruder death log: %v", after.Log)
	}
}

func TestLeaveInActiveResolvesWhenRemainingLocked(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, _, _, sessions := mvpActiveFixture(t, 2, world)
	before, changed, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	locked := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
	assertClosed(t, changed)
	if locked.Round != 1 || !locked.Viewer.Locked {
		t.Fatalf("first lock state round=%d locked=%v", locked.Round, locked.Viewer.Locked)
	}
	_, between, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Leave("TEST01", sessions[1]); err != nil {
		t.Fatal(err)
	}
	assertClosed(t, between)
	after, err := registry.Snapshot("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision+2 {
		t.Fatalf("revision after lock and active leave = %d, want %d", after.Revision, before.Revision+2)
	}
	if after.Status != Active || after.Round != 2 {
		t.Fatalf("active leave resolution status=%v round=%d, want Active round 2", after.Status, after.Round)
	}
	if after.Viewer.Locked {
		t.Fatal("lock not cleared after leave-triggered resolution")
	}
	if len(after.Players) != 1 || after.Players[0].ID != before.Viewer.ID {
		t.Fatalf("players after active leave = %+v", after.Players)
	}
}

func assertLogHasGenericItemEvent(t *testing.T, log []string, want string) {
	t.Helper()
	found := false
	for _, entry := range log {
		if strings.Contains(strings.ToLower(entry), "keycard") || strings.Contains(strings.ToLower(entry), "med_gel") {
			t.Fatalf("log leaks item identity: %q", entry)
		}
		if entry == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("log missing %q: %v", want, log)
	}
}

func TestSharedLogDoesNotLeakHiddenIntruderOrItemInfo(t *testing.T) {
	world := mvpGridWorld(5, 5, game.Pos{X: 0, Y: 0})
	registry, _, _, sessions := mvpLobbyFixture(t, 1, world)
	if _, err := registry.Start("TEST01", sessions[0]); err != nil {
		t.Fatal(err)
	}
	var last Snapshot
	for i := 0; i < 4; i++ {
		last = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
	}
	sawIntruderMove := false
	for _, entry := range last.Log {
		lower := strings.ToLower(entry)
		if strings.Contains(entry, "moved to (") {
			t.Fatalf("shared log leaks coordinates: %q", entry)
		}
		if strings.Contains(lower, "intruder-") {
			t.Fatalf("shared log leaks intruder ID: %q", entry)
		}
		if strings.Contains(lower, "keycard") || strings.Contains(lower, "med_gel") {
			t.Fatalf("shared log leaks item identity: %q", entry)
		}
		if entry == "An intruder moved." {
			sawIntruderMove = true
		}
	}
	if !sawIntruderMove {
		t.Fatalf("expected generic intruder movement log: %v", last.Log)
	}

	itemRegistry, itemRoom, _, itemSessions := mvpActiveFixture(t, 1, mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0}))
	itemRoom.world.Rooms[game.Pos{X: 0, Y: 0}].Items = []game.Item{{Type: game.ItemKeycard}}
	picked := mvpSubmit(t, itemRegistry, itemSessions[0], Action{Kind: ActionPickup, Item: game.ItemKeycard})
	assertLogHasGenericItemEvent(t, picked.Log, "Seat 1 picked up an item.")
	dropped := mvpSubmit(t, itemRegistry, itemSessions[0], Action{Kind: ActionDropItem, Item: game.ItemKeycard})
	assertLogHasGenericItemEvent(t, dropped.Log, "Seat 1 dropped an item.")
}

func TestResolvePendingAuthorizationAndErrors(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, room, _, sessions := mvpActiveFixture(t, 2, world)
	if _, err := registry.ResolvePending("NOPE", sessions[0]); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("missing room error = %v, want ErrRoomNotFound", err)
	}
	if _, err := registry.ResolvePending("TEST01", "stranger"); !errors.Is(err, ErrNotMember) {
		t.Fatalf("stranger error = %v, want ErrNotMember", err)
	}
	if _, err := registry.ResolvePending("TEST01", sessions[1]); !errors.Is(err, ErrNotHost) {
		t.Fatalf("non-host error = %v, want ErrNotHost", err)
	}
	room.status = Lobby
	if _, err := registry.ResolvePending("TEST01", sessions[0]); !errors.Is(err, ErrNotActive) {
		t.Fatalf("lobby error = %v, want ErrNotActive", err)
	}
	room.status = Finished
	if _, err := registry.ResolvePending("TEST01", sessions[0]); !errors.Is(err, ErrNotActive) {
		t.Fatalf("finished error = %v, want ErrNotActive", err)
	}
	room.status = Closed
	if _, err := registry.ResolvePending("TEST01", sessions[0]); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed error = %v, want ErrClosed", err)
	}
}

func TestResolvePendingFillsMissingWithWaitAndPreservesLocks(t *testing.T) {
	world := mvpGridWorld(3, 2, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 3, world)
	before, changed, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionMove, Direction: "east"})
	assertClosed(t, changed)
	mvpSubmit(t, registry, sessions[1], Action{Kind: ActionMove, Direction: "north"})
	_, between, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	beforeResolve := room.revision
	resolved, err := registry.ResolvePending("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	assertClosed(t, between)
	if resolved.Revision != beforeResolve+1 || resolved.Revision != before.Revision+3 {
		t.Fatalf("revision after ResolvePending = %d, want %d", resolved.Revision, beforeResolve+1)
	}
	if resolved.Status != Active || resolved.Round != 2 {
		t.Fatalf("ResolvePending status=%v round=%d, want Active round 2", resolved.Status, resolved.Round)
	}
	if participants[0].player.Position != (game.Pos{X: 1, Y: 0}) || participants[1].player.Position != (game.Pos{X: 0, Y: 1}) || participants[2].player.Position != (game.Pos{X: 0, Y: 0}) {
		t.Fatalf("positions after forced resolution: p1=%+v p2=%+v p3=%+v", participants[0].player.Position, participants[1].player.Position, participants[2].player.Position)
	}
	waitLogs := 0
	foundSeat3Wait := false
	for _, entry := range resolved.Log {
		if entry == "Seat 3 waited (host resolved)." {
			foundSeat3Wait = true
			waitLogs++
		}
		if strings.Contains(entry, "wait (host resolved)") || entry == "Seat 1 waited (host resolved)." || entry == "Seat 2 waited (host resolved)." {
			t.Fatalf("already locked seat overwritten with wait: %v", resolved.Log)
		}
	}
	if !foundSeat3Wait || waitLogs != 1 {
		t.Fatalf("expected only Seat 3 wait log, got %v", resolved.Log)
	}
	for _, player := range resolved.Players {
		if player.Locked {
			t.Fatalf("lock not cleared after ResolvePending for %q", player.ID)
		}
	}

	unlockedWorld := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	unlockedRegistry, _, _, unlockedSessions := mvpActiveFixture(t, 2, unlockedWorld)
	mvpSubmit(t, unlockedRegistry, unlockedSessions[1], Action{Kind: ActionWait})
	_, unlockedBetween, err := unlockedRegistry.Watch("TEST01", unlockedSessions[0])
	if err != nil {
		t.Fatal(err)
	}
	hostResolved, err := unlockedRegistry.ResolvePending("TEST01", unlockedSessions[0])
	if err != nil {
		t.Fatal(err)
	}
	assertClosed(t, unlockedBetween)
	if hostResolved.Round != 2 {
		t.Fatalf("host wait resolution round = %d, want 2", hostResolved.Round)
	}
	foundHostWait := false
	for _, entry := range hostResolved.Log {
		if entry == "Seat 1 waited (host resolved)." {
			foundHostWait = true
		}
	}
	if !foundHostWait {
		t.Fatalf("host missing wait log: %v", hostResolved.Log)
	}

	deadWorld := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	deadRegistry, _, deadParts, deadSessions := mvpActiveFixture(t, 1, deadWorld)
	deadParts[0].player.Alive = false
	finished, err := deadRegistry.ResolvePending("TEST01", deadSessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != Finished || finished.EndReason != "The crew was eliminated." {
		t.Fatalf("all-dead ResolvePending status=%v reason=%q", finished.Status, finished.EndReason)
	}
}

func TestRoomItemLimitRejectsAndResolvesDrops(t *testing.T) {
	t.Run("validation rejects drop into full room", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
		startPos := game.Pos{X: 0, Y: 0}
		room.world.Rooms[startPos].Items = make([]game.Item, MaxRoomItems)
		for i := range room.world.Rooms[startPos].Items {
			room.world.Rooms[startPos].Items[i] = game.Item{Type: game.ItemMedGel}
		}
		participants[0].player.Inventory = []game.Item{{Type: game.ItemMedGel}}
		before := room.revision
		if _, err := registry.SubmitAction("TEST01", sessions[0], Action{Kind: ActionDropItem, Item: game.ItemMedGel}); !errors.Is(err, ErrInvalidAction) {
			t.Fatalf("full room drop error = %v, want ErrInvalidAction", err)
		}
		if room.revision != before || len(room.world.Rooms[startPos].Items) != MaxRoomItems || !participants[0].player.HasItem(game.ItemMedGel) {
			t.Fatalf("rejected full room drop mutated state: items=%d inventory=%+v", len(room.world.Rooms[startPos].Items), participants[0].player.Inventory)
		}
	})

	t.Run("simultaneous drops honor seat order and capacity", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		startPos := game.Pos{X: 0, Y: 0}
		room.world.Rooms[startPos].Items = make([]game.Item, MaxRoomItems-1)
		for i := range room.world.Rooms[startPos].Items {
			room.world.Rooms[startPos].Items[i] = game.Item{Type: game.ItemMedGel}
		}
		participants[0].player.Inventory = []game.Item{{Type: game.ItemMedGel}}
		participants[1].player.Inventory = []game.Item{{Type: game.ItemClapper}}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionDropItem, Item: game.ItemMedGel})
		after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionDropItem, Item: game.ItemClapper})
		if len(room.world.Rooms[startPos].Items) != MaxRoomItems {
			t.Fatalf("room item count = %d, want %d", len(room.world.Rooms[startPos].Items), MaxRoomItems)
		}
		if participants[0].player.HasItem(game.ItemMedGel) {
			t.Fatal("seat 1 item not dropped")
		}
		if !participants[1].player.HasItem(game.ItemClapper) {
			t.Fatal("seat 2 item removed despite full room")
		}
		foundDropped, foundFailed := false, false
		for _, entry := range after.Log {
			if entry == "Seat 1 dropped an item." {
				foundDropped = true
			}
			if entry == "Seat 2 failed to drop an item." {
				foundFailed = true
			}
		}
		if !foundDropped || !foundFailed {
			t.Fatalf("drop logs = %v, want success and capacity failure", after.Log)
		}
	})

	t.Run("pickup still works from full room", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, _, sessions := mvpActiveFixture(t, 1, world)
		startPos := game.Pos{X: 0, Y: 0}
		room.world.Rooms[startPos].Items = make([]game.Item, MaxRoomItems)
		for i := range room.world.Rooms[startPos].Items {
			room.world.Rooms[startPos].Items[i] = game.Item{Type: game.ItemMedGel}
		}
		after := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionPickup, Item: game.ItemMedGel})
		if len(after.Viewer.Player.Inventory) != 1 || len(room.world.Rooms[startPos].Items) != MaxRoomItems-1 {
			t.Fatalf("pickup from full room inventory=%+v roomItems=%d", after.Viewer.Player.Inventory, len(room.world.Rooms[startPos].Items))
		}
	})
}

func boolPtr(value bool) *bool { return &value }

func (room *match) playerBySeatForTest(t *testing.T, seat int) *participant {
	t.Helper()
	for _, member := range room.players {
		if member.Seat == seat {
			return member
		}
	}
	t.Fatalf("missing seat %d", seat)
	return nil
}

func TestRoundLimitAutoFinishesAndLogStaysBounded(t *testing.T) {
	t.Run("default round limit", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, _, _, sessions := mvpActiveFixture(t, 1, world)
		var last Snapshot
		for i := 0; i < DefaultMaxRounds; i++ {
			last = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
			if i < DefaultMaxRounds-1 && last.Status != Active {
				t.Fatalf("finished early at round %d", i+1)
			}
		}
		if last.Status != Finished || last.EndReason != "The round limit was reached." {
			t.Fatalf("round limit finish status=%v reason=%q", last.Status, last.EndReason)
		}
		if last.Round != DefaultMaxRounds {
			t.Fatalf("final round = %d, want %d", last.Round, DefaultMaxRounds)
		}
		if !last.Viewer.ObjectiveComplete || !last.Viewer.Winner {
			t.Fatalf("survivor outcome = %+v", last.Viewer)
		}
		for _, player := range last.Players {
			if player.Locked {
				t.Fatalf("locks not cleared at finish for %q", player.ID)
			}
		}
	})

	t.Run("log bounded to last 40 entries", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, room, _, sessions := mvpActiveFixture(t, 1, world)
		room.maxRounds = 100
		for i := 0; i < 60; i++ {
			mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
		}
		if len(room.log) != maxLogEntries {
			t.Fatalf("log length = %d, want %d", len(room.log), maxLogEntries)
		}
		if room.log[len(room.log)-1] != "Round 61 begins." {
			t.Fatalf("last log entry = %q, want Round 61 begins.", room.log[len(room.log)-1])
		}
	})
}

func TestSnapshotDeepCopyIndependence(t *testing.T) {
	world := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
	room.world.Explored = map[game.Pos]*game.Room{
		{X: 0, Y: 0}: world.Rooms[game.Pos{X: 0, Y: 0}],
		{X: 1, Y: 0}: world.Rooms[game.Pos{X: 1, Y: 0}],
	}
	participants[0].player.Inventory = []game.Item{{Type: game.ItemMedGel}}
	participants[1].player.Inventory = []game.Item{{Type: game.ItemKeycard}}
	participants[1].player.FoundKeycard = true
	participants[1].player.IntrudersKilled = 1
	room.noise = map[game.Pos]int{{X: 0, Y: 0}: 2, {X: 1, Y: 1}: 3}
	room.intruders = []game.Enemy{
		game.NewIntruder("visible", game.Pos{X: 0, Y: 0}),
		game.NewIntruder("hidden", game.Pos{X: 1, Y: 1}),
	}
	room.log = []string{"first", "second"}

	expected, err := registry.Snapshot("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(expected.Noise) != 1 || expected.Noise[game.Pos{X: 0, Y: 0}] != 2 {
		t.Fatalf("expected filtered noise = %+v", expected.Noise)
	}
	if len(expected.Intruders) != 1 || expected.Intruders[0].ID != "visible" {
		t.Fatalf("expected filtered intruders = %+v", expected.Intruders)
	}

	mutated, err := registry.Snapshot("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	viewerInvType := mutated.Viewer.Player.Inventory[0].Type
	mutated.Players[0].Player.Inventory[0].Type = "corrupt"
	if mutated.Viewer.Player.Inventory[0].Type != viewerInvType {
		t.Fatal("Players viewer inventory and Viewer inventory share backing state")
	}
	mutated.Players[1].Player.Inventory[0].Type = "corrupt"
	mutated.Players[1].Player.Health = -9
	mutated.Players[1].Username = "corrupt"
	mutated.Viewer.Player.Inventory[0].Type = "corrupt"
	mutated.Noise[game.Pos{X: 0, Y: 0}] = 99
	mutated.Noise[game.Pos{X: 9, Y: 9}] = 1
	delete(mutated.Noise, game.Pos{X: 0, Y: 0})
	mutated.Intruders[0].Position = game.Pos{X: 1, Y: 1}
	mutated.Intruders[0].Health = -1
	mutated.Log[0] = "corrupt"
	mutated.Log = append(mutated.Log, "extra")
	mutated.World.Rooms[game.Pos{X: 0, Y: 0}].Items = append(mutated.World.Rooms[game.Pos{X: 0, Y: 0}].Items, game.Item{Type: "corrupt"})
	mutated.World.Explored[game.Pos{X: 0, Y: 0}].EWall.Type = "corrupt"

	actual, err := registry.Snapshot("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("mutating snapshot changed later match state:\nactual=%+v\nexpected=%+v", actual, expected)
	}
}

func TestSeatsStableSortedAndReconnectPreservesLock(t *testing.T) {
	registry := NewRegistry()
	host, err := registry.Create("host-session", "Zed")
	if err != nil {
		t.Fatal(err)
	}
	if host.Viewer.Seat != 1 {
		t.Fatalf("host seat = %d, want 1", host.Viewer.Seat)
	}
	bravo, err := registry.Join(host.Code, "bravo-session", "Bravo")
	if err != nil {
		t.Fatal(err)
	}
	if bravo.Viewer.Seat != 2 {
		t.Fatalf("bravo seat = %d, want 2", bravo.Viewer.Seat)
	}
	charlie, err := registry.Join(host.Code, "charlie-session", "Charlie")
	if err != nil {
		t.Fatal(err)
	}
	if charlie.Viewer.Seat != 3 {
		t.Fatalf("charlie seat = %d, want 3", charlie.Viewer.Seat)
	}
	if err := registry.Leave(host.Code, "bravo-session"); err != nil {
		t.Fatal(err)
	}
	delta, err := registry.Join(host.Code, "delta-session", "Delta")
	if err != nil {
		t.Fatal(err)
	}
	if delta.Viewer.Seat != 2 {
		t.Fatalf("delta reused seat = %d, want smallest unused 2", delta.Viewer.Seat)
	}
	snapshot, err := registry.Snapshot(host.Code, "host-session")
	if err != nil {
		t.Fatal(err)
	}
	wantUsernames := []string{"Zed", "Delta", "Charlie"}
	for i, view := range snapshot.Players {
		if view.Seat != i+1 || view.Username != wantUsernames[i] {
			t.Fatalf("sorted player %d = seat %d %q, want seat %d %q", i, view.Seat, view.Username, i+1, wantUsernames[i])
		}
	}

	reconnected, err := registry.Join(host.Code, "charlie-new-session", "charlie")
	if err != nil {
		t.Fatal(err)
	}
	if reconnected.Viewer.Seat != 3 || reconnected.Viewer.ID != charlie.Viewer.ID {
		t.Fatalf("reconnect changed seat/identity: seat=%d id=%q", reconnected.Viewer.Seat, reconnected.Viewer.ID)
	}

	activeRegistry := NewRegistry()
	room, err := activeRegistry.Create("active-host", "Host")
	if err != nil {
		t.Fatal(err)
	}
	member, err := activeRegistry.Join(room.Code, "active-member", "Member")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := activeRegistry.Start(room.Code, "active-host"); err != nil {
		t.Fatal(err)
	}
	locked, err := activeRegistry.SubmitAction(room.Code, "active-host", Action{Kind: ActionWait})
	if err != nil {
		t.Fatal(err)
	}
	if !locked.Viewer.Locked || locked.Viewer.Seat != 1 {
		t.Fatalf("host lock/seat = %+v", locked.Viewer)
	}
	hostRole := locked.Viewer.Player.Role
	reconnectedHost, err := activeRegistry.Join(room.Code, "host-reconnect", "HOST")
	if err != nil {
		t.Fatal(err)
	}
	if !reconnectedHost.Viewer.Locked || reconnectedHost.Viewer.Seat != 1 || reconnectedHost.Viewer.Player.Role != hostRole {
		t.Fatalf("reconnect lost lock/seat/role: %+v", reconnectedHost.Viewer)
	}
	after, err := activeRegistry.SubmitAction(room.Code, "active-member", Action{Kind: ActionWait})
	if err != nil {
		t.Fatal(err)
	}
	if after.Round != 2 || after.Viewer.Locked || mvpFindPlayer(t, after, member.Viewer.ID).Locked {
		t.Fatalf("reconnected lock did not resolve round: round=%d viewerLocked=%v", after.Round, after.Viewer.Locked)
	}
}

func TestConcurrentSubmitActionsSynchronizeAndNotify(t *testing.T) {
	world := mvpGridWorld(3, 1, game.Pos{X: 0, Y: 0})
	registry, _, _, sessions := mvpActiveFixture(t, 4, world)
	before, changed, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	const players = 4
	start := make(chan struct{})
	results := make(chan error, players)
	var workers sync.WaitGroup
	for i := 0; i < players; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			<-start
			_, err := registry.SubmitAction("TEST01", sessions[i], Action{Kind: ActionWait})
			results <- err
		}(i)
	}
	close(start)
	workers.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatalf("concurrent SubmitAction error: %v", err)
		}
	}
	assertClosed(t, changed)
	final, finalChange, err := registry.Watch("TEST01", sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if final.Revision != before.Revision+players {
		t.Fatalf("revision after concurrent locks = %d, want %d", final.Revision, before.Revision+players)
	}
	if final.Round != 2 {
		t.Fatalf("round after concurrent locks = %d, want 2", final.Round)
	}
	for _, player := range final.Players {
		if player.Locked {
			t.Fatalf("lock remains after concurrent resolution for %q", player.ID)
		}
	}
	assertOpen(t, finalChange)

	duplicateRegistry, _, _, duplicateSessions := mvpActiveFixture(t, 2, world)
	dupBefore, dupChanged, err := duplicateRegistry.Watch("TEST01", duplicateSessions[0])
	if err != nil {
		t.Fatal(err)
	}
	start = make(chan struct{})
	dupResults := make(chan error, 2)
	var dupWorkers sync.WaitGroup
	for i := 0; i < 2; i++ {
		dupWorkers.Add(1)
		go func() {
			defer dupWorkers.Done()
			<-start
			_, err := duplicateRegistry.SubmitAction("TEST01", duplicateSessions[0], Action{Kind: ActionWait})
			dupResults <- err
		}()
	}
	close(start)
	dupWorkers.Wait()
	close(dupResults)
	successes, alreadyLocked := 0, 0
	for err := range dupResults {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrAlreadyLocked):
			alreadyLocked++
		default:
			t.Fatalf("duplicate lock error = %v", err)
		}
	}
	if successes != 1 || alreadyLocked != 1 {
		t.Fatalf("duplicate lock successes=%d alreadyLocked=%d", successes, alreadyLocked)
	}
	assertClosed(t, dupChanged)
	dupAfter, _, err := duplicateRegistry.Watch("TEST01", duplicateSessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if dupAfter.Revision != dupBefore.Revision+1 {
		t.Fatalf("duplicate lock revision = %d, want %d", dupAfter.Revision, dupBefore.Revision+1)
	}
}
