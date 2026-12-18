package templ_test

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/match"
	"seesharpsi/web_roguelike/templ"
)

func mvpRoomWorld() game.Map {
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

func renderMVPRoomState(t *testing.T, snapshot match.Snapshot) string {
	t.Helper()
	var output bytes.Buffer
	if err := templ.RoomState(snapshot, "").Render(context.Background(), &output); err != nil {
		t.Fatalf("render room state: %v", err)
	}
	return output.String()
}

var actionFormRE = regexp.MustCompile(`(?s)<form[^>]*hx-post="[^"]*/actions"[^>]*>(.*?)</form>`)
var buttonTagRE = regexp.MustCompile(`(?s)<button\b[^>]*>`)

func actionSubmitButtons(html string) []string {
	forms := actionFormRE.FindAllStringSubmatch(html, -1)
	buttons := make([]string, 0)
	for _, form := range forms {
		buttons = append(buttons, buttonTagRE.FindAllString(form[1], -1)...)
	}
	return buttons
}

func assertAllActionButtonsDisabled(t *testing.T, html string) {
	t.Helper()
	buttons := actionSubmitButtons(html)
	if len(buttons) == 0 {
		t.Fatal("expected action forms to render disabled controls")
	}
	for _, button := range buttons {
		if !strings.Contains(button, "disabled") {
			t.Errorf("action submit button is not disabled: %s", button)
		}
	}
}

func TestDirectiveRendersRoleLabelObjectiveAndPlaceholder(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	viewer := match.ParticipantView{
		ID:       "viewer-id",
		Username: "Lead",
		Seat:     1,
		Player: game.Player{
			Name:     "Ada",
			Alive:    true,
			Health:   90,
			Strength: 1,
			Position: position,
			Role:     game.Role{Kind: game.RoleKillPlayer, TargetSeat: 2},
		},
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Scout",
		Seat:     2,
		Player: game.Player{
			Name:     "Bo",
			Alive:    true,
			Health:   80,
			Strength: 1,
			Position: position,
			Role:     game.Role{Kind: game.RoleFindKeycard},
		},
	}
	snapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: viewer.ID,
		Players:      []match.ParticipantView{viewer, crew},
		Viewer:       viewer,
		World:        world,
		Round:        1,
		MaxRounds:    20,
	}
	html := renderMVPRoomState(t, snapshot)
	for _, fragment := range []string{
		`Kill player 2`,
		`Eliminate player 2 indirectly: direct attacks on players are forbidden; the target must die to intruders, hazards, or area effects.`,
		`IN PROGRESS`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("directive card missing %q", fragment)
		}
	}
	if strings.Contains(html, "Find a keycard") || strings.Contains(html, "Recover a keycard") {
		t.Error("other player's hidden role leaked into active room state")
	}

	zeroRoleViewer := viewer
	zeroRoleViewer.Player.Role = game.Role{}
	zeroSnapshot := snapshot
	zeroSnapshot.Viewer = zeroRoleViewer
	zeroHTML := renderMVPRoomState(t, zeroSnapshot)
	for _, fragment := range []string{
		`Awaiting a directive`,
		`No role assigned. Explore to reveal more of the shared sector.`,
		`AWAITING DIRECTIVE`,
	} {
		if !strings.Contains(zeroHTML, fragment) {
			t.Errorf("zero-role directive fallback missing %q", fragment)
		}
	}
}

