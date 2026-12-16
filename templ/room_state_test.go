package templ

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/match"
)

func testSingleRoomMap() game.Map {
	position := game.Pos{X: 0, Y: 0}
	room := &game.Room{
		NWall: game.Wall{Type: game.WallIndestructible},
		EWall: game.Wall{Type: game.WallIndestructible},
		SWall: game.Wall{Type: game.WallIndestructible},
		WWall: game.Wall{Type: game.WallIndestructible},
	}
	return game.Map{
		Width:    1,
		Length:   1,
		Rooms:    map[game.Pos]*game.Room{position: room},
		Explored: map[game.Pos]*game.Room{position: room},
	}
}

func TestMapViewerAndCrewAtPositionRequireAlivePlayers(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	players := []MapPlayer{
		{ID: "dead-viewer", Name: "Dead Viewer", Position: position, IsViewer: true, Alive: false, Number: 1},
		{ID: "alive-crew", Name: "Alive Crew", Position: position, Alive: true, Number: 2},
		{ID: "dead-crew", Name: "Dead Crew", Position: position, Alive: false, Number: 3},
	}

	if _, index, ok := mapViewerAtPosition(players, position); ok {
		t.Fatalf("dead viewer was found at position with index %d", index)
	}
	crewIndexes := mapCrewIndexesAtPosition(players, position)
	if len(crewIndexes) != 1 || crewIndexes[0] != 1 {
		t.Fatalf("crew indexes at position = %v, want only alive crew index [1]", crewIndexes)
	}

	players[0].Alive = true
	if _, index, ok := mapViewerAtPosition(players, position); !ok || index != 0 {
		t.Fatalf("alive viewer lookup = (index %d, ok %t), want (0, true)", index, ok)
	}
}

func TestMapWithPlayersOmitsDeadParticipantsFromMarkers(t *testing.T) {
	m := testSingleRoomMap()
	position := game.Pos{X: 0, Y: 0}
	players := []MapPlayer{
		{ID: "dead-viewer", Name: "Dead Viewer", Position: position, IsViewer: true, Alive: false, Number: 1},
		{ID: "alive-crew", Name: "Alive Crew", Position: position, Alive: true, Number: 2},
		{ID: "dead-crew", Name: "Dead Crew", Position: position, Alive: false, Number: 3},
	}

	var output bytes.Buffer
	if err := MapWithPlayers(m, game.Player{Alive: true, Position: position}, players).Render(context.Background(), &output); err != nil {
		t.Fatalf("render map with dead participants: %v", err)
	}
	html := output.String()

	if strings.Contains(html, "dead-viewer") || strings.Contains(html, "dead-crew") {
		t.Fatalf("dead participant marker leaked into map markup: %s", html)
	}
	if !strings.Contains(html, `data-player-id="alive-crew"`) {
		t.Fatalf("alive crew marker missing from map markup: %s", html)
	}
	if strings.Contains(html, "viewer-marker") {
		t.Fatalf("dead viewer rendered a viewer marker: %s", html)
	}
}

func TestMapPlayersPropagatesAliveState(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	snapshot := match.Snapshot{
		Viewer: match.ParticipantView{ID: "viewer-id"},
		Players: []match.ParticipantView{
			{ID: "viewer-id", Username: "Viewer", Player: game.Player{Name: "Ada", Alive: false, Position: position}},
			{ID: "crew-id", Username: "Crew", Player: game.Player{Name: "Bo", Alive: true, Position: position}},
		},
	}

	players := mapPlayers(snapshot)
	if len(players) != 2 {
		t.Fatalf("mapPlayers returned %d players, want 2", len(players))
	}
	if players[0].Alive || !players[0].IsViewer {
		t.Errorf("viewer map player = %+v, want dead viewer", players[0])
	}
	if !players[1].Alive || players[1].IsViewer {
		t.Errorf("crew map player = %+v, want alive crew", players[1])
	}
}

