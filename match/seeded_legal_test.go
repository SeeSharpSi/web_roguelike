package match

import (
	"reflect"
	"testing"

	"seesharpsi/web_roguelike/game"
)

func TestSeededRegistryIsDeterministic(t *testing.T) {
	run := func(seed uint64) (Snapshot, Snapshot) {
		registry := NewSeededRegistry(seed)
		host, err := registry.Create("session-host", "Alice")
		if err != nil {
			t.Fatal(err)
		}
		member, err := registry.Join(host.Code, "session-member", "Bob")
		if err != nil {
			t.Fatal(err)
		}
		started, err := registry.Start(host.Code, "session-host")
		if err != nil {
			t.Fatal(err)
		}
		_ = member
		return host, started
	}

	firstHost, firstStarted := run(42)
	secondHost, secondStarted := run(42)

	if firstHost.Code != secondHost.Code {
		t.Fatalf("room code = %q vs %q, want deterministic", firstHost.Code, secondHost.Code)
	}
	if !reflect.DeepEqual(firstHost.World, secondHost.World) {
		t.Fatal("seeded worlds differ for identical seed")
	}
	if !reflect.DeepEqual(firstHost.Viewer.Player, secondHost.Viewer.Player) {
		t.Fatalf("host character differs: %+v vs %+v", firstHost.Viewer.Player, secondHost.Viewer.Player)
	}
	if len(firstStarted.Players) != len(secondStarted.Players) {
		t.Fatalf("seeded player count differs: %d vs %d", len(firstStarted.Players), len(secondStarted.Players))
	}
	for index := range firstStarted.Players {
		firstPlayer := firstStarted.Players[index]
		secondPlayer := secondStarted.Players[index]
		if firstPlayer.Seat != secondPlayer.Seat ||
			firstPlayer.Username != secondPlayer.Username ||
			!reflect.DeepEqual(firstPlayer.Player, secondPlayer.Player) ||
			firstPlayer.Locked != secondPlayer.Locked {
			t.Fatalf("seeded player %d differs: %+v vs %+v", index, firstPlayer, secondPlayer)
		}
	}
	if !reflect.DeepEqual(firstStarted.Intruders, secondStarted.Intruders) {
		t.Fatalf("seeded intruders differ: %+v vs %+v", firstStarted.Intruders, secondStarted.Intruders)
	}

	otherHost, _ := run(43)
	if otherHost.Code == firstHost.Code && reflect.DeepEqual(otherHost.World, firstHost.World) {
		t.Fatal("different seed produced identical room code and world")
	}
}

func legalFixture() Snapshot {
	room := &game.Room{
		NWall: game.Wall{Type: game.WallDestructible, Health: 50},
		SWall: game.Wall{Type: game.WallIndestructible},
		EWall: game.Wall{Type: game.WallEmpty},
		WWall: game.Wall{Type: game.WallIndestructible},
		Items: []game.Item{{Type: game.ItemClapper}},
	}
	pos := game.Pos{X: 2, Y: 2}
	eastOne := game.Pos{X: 3, Y: 2}
	eastTwo := game.Pos{X: 4, Y: 2}
	eastRoomOne := &game.Room{WWall: game.Wall{Type: game.WallEmpty}, EWall: game.Wall{Type: game.WallEmpty}}
	eastRoomTwo := &game.Room{WWall: game.Wall{Type: game.WallEmpty}}
	world := game.Map{
		Width:  5,
		Length: 5,
		Rooms: map[game.Pos]*game.Room{
			pos:     room,
			eastOne: eastRoomOne,
			eastTwo: eastRoomTwo,
		},
		StartPos: pos,
		Explored: map[game.Pos]*game.Room{pos: room},
	}
	viewer := ParticipantView{
		ID:       "p1",
		Username: "Alice",
		Seat:     1,
		Player: game.Player{
			Name:     "Ada",
			Alive:    true,
			Health:   90,
			Stamina:  80,
			Strength: 0.95,
			Position: pos,
			Role:     game.Role{Kind: game.RoleSurvive},
			Inventory: []game.Item{
				{Type: game.ItemBandage},
				{Type: game.ItemCharge},
				{Type: game.ItemClapper},
				{Type: game.ItemKeycard},
			},
		},
	}
	other := ParticipantView{
		ID:       "p2",
		Username: "Bob",
		Seat:     2,
		Player: game.Player{
			Name:     "Bo",
			Alive:    true,
			Health:   90,
			Stamina:  80,
			Strength: 0.95,
			Position: pos,
		},
	}
	return Snapshot{
		Code:         "ABCDEF",
		Status:       Active,
		HostPlayerID: "p1",
		Players:      []ParticipantView{viewer, other},
		Viewer:       viewer,
		World:        world,
		Moves: game.PossibleMoves{
			East: game.MoveOption{Possible: true},
		},
		Round:     1,
		MaxRounds: DefaultMaxRounds,
		Intruders: []game.Enemy{
			game.NewIntruder("intruder-1", pos),
		},
	}
}