func TestSimultaneousActionUIAndForms(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	world.Rooms[position].Items = []game.Item{{Type: game.ItemKeycard}, {Type: game.ItemBandage}}
	viewer := match.ParticipantView{
		ID:       "viewer-id",
		Username: "Lead",
		Seat:     1,
		Player: game.Player{
			Name:     "Ada",
			Alive:    true,
			Health:   90,
			Stamina:  70,
			Strength: 1,
			Position: position,
			Role:     game.Role{Kind: game.RoleKillIntruder},
			Inventory: []game.Item{
				{Type: game.ItemBandage},
				{Type: game.ItemCharge},
				{Type: game.ItemClapper},
				{Type: game.ItemKeycard},
			},
			FoundKeycard:    true,
			IntrudersKilled: 1,
		},
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Scout",
		Seat:     2,
		Player: game.Player{
			Name:     "Bo",
			Alive:    true,
			Health:   80,
			Strength: 1,
			Position: position,
		},
		Locked: true,
	}
	third := match.ParticipantView{
		ID:       "third-id",
		Username: "Third",
		Seat:     5,
		Player: game.Player{
			Name:     "Cy",
			Alive:    true,
			Health:   70,
			Strength: 1,
			Position: position,
		},
		Locked: true,
	}
	snapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: viewer.ID,
		Players:      []match.ParticipantView{viewer, crew, third},
		Viewer:       viewer,
		World:        world,
		Round:        1,
		MaxRounds:    20,
		Moves: game.PossibleMoves{
			North: game.MoveOption{Possible: true},
		},
		Log: []string{"Game started.", "Round 1 begins."},
		Intruders: []game.Enemy{
			{ID: "intruder-1", Alive: true, Health: 40, Type: game.EnemyAlien, Position: position},
		},
	}

	html := renderMVPRoomState(t, snapshot)
	for _, fragment := range []string{
		`data-round="1"`,
		`data-max-rounds="20"`,
		`data-locked-count="2"`,
		`data-living-count="3"`,
		`data-viewer-locked="false"`,
		`Round 1 / 20`,
		`2 / 3 LOCKED IN`,
		`ROUND 1 / 20`,
		`id="move-north"`,
		`name="action" value="move"`,
		`name="direction" value="north"`,
		`aria-label="Move north"`,
		`id="action-wait"`,
		`name="action" value="wait"`,
		`aria-label="Wait"`,
		`name="action" value="pickup"`,
		`name="item" value="keycard"`,
		`name="item" value="bandage"`,
		`Pick up Key card`,
		`Pick up Bandage`,
		`name="action" value="use_item"`,
		`name="action" value="drop_item"`,
		`data-use-item="bandage"`,
		`data-use-item="charge"`,
		`data-use-item="clapper"`,
		`aria-label="Direction for Charge"`,
		`name="target_kind" value="intruder"`,
		`name="target_id" value="intruder-1"`,
		`Attack Intruder`,
		`<span class="lock-count" data-round-status>2 / 3 LOCKED IN</span>`,
		`Game started.`,
		`Round 1 begins.`,
		`KEYCARD:`,
		`RECOVERED`,
		`INTRUDERS DOWN: 1`,
		`P5`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("active simultaneous room state missing %q", fragment)
		}
	}
	if !strings.Contains(html, `id="move-north" method="post" action="/rooms/ABCDEF/actions" hx-post="/rooms/ABCDEF/actions" hx-target="#room-state" hx-swap="outerMorph" hx-sync="#room-sync:queue" hx-disable="find button"`) {
		t.Error("movement form lost required HTMX contract")
	}
	if strings.Contains(html, `data-use-item="keycard"`) {
		t.Error("keycard rendered an active use form instead of a passive token")
	}
	for _, fragment := range []string{
		`data-use-target="crew-id"`,
		`name="target_kind" value="player"`,
		`name="target_id" value="crew-id"`,
		`Heal P2 Bo`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("same-room bandage teammate form missing %q", fragment)
		}
	}
	for _, forbidden := range []string{
		`Attack Bo`,
		`Round 1 / 20 ·`,
		`P1 / VITALS`,
		`<small>/ 06</small></strong>`,
	} {
		if strings.Contains(html, forbidden) {
			t.Errorf("active simultaneous room state still contains removed fragment %q", forbidden)
		}
	}
	buttons := actionSubmitButtons(html)
	enabledFound := false
	for _, button := range buttons {
		if !strings.Contains(button, "disabled") {
			enabledFound = true
			break
		}
	}
	if !enabledFound {
		t.Error("active unlocked viewer has no enabled action submit controls")
	}
	// The north move is possible and enabled, while blocked directions are disabled.
	northForm := regexp.MustCompile(`(?s)<form id="move-north"[^>]*>(.*?)</form>`).FindStringSubmatch(html)
	if len(northForm) != 2 || strings.Contains(northForm[1], "disabled") {
		t.Error("possible north move should be enabled for active unlocked viewer")
	}
	blockedForm := regexp.MustCompile(`(?s)<form id="move-south"[^>]*>(.*?)</form>`).FindStringSubmatch(html)
	if len(blockedForm) != 2 || !strings.Contains(blockedForm[1], "disabled") {
		t.Error("blocked south move should stay disabled")
	}
}