func TestRoomStateRendersInactiveStatusWithoutUsernames(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := testSingleRoomMap()
	viewer := match.ParticipantView{
		ID:       "viewer-id",
		Username: "Mira <Lead>",
		Player: game.Player{
			Name:     "Ada",
			Alive:    false,
			Health:   42,
			Stamina:  50,
			Strength: 0.9,
			Position: position,
		},
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Scout & Co",
		Player: game.Player{
			Name:     "Bo",
			Alive:    true,
			Health:   88,
			Stamina:  60,
			Strength: 0.95,
			Position: position,
		},
	}
	snapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: viewer.ID,
		Players:      []match.ParticipantView{viewer, crew},
		Viewer:       viewer,
		World:        world,
	}

	var output bytes.Buffer
	if err := RoomState(snapshot, "").Render(context.Background(), &output); err != nil {
		t.Fatalf("render room state: %v", err)
	}
	html := output.String()

	for _, fragment := range []string{
		`<span class="viewer-name">Ada</span>`,
		`<span class="brand-room-code">ABCDEF</span>`,
		`<span class="crew-name">Ada</span>`,
		`<span class="crew-name">Bo</span>`,
		`<h2 id="vitals-heading">VITALS</h2>`,
		`N: Standard wall. S: Standard wall. E: Standard wall. W: Standard wall.`,
		`<span class="legend-wall legend-hidden" aria-hidden="true"></span><span>Hidden door</span>`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("room state missing fragment %q", fragment)
		}
	}
	for _, forbidden := range []string{
		`viewer-username`,
		`crew-username`,
		`PLAYING AS`,
		`ROOM CODE ·`,
		`invite-address`,
		`module-subtitle`,
		`readout-eyebrow`,
		`CURRENT ROOM /`,
		`P1 / VITALS`,
		`@Mira`,
		`@Scout`,
		`<Lead>`,
	} {
		if strings.Contains(html, forbidden) {
			t.Errorf("room state still contains removed fragment %q", forbidden)
		}
	}

	viewerRow := participantRow(t, html, viewer.ID)
	for _, fragment := range []string{
		`<span class="host-badge">Host</span>`,
		`<span class="you-badge">You</span>`,
		`<span class="crew-life-status">INACTIVE</span>`,
	} {
		if !strings.Contains(viewerRow, fragment) {
			t.Errorf("viewer/host row missing fragment %q: %s", fragment, viewerRow)
		}
	}
	crewRow := participantRow(t, html, crew.ID)
	for _, fragment := range []string{
		`<span class="crew-life-status">ALIVE</span>`,
	} {
		if !strings.Contains(crewRow, fragment) {
			t.Errorf("crew row missing fragment %q: %s", fragment, crewRow)
		}
	}
	if strings.Contains(crewRow, "host-badge") || strings.Contains(crewRow, "you-badge") {
		t.Errorf("non-host crew row has host/viewer badge: %s", crewRow)
	}
}

func TestRoomDescriptionAbbreviatesWallsInCompassOrder(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	room := &game.Room{
		NWall: game.Wall{Type: game.WallDoor},
		SWall: game.Wall{Type: game.WallDestructible, Health: 2},
		EWall: game.Wall{Type: game.WallEmpty},
		WWall: game.Wall{Type: game.WallHiddenDoor},
	}
	snapshot := match.Snapshot{
		Viewer: match.ParticipantView{Player: game.Player{Position: position}},
		World: game.Map{
			Width:    1,
			Length:   1,
			Rooms:    map[game.Pos]*game.Room{position: room},
			Explored: map[game.Pos]*game.Room{position: room},
		},
	}

	walls := currentRoomWalls(snapshot)
	gotDirections := make([]string, 0, len(walls))
	for _, wall := range walls {
		gotDirections = append(gotDirections, wall.Direction)
	}
	if strings.Join(gotDirections, ",") != "N,S,E,W" {
		t.Fatalf("wall directions = %v, want N,S,E,W", gotDirections)
	}
	const want = "N: Closed door. S: Destructible wall · 2 integrity. E: Open passage. W: Closed hidden door."
	if got := roomDescription(snapshot); got != want {
		t.Fatalf("roomDescription = %q, want %q", got, want)
	}
}