func TestLegalActionsCoverPlayerOptionsWithoutPlayerTargets(t *testing.T) {
	snapshot := legalFixture()
	actions := LegalActions(snapshot)
	ids := make([]string, 0, len(actions))
	for _, action := range actions {
		ids = append(ids, action.ID)
	}
	want := []string{
		"wait",
		"move_east",
		"pickup:clapper",
		"drop_item:bandage",
		"drop_item:charge",
		"drop_item:clapper",
		"drop_item:keycard",
		"use_item:bandage",
		"use_item:bandage:player:p2",
		"use_item:charge:north",
		"use_item:clapper:east:1",
		"use_item:clapper:east:2",
		"attack:intruder:intruder-1",
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("legal action ids = %v, want %v", ids, want)
	}
	for _, action := range actions {
		if action.Kind == ActionAttack && action.Action.TargetKind != TargetIntruder {
			t.Fatalf("legal attack targets non-intruder: %+v", action)
		}
		if action.ID == "use_item:keycard" {
			t.Fatal("keycard should not expose a use action")
		}
	}
	found, ok := FindLegalAction(snapshot, "use_item:charge:north")
	if !ok || found.Action.Kind != ActionUseItem || found.Action.Item != game.ItemCharge || found.Action.Direction != "north" {
		t.Fatalf("FindLegalAction charge = %+v, %v", found, ok)
	}
	if _, ok := FindLegalAction(snapshot, "attack:player:p2"); ok {
		t.Fatal("player-target attack found in legal actions")
	}
}

func TestLegalActionsEmptyWhenLockedDeadOrInactive(t *testing.T) {
	locked := legalFixture()
	locked.Viewer.Locked = true
	if len(LegalActions(locked)) != 0 {
		t.Fatal("locked viewer should have no legal actions")
	}
	dead := legalFixture()
	dead.Viewer.Player.Alive = false
	if len(LegalActions(dead)) != 0 {
		t.Fatal("dead viewer should have no legal actions")
	}
	lobby := legalFixture()
	lobby.Status = Lobby
	if len(LegalActions(lobby)) != 0 {
		t.Fatal("lobby viewer should have no legal actions")
	}
	fullInventory := legalFixture()
	fullInventory.Viewer.Player.Inventory = make([]game.Item, game.MaxInventory)
	if actions := LegalActions(fullInventory); len(actions) > 0 {
		for _, action := range actions {
			if action.Kind == ActionPickup {
				t.Fatalf("full inventory offered pickup: %+v", action)
			}
		}
	}
}

func TestHostActions(t *testing.T) {
	lobby := legalFixture()
	lobby.Status = Lobby
	lobbyActions := HostActions(lobby)
	if len(lobbyActions) != 1 || lobbyActions[0].ID != "start" {
		t.Fatalf("lobby host actions = %+v, want start", lobbyActions)
	}

	active := legalFixture()
	activeActions := HostActions(active)
	ids := make([]string, 0, len(activeActions))
	for _, action := range activeActions {
		ids = append(ids, action.ID)
	}
	if !reflect.DeepEqual(ids, []string{"resolve", "finish"}) {
		t.Fatalf("active host actions = %v, want [resolve finish]", ids)
	}

	nonHost := legalFixture()
	nonHost.Viewer = nonHost.Players[1]
	if len(HostActions(nonHost)) != 0 {
		t.Fatal("non-host should have no host actions")
	}

	finished := legalFixture()
	finished.Status = Finished
	if len(HostActions(finished)) != 0 {
		t.Fatal("finished room should have no host actions")
	}
}