func TestAttackPanelEmptyWhenOnlyCrewShareRoom(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	viewer := match.ParticipantView{
		ID:       "viewer-id",
		Username: "Lead",
		Seat:     1,
		Player:   game.Player{Name: "Ada", Alive: true, Health: 90, Strength: 1, Position: position},
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Scout",
		Seat:     2,
		Player:   game.Player{Name: "Bo", Alive: true, Health: 80, Strength: 1, Position: position},
	}
	snapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: viewer.ID,
		Players:      []match.ParticipantView{viewer, crew},
		Viewer:       viewer,
		World:        world,
		Round:        1,
		MaxRounds:    20,
	}
	html := renderMVPRoomState(t, snapshot)
	if !strings.Contains(html, `No intruders in this room to attack.`) {
		t.Error("attack panel empty state should explain there are no intruders to attack")
	}
	for _, forbidden := range []string{
		`attack-form`,
		`data-target-kind="player"`,
		`name="target_kind" value="player"`,
		`Attack Bo`,
		`No living crew or intruders`,
	} {
		if strings.Contains(html, forbidden) {
			t.Errorf("crew-only room rendered player-target attack UI %q", forbidden)
		}
	}
}

func TestLockedAndDeadViewerDisableAllActionSubmits(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	world.Rooms[position].Items = []game.Item{{Type: game.ItemBandage}}
	baseViewer := match.ParticipantView{
		ID:       "viewer-id",
		Username: "Lead",
		Seat:     1,
		Player: game.Player{
			Name:      "Ada",
			Alive:     true,
			Health:    90,
			Strength:  1,
			Position:  position,
			Role:      game.Role{Kind: game.RoleSurvive},
			Inventory: []game.Item{{Type: game.ItemBandage}, {Type: game.ItemCharge}},
		},
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Scout",
		Seat:     2,
		Player: game.Player{
			Name:     "Bo",
			Alive:    true,
			Health:   80,
			Strength: 1,
			Position: position,
		},
	}

	lockedViewer := baseViewer
	lockedViewer.Locked = true
	lockedSnapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: crew.ID,
		Players:      []match.ParticipantView{lockedViewer, crew},
		Viewer:       lockedViewer,
		World:        world,
		Round:        3,
		MaxRounds:    20,
		Moves:        game.PossibleMoves{North: game.MoveOption{Possible: true}},
		Log:          []string{"Round 3 begins."},
	}
	lockedHTML := renderMVPRoomState(t, lockedSnapshot)
	if !strings.Contains(lockedHTML, "ACTION LOCKED — WAITING FOR CREW") {
		t.Error("locked viewer does not show prominent waiting lock banner")
	}
	if !strings.Contains(lockedHTML, `data-viewer-locked="true"`) {
		t.Error("locked viewer snapshot missing data-viewer-locked")
	}
	if strings.Contains(lockedHTML, "attack-form") {
		t.Error("locked viewer should not see attack action forms")
	}
	assertAllActionButtonsDisabled(t, lockedHTML)

	deadViewer := baseViewer
	deadViewer.Player.Alive = false
	deadViewer.Player.Health = 0
	deadSnapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: crew.ID,
		Players:      []match.ParticipantView{deadViewer, crew},
		Viewer:       deadViewer,
		World:        world,
		Round:        2,
		MaxRounds:    20,
		Moves:        game.PossibleMoves{North: game.MoveOption{Possible: true}},
	}
	deadHTML := renderMVPRoomState(t, deadSnapshot)
	if !strings.Contains(deadHTML, "INACTIVE") {
		t.Error("dead viewer does not show inactive status")
	}
	if strings.Contains(deadHTML, "attack-form") {
		t.Error("dead viewer should not see attack action forms")
	}
	assertAllActionButtonsDisabled(t, deadHTML)
}

