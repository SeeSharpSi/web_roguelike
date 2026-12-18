package gameapi

import (
	"encoding/json"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/match"
)

func apiFixture() match.Snapshot {
	pos := game.Pos{X: 2, Y: 2}
	room := &game.Room{
		NWall: game.Wall{Type: game.WallDestructible, Health: 50},
		SWall: game.Wall{Type: game.WallIndestructible},
		EWall: game.Wall{Type: game.WallEmpty},
		WWall: game.Wall{Type: game.WallDoor},
		Items: []game.Item{{Type: game.ItemBandage}},
	}
	eastOne := game.Pos{X: 3, Y: 2}
	eastTwo := game.Pos{X: 4, Y: 2}
	world := game.Map{
		Width:  5,
		Length: 5,
		Rooms: map[game.Pos]*game.Room{
			pos:     room,
			eastOne: {WWall: game.Wall{Type: game.WallEmpty}, EWall: game.Wall{Type: game.WallEmpty}},
			eastTwo: {WWall: game.Wall{Type: game.WallEmpty}},
		},
		StartPos: pos,
		Explored: map[game.Pos]*game.Room{pos: room},
	}
	viewer := match.ParticipantView{
		ID:       "p1",
		Username: "Alice",
		Seat:     1,
		Player: game.Player{
			Name:            "Ada",
			Alive:           true,
			Health:          88,
			Stamina:         70,
			Strength:        0.95,
			Position:        pos,
			Role:            game.Role{Kind: game.RoleKillPlayer, TargetSeat: 2},
			Inventory:       []game.Item{{Type: game.ItemCharge}, {Type: game.ItemClapper}},
			FoundKeycard:    true,
			IntrudersKilled: 1,
		},
	}
	other := match.ParticipantView{
		ID:       "p2",
		Username: "Bob",
		Seat:     2,
		Player: game.Player{
			Name:     "Bo",
			Alive:    true,
			Health:   80,
			Stamina:  60,
			Strength: 0.9,
			Position: pos,
		},
	}
	return match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: "p1",
		Players:      []match.ParticipantView{viewer, other},
		Viewer:       viewer,
		World:        world,
		Revision:     7,
		Moves: game.PossibleMoves{
			East: game.MoveOption{Possible: true},
			West: game.MoveOption{Possible: true, ThroughDoor: true},
		},
		Round:     2,
		MaxRounds: match.DefaultMaxRounds,
		Log:       []string{"Round 2 begins."},
		Noise:     map[game.Pos]int{pos: 2},
		Intruders: []game.Enemy{
			game.NewIntruder("intruder-1", pos),
		},
	}
}

func TestBuildObservationViewerAndActions(t *testing.T) {
	observation := Build(apiFixture())
	if observation.SchemaVersion != SchemaVersion {
		t.Fatalf("schema version = %d, want %d", observation.SchemaVersion, SchemaVersion)
	}
	if observation.Room.Code != "ABCDEF" || observation.Room.Status != "active" ||
		observation.Room.Round != 2 || observation.Room.MaxRounds != match.DefaultMaxRounds ||
		observation.Room.Revision != 7 || observation.Room.HostSeat != 1 {
		t.Fatalf("room view = %+v", observation.Room)
	}
	if observation.Viewer.Seat != 1 || observation.Viewer.Username != "Alice" ||
		observation.Viewer.CharacterName != "Ada" || !observation.Viewer.IsHost ||
		!observation.Viewer.FoundKeycard || observation.Viewer.IntrudersKilled != 1 {
		t.Fatalf("viewer view = %+v", observation.Viewer)
	}
	if observation.Viewer.Role == nil || observation.Viewer.Role.Kind != "kill_player" ||
		observation.Viewer.Role.TargetSeat != 2 || observation.Viewer.Role.Objective != "Eliminate player 2 indirectly: direct attacks on players are forbidden; the target must die to intruders, hazards, or area effects." {
		t.Fatalf("viewer role = %+v", observation.Viewer.Role)
	}
	if len(observation.Crew) != 2 || observation.Crew[0].Seat != 1 || observation.Crew[1].Seat != 2 {
		t.Fatalf("crew = %+v", observation.Crew)
	}
	if observation.CurrentRoom.Position.Coordinate != "C3" {
		t.Fatalf("current room coordinate = %q, want C3", observation.CurrentRoom.Position.Coordinate)
	}
	if observation.CurrentRoom.Walls.North.Type != game.WallDestructible ||
		observation.CurrentRoom.Walls.North.Health != 50 ||
		!observation.CurrentRoom.Walls.North.Destructible ||
		!observation.CurrentRoom.Walls.East.Passable ||
		!observation.CurrentRoom.Walls.West.Door {
		t.Fatalf("walls = %+v", observation.CurrentRoom.Walls)
	}
	if len(observation.CurrentRoom.Items) != 1 || observation.CurrentRoom.Items[0].Type != game.ItemBandage ||
		len(observation.CurrentRoom.Intruders) != 1 || observation.CurrentRoom.Noise != 2 {
		t.Fatalf("current room = %+v", observation.CurrentRoom)
	}
	if len(observation.VisibleIntruders) != 1 || observation.VisibleIntruders[0].ID != "intruder-1" ||
		observation.VisibleIntruders[0].Position.Coordinate != "C3" {
		t.Fatalf("visible intruders = %+v", observation.VisibleIntruders)
	}
	if len(observation.VisibleNoise) != 1 || observation.VisibleNoise[0].Amount != 2 {
		t.Fatalf("visible noise = %+v", observation.VisibleNoise)
	}

	legalIDs := make([]string, 0, len(observation.LegalActions))
	for _, action := range observation.LegalActions {
		legalIDs = append(legalIDs, action.ID)
		if action.ID == "" || action.Kind == "" || action.Label == "" || action.Request.Action == "" {
			t.Fatalf("incomplete legal action = %+v", action)
		}
		if action.Kind == "attack" && action.Request.TargetKind != "intruder" {
			t.Fatalf("attack action targets %q", action.Request.TargetKind)
		}
	}
	for _, want := range []string{
		"wait",
		"move_east",
		"move_west",
		"pickup:bandage",
		"drop_item:charge",
		"drop_item:clapper",
		"use_item:charge:north",
		"use_item:charge:west",
		"use_item:clapper:east:1",
		"use_item:clapper:east:2",
		"attack:intruder:intruder-1",
	} {
		found := false
		for _, id := range legalIDs {
			if id == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("legal actions missing %q: %v", want, legalIDs)
		}
	}
	if len(observation.Viewer.LegalActions) != len(observation.LegalActions) {
		t.Fatalf("viewer legal actions len = %d, want %d", len(observation.Viewer.LegalActions), len(observation.LegalActions))
	}
	if len(observation.HostActions) != 2 {
		t.Fatalf("host actions = %+v, want resolve and finish", observation.HostActions)
	}
	if observation.Results != nil {
		t.Fatalf("results exposed before finish: %+v", observation.Results)
	}
}