func TestAttackTargetsOnlyIncludeLivingIntrudersInViewerRoom(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	distant := game.Pos{X: 1, Y: 0}
	snapshot := match.Snapshot{
		Status: match.Active,
		Viewer: match.ParticipantView{
			ID:     "viewer-id",
			Player: game.Player{Name: "Ada", Alive: true, Position: position},
		},
		Players: []match.ParticipantView{
			{ID: "viewer-id", Username: "Lead", Player: game.Player{Name: "Ada", Alive: true, Position: position}},
			{ID: "crew-id", Username: "Scout", Player: game.Player{Name: "Bo", Alive: true, Position: position}},
		},
		Intruders: []game.Enemy{
			{ID: "intruder-here", Alive: true, Health: 40, Type: game.EnemyAlien, Position: position},
			{ID: "intruder-dead", Alive: false, Health: 0, Type: game.EnemyAlien, Position: position},
			{ID: "intruder-far", Alive: true, Health: 50, Type: game.EnemyHuman, Position: distant},
		},
	}

	targets := attackTargets(snapshot)
	if len(targets) != 1 {
		t.Fatalf("attackTargets returned %d targets, want 1: %+v", len(targets), targets)
	}
	if targets[0].Kind != string(match.TargetIntruder) || targets[0].ID != "intruder-here" {
		t.Fatalf("attack target = %+v, want intruder-here", targets[0])
	}
	for _, target := range targets {
		if target.Kind != string(match.TargetIntruder) {
			t.Fatalf("attackTargets exposed non-intruder target %+v", target)
		}
	}
}

func TestHiddenDoorPaletteAndLegendStyles(t *testing.T) {
	if got := wallColor(game.WallHiddenDoor); got != "#8E7CD8" {
		t.Fatalf("hidden door wall color = %q, want #8E7CD8", got)
	}
	if wallColor(game.WallHiddenDoor) == wallColor(game.WallDoor) {
		t.Fatal("hidden door color must be distinct from normal door color")
	}

	mapCSS, err := os.ReadFile("../static/map.css")
	if err != nil {
		t.Fatalf("read map stylesheet: %v", err)
	}
	if !strings.Contains(string(mapCSS), "--map-wall-hidden: #8E7CD8;") {
		t.Fatal("map stylesheet does not define --map-wall-hidden: #8E7CD8")
	}
	stylesCSS, err := os.ReadFile("../static/styles.css")
	if err != nil {
		t.Fatalf("read styles stylesheet: %v", err)
	}
	if !strings.Contains(string(stylesCSS), ".legend-hidden") || !strings.Contains(string(stylesCSS), "#8E7CD8") {
		t.Fatal("styles stylesheet does not style .legend-hidden with #8E7CD8")
	}
}

func participantRow(t *testing.T, html, playerID string) string {
	t.Helper()
	marker := `data-player-id="` + playerID + `"`
	search := 0
	for {
		index := strings.Index(html[search:], marker)
		if index < 0 {
			t.Fatalf("room state has no roster row for player %q", playerID)
		}
		markerStart := search + index
		liStart := strings.LastIndex(html[:markerStart], "<li")
		if liStart >= 0 && strings.Contains(html[liStart:markerStart], "player-row") {
			end := strings.Index(html[markerStart:], "</li>")
			if end < 0 {
				t.Fatalf("room state row for player %q is not closed", playerID)
			}
			return html[markerStart : markerStart+end]
		}
		search = markerStart + len(marker)
	}
}

func TestMapPlayersUsesSeatWithIndexFallback(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	snapshot := match.Snapshot{
		Viewer: match.ParticipantView{ID: "first"},
		Players: []match.ParticipantView{
			{ID: "first", Username: "First", Seat: 0, Player: game.Player{Name: "Ada", Position: position}},
			{ID: "second", Username: "Second", Seat: 4, Player: game.Player{Name: "Bo", Position: position}},
			{ID: "third", Username: "Third", Seat: 0, Player: game.Player{Name: "Cy", Position: position}},
		},
	}
	players := mapPlayers(snapshot)
	if len(players) != 3 {
		t.Fatalf("mapPlayers returned %d players, want 3", len(players))
	}
	if players[0].Number != 1 || players[1].Number != 4 || players[2].Number != 3 {
		t.Fatalf("map marker numbers = [%d, %d, %d], want [1, 4, 3]", players[0].Number, players[1].Number, players[2].Number)
	}
	if got := playerNumber(snapshot, "second"); got != 4 {
		t.Fatalf("playerNumber(second) = %d, want 4", got)
	}
	if got := playerNumber(snapshot, "third"); got != 3 {
		t.Fatalf("playerNumber(third fallback) = %d, want 3", got)
	}
}