func TestFinishedRoomRevealsRolesObjectivesAndResults(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	viewer := match.ParticipantView{
		ID:                "viewer-id",
		Username:          "Lead <Script>",
		Seat:              1,
		Player:            game.Player{Name: "Ada", Alive: true, Health: 80, Strength: 1, Position: position, Role: game.Role{Kind: game.RoleSurvive}},
		ObjectiveComplete: true,
		Winner:            true,
	}
	crew := match.ParticipantView{
		ID:                "crew-id",
		Username:          "Scout & Co",
		Seat:              2,
		Player:            game.Player{Name: "Bo", Alive: false, Health: 0, Strength: 1, Position: position, Role: game.Role{Kind: game.RoleKillPlayer, TargetSeat: 1}},
		ObjectiveComplete: true,
		Winner:            true,
	}
	loser := match.ParticipantView{
		ID:       "loser-id",
		Username: "Third",
		Seat:     3,
		Player:   game.Player{Name: "Cy", Alive: true, Health: 50, Strength: 1, Position: position, Role: game.Role{Kind: game.RoleFindKeycard}},
	}
	snapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Finished,
		HostPlayerID: viewer.ID,
		Players:      []match.ParticipantView{viewer, crew, loser},
		Viewer:       viewer,
		World:        world,
		Round:        7,
		MaxRounds:    20,
		EndReason:    "The round limit was reached.",
		Log:          []string{"Game started.", "The round limit was reached.", "Winners: Seat 1 (Lead <Script>)."},
	}
	html := renderMVPRoomState(t, snapshot)
	for _, fragment := range []string{
		`data-result-panel`,
		`data-end-reason="The round limit was reached."`,
		`The round limit was reached.`,
		`result-row-winner`,
		`WINNER`,
		`OBJECTIVE COMPLETE`,
		`OBJECTIVE INCOMPLETE`,
		`INACTIVE`,
		`P1`,
		`P2`,
		`P3`,
		`Survive the expedition`,
		`Stay alive until the game ends.`,
		`Kill player 1`,
		`Eliminate player 1 indirectly: direct attacks on players are forbidden; the target must die to intruders, hazards, or area effects.`,
		`Find a keycard`,
		`Recover a keycard and stay alive until the end.`,
		`Game started.`,
		`Winners: Seat 1 (Lead &lt;Script&gt;).`,
		`WINNER · OBJECTIVE COMPLETE`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("finished result room state missing %q", fragment)
		}
	}
	for _, forbidden := range []string{
		`@Lead &lt;Script&gt;`,
		`@Scout &amp; Co`,
		`result-username`,
		`viewer-username`,
		`crew-username`,
	} {
		if strings.Contains(html, forbidden) {
			t.Errorf("finished room state still rendered username markup %q", forbidden)
		}
	}
	assertAllActionButtonsDisabled(t, html)
	if strings.Contains(html, "Start game") || strings.Contains(html, "Finish game") {
		t.Error("finished room should not offer start or finish actions")
	}
}