func TestBuildObservationExposesCyborgDisguiseAndKeycard(t *testing.T) {
	snapshot := apiFixture()
	cyborg := game.NewEnemy("intruder-1", game.EnemyCyborg, snapshot.Viewer.Player.Position)
	cyborg.DisguiseSeat = 2
	cyborg.KeycardUses = 3
	snapshot.Intruders = []game.Enemy{cyborg}
	observation := Build(snapshot)
	if len(observation.VisibleIntruders) != 1 {
		t.Fatalf("visible intruders = %+v", observation.VisibleIntruders)
	}
	intruder := observation.VisibleIntruders[0]
	if intruder.Type != game.EnemyCyborg || intruder.DisguiseSeat != 2 || !intruder.HasKeycard || intruder.KeycardUses != 3 {
		t.Fatalf("cyborg view = %+v", intruder)
	}
	if len(observation.CurrentRoom.Intruders) != 1 || observation.CurrentRoom.Intruders[0].DisguiseSeat != 2 {
		t.Fatalf("current room intruders = %+v", observation.CurrentRoom.Intruders)
	}
	payload, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, field := range []string{`"disguise_seat":2`, `"has_keycard":true`, `"keycard_uses":3`} {
		if !strings.Contains(text, field) {
			t.Errorf("observation JSON missing %s", field)
		}
	}
}

func TestBuildObservationFinishedRevealsResults(t *testing.T) {
	snapshot := apiFixture()
	snapshot.Status = match.Finished
	snapshot.EndReason = "The round limit was reached."
	snapshot.Players[1].Player.Role = game.Role{Kind: game.RoleSurvive}
	snapshot.Players[1].ObjectiveComplete = true
	snapshot.Players[1].Winner = true
	observation := Build(snapshot)
	if len(observation.Results) != 2 {
		t.Fatalf("results count = %d, want 2", len(observation.Results))
	}
	if observation.Results[1].Role.Kind != "survive" || !observation.Results[1].Winner || !observation.Results[1].ObjectiveComplete {
		t.Fatalf("result = %+v", observation.Results[1])
	}
	if len(observation.LegalActions) != 0 || len(observation.HostActions) != 0 {
		t.Fatalf("finished observation exposes actions: legal=%v host=%v", observation.LegalActions, observation.HostActions)
	}
}

func TestObservationJSONShape(t *testing.T) {
	payload, err := json.Marshal(Build(apiFixture()))
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, field := range []string{
		`"schema_version":1`,
		`"legal_actions"`,
		`"host_actions"`,
		`"current_room"`,
		`"visible_intruders"`,
		`"visible_noise"`,
		`"username":"Bob"`,
	} {
		if !strings.Contains(text, field) {
			t.Errorf("observation JSON missing %s", field)
		}
	}
	if strings.Contains(text, `"results"`) {
		t.Error("active observation JSON contains results")
	}
}