func TestMapRendersVisibleIntrudersAndNoiseWithoutUnchartedLeaks(t *testing.T) {
	m := twoByTwoMap()
	viewerPos := game.Pos{X: 0, Y: 1}
	otherCharted := game.Pos{X: 1, Y: 1}
	uncharted := game.Pos{X: 1, Y: 0}
	m.Explored = map[game.Pos]*game.Room{
		viewerPos:    m.Rooms[viewerPos],
		otherCharted: m.Rooms[otherCharted],
	}
	viewer := game.Player{Alive: true, Position: viewerPos}
	players := []templ.MapPlayer{{
		ID:       "viewer-id",
		Name:     "Ada",
		Position: viewerPos,
		IsViewer: true,
		Alive:    true,
		Number:   1,
	}}
	intruders := []game.Enemy{
		{ID: "intruder-1", Alive: true, Health: 40, Type: game.EnemyAlien, Position: viewerPos},
		{ID: "intruder-dead", Alive: false, Health: 0, Type: game.EnemyHuman, Position: viewerPos},
		{ID: "intruder-uncharted", Alive: true, Health: 50, Type: game.EnemyHuman, Position: uncharted},
	}
	noise := map[game.Pos]int{
		viewerPos:    3,
		otherCharted: 0,
		uncharted:    7,
	}
	var output bytes.Buffer
	if err := templ.MapWithPlayersAndState(m, viewer, players, intruders, noise).Render(context.Background(), &output); err != nil {
		t.Fatalf("render map with state: %v", err)
	}
	html := output.String()
	for _, fragment := range []string{
		`class="intruder-marker"`,
		`data-intruder-id="intruder-1"`,
		`data-intruder-health="40"`,
		`Intruder intruder-1, 40 HP, at A1`,
		`Intruder intruder-1 · 40 HP`,
		`>!</span>`,
		`class="noise-badge"`,
		`data-noise="3"`,
		`Noise level 3 at A1`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("map state rendering missing %q", fragment)
		}
	}
	for _, forbidden := range []string{
		"intruder-dead",
		"intruder-uncharted",
		`data-noise="0"`,
		`data-noise="7"`,
	} {
		if strings.Contains(html, forbidden) {
			t.Errorf("map state leaked hidden/dead/zero marker %q", forbidden)
		}
	}
	for _, cell := range renderedRoomCells(html) {
		if hasClass(cell["class"], "uncharted-room") {
			for name, value := range cell {
				if strings.Contains(value, "intruder") || strings.Contains(value, "noise") || regexp.MustCompile(`#[0-9A-Fa-f]{3,8}`).MatchString(value) {
					t.Errorf("uncharted cell attribute %s leaked state/color: %q", name, value)
				}
			}
		}
	}
}

func TestMapRendersCyborgAsDisguisedPlayerMarker(t *testing.T) {
	m := twoByTwoMap()
	position := game.Pos{X: 0, Y: 1}
	m.Explored = map[game.Pos]*game.Room{position: m.Rooms[position]}
	viewer := game.Player{Alive: true, Position: position}
	intruders := []game.Enemy{{
		ID:           "intruder-1",
		Alive:        true,
		Health:       35,
		Type:         game.EnemyCyborg,
		Position:     position,
		DisguiseSeat: 2,
	}}
	var output bytes.Buffer
	if err := templ.MapWithPlayersAndState(m, viewer, nil, intruders, nil).Render(context.Background(), &output); err != nil {
		t.Fatalf("render map with cyborg: %v", err)
	}
	html := output.String()
	for _, fragment := range []string{
		`class="map-marker crew-marker"`,
		`data-intruder-id="intruder-1"`,
		`data-disguise-seat="2"`,
		`>P2</span>`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("cyborg marker missing %q", fragment)
		}
	}
	for _, forbidden := range []string{`intruder-marker`, `>!</span>`} {
		if strings.Contains(html, forbidden) {
			t.Errorf("cyborg marker leaked intruder styling %q", forbidden)
		}
	}
}

func TestHostResolvePendingControlVisibility(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	host := match.ParticipantView{
		ID:       "host-id",
		Username: "Host",
		Seat:     1,
		Player:   game.Player{Name: "Ada", Alive: true, Health: 90, Strength: 1, Position: position},
		Locked:   true,
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Crew",
		Seat:     2,
		Player:   game.Player{Name: "Bo", Alive: true, Health: 80, Strength: 1, Position: position},
	}

	hostPartial := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: host.ID,
		Players:      []match.ParticipantView{host, crew},
		Viewer:       host,
		World:        world,
		Round:        2,
		MaxRounds:    20,
	}
	html := renderMVPRoomState(t, hostPartial)
	for _, fragment := range []string{
		`id="resolve-action"`,
		`action="/rooms/ABCDEF/resolve"`,
		`hx-post="/rooms/ABCDEF/resolve"`,
		`hx-target="#room-state"`,
		`hx-swap="outerMorph"`,
		`hx-sync="#room-sync:queue"`,
		`hx-disable="find button"`,
		`id="action-resolve"`,
		`Resolve waiting crew`,
		`title="Resolve now: unlocked living players wait."`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("host partial-lock snapshot missing resolve control %q", fragment)
		}
	}
	resolveForm := regexp.MustCompile(`(?s)<form id="resolve-action"[^>]*>(.*?)</form>`).FindStringSubmatch(html)
	if len(resolveForm) != 2 || strings.Contains(resolveForm[1], "disabled") {
		t.Error("host resolve control should be enabled while a living player is unlocked")
	}

	nonHost := hostPartial
	nonHost.Viewer = crew
	nonHostHTML := renderMVPRoomState(t, nonHost)
	if strings.Contains(nonHostHTML, "/resolve") || strings.Contains(nonHostHTML, `id="action-resolve"`) {
		t.Error("non-host snapshot rendered host resolve control")
	}

	crewLocked := crew
	crewLocked.Locked = true
	allLocked := hostPartial
	allLocked.Players = []match.ParticipantView{host, crewLocked}
	allLockedHTML := renderMVPRoomState(t, allLocked)
	if strings.Contains(allLockedHTML, "/resolve") || strings.Contains(allLockedHTML, `id="action-resolve"`) {
		t.Error("all-living-locked snapshot rendered resolve control")
	}

	lobbyHost := hostPartial
	lobbyHost.Status = match.Lobby
	lobbyHTML := renderMVPRoomState(t, lobbyHost)
	if strings.Contains(lobbyHTML, "/resolve") || strings.Contains(lobbyHTML, `id="action-resolve"`) {
		t.Error("lobby snapshot rendered resolve control")
	}
}

func TestDropButtonsDisableWhenRoomIsFull(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	makeSnapshot := func(itemCount int) match.Snapshot {
		world := mvpRoomWorld()
		items := make([]game.Item, 0, itemCount)
		for i := 0; i < itemCount; i++ {
			items = append(items, game.Item{Type: game.ItemBandage})
		}
		world.Rooms[position].Items = items
		viewer := match.ParticipantView{
			ID:       "viewer-id",
			Username: "Lead",
			Seat:     1,
			Player: game.Player{
				Name:      "Ada",
				Alive:     true,
				Health:    90,
				Strength:  1,
				Position:  position,
				Role:      game.Role{Kind: game.RoleSurvive},
				Inventory: []game.Item{{Type: game.ItemBandage}},
			},
		}
		return match.Snapshot{
			Code:         "ABCDEF",
			Status:       match.Active,
			HostPlayerID: viewer.ID,
			Players:      []match.ParticipantView{viewer},
			Viewer:       viewer,
			World:        world,
			Round:        1,
			MaxRounds:    20,
		}
	}
	dropFormRE := regexp.MustCompile(`(?s)<form[^>]*data-drop-item="bandage"[^>]*>(.*?)</form>`)
	fullHTML := renderMVPRoomState(t, makeSnapshot(match.MaxRoomItems))
	fullForm := dropFormRE.FindStringSubmatch(fullHTML)
	if len(fullForm) != 2 {
		t.Fatal("full room missing bandage drop form")
	}
	if !strings.Contains(fullForm[1], "disabled") || !strings.Contains(fullForm[1], "Current room is full") {
		t.Errorf("full room drop form should be disabled with full-room title: %s", fullForm[1])
	}
	roomNotFullHTML := renderMVPRoomState(t, makeSnapshot(match.MaxRoomItems-1))
	notFullForm := dropFormRE.FindStringSubmatch(roomNotFullHTML)
	if len(notFullForm) != 2 {
		t.Fatal("non-full room missing bandage drop form")
	}
	if strings.Contains(notFullForm[1], "disabled") {
		t.Errorf("non-full room drop form should be enabled: %s", notFullForm[1])
	}
}