func TestBuildObservationExposesItemDetailsWallStateAndArmedCharges(t *testing.T) {
	snapshot := apiFixture()
	pos := snapshot.Viewer.Player.Position
	snapshot.Viewer.Player.Inventory = []game.Item{
		{Type: game.ItemBandage, Power: 17},
		{Type: game.ItemKeycard, Uses: 0},
		{Type: game.ItemAmmo38, Count: 5},
		{Type: game.ItemRevolver, Loaded: 2},
		{Type: game.ItemGrenade, Power: 28},
	}
	snapshot.World.Rooms[pos].Items = []game.Item{
		{Type: game.ItemKeycard, Uses: 3},
		{Type: game.ItemClapper},
	}
	snapshot.World.Rooms[pos].NWall = game.Wall{Type: game.WallDoor, Open: true, Broken: true}
	snapshot.World.Rooms[pos].SWall = game.Wall{Type: game.WallDoor}
	snapshot.World.Rooms[pos].WWall = game.Wall{Type: game.WallDoor, Open: true}
	snapshot.ArmedCharges = []match.ArmedCharge{{
		Position:      pos,
		Direction:     "west",
		Damage:        23,
		ExplodesRound: 3,
		OwnerSeat:     1,
	}}
	observation := Build(snapshot)
	inventory := map[string]ItemView{}
	for _, item := range observation.Viewer.Inventory {
		inventory[item.Type] = item
	}
	if item := inventory[game.ItemBandage]; item.Power != 17 || !strings.Contains(item.Description, "heals 17 health") {
		t.Fatalf("bandage view = %+v", item)
	}
	keycard := inventory[game.ItemKeycard]
	if keycard.Uses == nil || *keycard.Uses != 0 || !strings.Contains(keycard.Description, "unusable") {
		t.Fatalf("depleted keycard view = %+v", keycard)
	}
	if item := inventory[game.ItemAmmo38]; item.Count != 5 || !strings.Contains(item.Description, "x5") {
		t.Fatalf("ammo view = %+v", item)
	}
	revolver := inventory[game.ItemRevolver]
	if revolver.Loaded != 2 || revolver.Capacity != 6 || !strings.Contains(revolver.Description, "loaded 2/6") || !strings.Contains(revolver.Description, "firing is not implemented") {
		t.Fatalf("revolver view = %+v", revolver)
	}
	if item := inventory[game.ItemGrenade]; item.Power != 28 || !strings.Contains(item.Description, "deals 28 damage") {
		t.Fatalf("grenade view = %+v", item)
	}
	roomItems := map[string]ItemView{}
	for _, item := range observation.CurrentRoom.Items {
		roomItems[item.Type] = item
	}
	if item := roomItems[game.ItemKeycard]; item.Uses == nil || *item.Uses != 3 {
		t.Fatalf("room keycard view = %+v", item)
	}
	if item := roomItems[game.ItemClapper]; !strings.Contains(item.Description, "2 rooms") {
		t.Fatalf("room clapper view = %+v", item)
	}

	walls := observation.CurrentRoom.Walls
	if !walls.North.Passable || !walls.North.Door || !walls.North.Open || !walls.North.Broken {
		t.Fatalf("broken/open door view = %+v", walls.North)
	}
	if walls.South.Passable || !walls.South.Door || walls.South.Open || walls.South.Broken {
		t.Fatalf("closed door view = %+v", walls.South)
	}
	if !walls.West.Passable || !walls.West.Door || !walls.West.Open || walls.West.Broken {
		t.Fatalf("open door view = %+v", walls.West)
	}
	if len(observation.ArmedCharges) != 1 {
		t.Fatalf("armed charges = %+v", observation.ArmedCharges)
	}
	charge := observation.ArmedCharges[0]
	if charge.Position.Coordinate != "C3" || charge.Direction != "west" || charge.Damage != 23 || charge.ExplodesRound != 3 || charge.OwnerSeat != 1 {
		t.Fatalf("armed charge view = %+v", charge)
	}
	payload, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, field := range []string{`"description":"`, `"uses":0`, `"open":true`, `"broken":true`, `"armed_charges":[`} {
		if !strings.Contains(text, field) {
			t.Errorf("observation JSON missing %s", field)
		}
	}
}

func TestBuildObservationExposesViewerLastActionOutcome(t *testing.T) {
	snapshot := apiFixture()
	snapshot.Viewer.LastActionOutcome = "Failed to pick up .38 special: it was already taken or is no longer in the room."
	snapshot.Viewer.LastActionRound = 2
	snapshot.Players[0].LastActionOutcome = snapshot.Viewer.LastActionOutcome
	snapshot.Players[1].LastActionOutcome = "should stay hidden"
	observation := Build(snapshot)
	if observation.Viewer.LastActionOutcome != snapshot.Viewer.LastActionOutcome || observation.Viewer.LastActionRound != 2 {
		t.Fatalf("viewer outcome = %q round %d", observation.Viewer.LastActionOutcome, observation.Viewer.LastActionRound)
	}
	payload, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, field := range []string{`"last_action_outcome":"Failed to pick up .38 special:`, `"last_action_round":2`} {
		if !strings.Contains(text, field) {
			t.Errorf("observation JSON missing %s", field)
		}
	}
	if strings.Contains(text, "should stay hidden") {
		t.Fatal("other participant outcome leaked into observation")
	}
}