func TestItemInventoryFormsDescriptionsAndDepletedKeycard(t *testing.T) {
	position := game.Pos{X: 0, Y: 0}
	world := mvpRoomWorld()
	viewer := match.ParticipantView{
		ID:       "viewer-id",
		Username: "Lead",
		Seat:     1,
		Player: game.Player{
			Name:     "Ada",
			Alive:    true,
			Health:   60,
			Strength: 1,
			Position: position,
			Role:     game.Role{Kind: game.RoleSurvive},
			Inventory: []game.Item{
				{Type: game.ItemBandage, Power: 17},
				{Type: game.ItemKeycard, Uses: 2},
				{Type: game.ItemGrenade, Power: 27},
				{Type: game.ItemAmmo38, Count: 5},
				{Type: game.ItemRevolver, Loaded: 1},
			},
			FoundKeycard: true,
		},
	}
	crew := match.ParticipantView{
		ID:       "crew-id",
		Username: "Scout",
		Seat:     2,
		Player:   game.Player{Name: "Bo", Alive: true, Health: 70, Strength: 1, Position: position},
	}
	snapshot := match.Snapshot{
		Code:         "ABCDEF",
		Status:       match.Active,
		HostPlayerID: viewer.ID,
		Players:      []match.ParticipantView{viewer, crew},
		Viewer:       viewer,
		World:        world,
		Round:        1,
		MaxRounds:    20,
	}
	html := renderMVPRoomState(t, snapshot)
	for _, fragment := range []string{
		`heals 17 health`,
		`opens or closes an unbroken adjacent door (2 uses remaining)`,
		`deals 27 damage`,
		`×5`,
		`1/6`,
		`data-use-item="bandage"`,
		`data-use-target="crew-id"`,
		`Heal P2 Bo`,
		`data-use-item="keycard"`,
		`aria-label="Direction for Key card"`,
		`data-use-item="grenade"`,
		`aria-label="Direction for Grenade"`,
		`aria-label="Distance for Grenade"`,
		`2 rooms`,
		`data-reload-weapon="revolver_38"`,
		`aria-label="Rounds to load into revolver"`,
		`name="weapon" value="revolver_38"`,
		`name="item" value="ammo_38"`,
		`>Reload</button>`,
		`name="count"`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("inventory item UI missing %q", fragment)
		}
	}
	for count := 1; count <= 5; count++ {
		if !strings.Contains(html, `value="`+string(rune('0'+count))+`"`) {
			t.Errorf("reload count option %d missing", count)
		}
	}

	depleted := viewer
	depleted.Player.Inventory = []game.Item{{Type: game.ItemKeycard, Uses: 0}}
	depletedSnapshot := snapshot
	depletedSnapshot.Viewer = depleted
	depletedSnapshot.Players = []match.ParticipantView{depleted, crew}
	depletedHTML := renderMVPRoomState(t, depletedSnapshot)
	if !strings.Contains(depletedHTML, `Unusable (0 uses)`) {
		t.Error("depleted keycard missing unusable label")
	}
	if strings.Contains(depletedHTML, `data-use-item="keycard"`) {
		t.Error("depleted keycard rendered active use form")
	}
}
