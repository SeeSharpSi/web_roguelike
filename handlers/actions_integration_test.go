package handlers_test

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/match"
)

func blockedDirection(snapshot match.Snapshot) string {
	for _, candidate := range []struct {
		name     string
		possible bool
	}{
		{name: "north", possible: snapshot.Moves.North.Possible},
		{name: "east", possible: snapshot.Moves.East.Possible},
		{name: "south", possible: snapshot.Moves.South.Possible},
		{name: "west", possible: snapshot.Moves.West.Possible},
	} {
		if !candidate.possible {
			return candidate.name
		}
	}
	return ""
}

func createActiveMovableRoom(t *testing.T, app *roomTestApp, client *roomTestClient) (string, match.Snapshot) {
	t.Helper()
	code, _ := createMovableRoom(t, app, client, "Host")
	start := client.post("/rooms/"+code+"/start", url.Values{})
	assertStatus(t, start, http.StatusSeeOther)
	snapshot := mustSnapshot(t, app, code, client.sessionID(t))
	if possibleDirection(snapshot) == "" {
		t.Fatal("active room has no possible move")
	}
	return code, snapshot
}

func createRoomWithStartItem(t *testing.T, app *roomTestApp, client *roomTestClient, wantItem string, requireBlockedMove bool) (string, match.Snapshot) {
	t.Helper()
	const maxCandidates = 256
	for attempt := 1; attempt <= maxCandidates; attempt++ {
		code, _ := createRoom(t, client, "Host")
		snapshot := mustSnapshot(t, app, code, client.sessionID(t))
		position := snapshot.Viewer.Player.Position
		room := snapshot.World.Rooms[position]
		itemMatches := room != nil && len(room.Items) > 0
		if wantItem != "" {
			itemMatches = false
			if room != nil {
				for _, item := range room.Items {
					if item.Type == wantItem {
						itemMatches = true
						break
					}
				}
			}
		}
		directionsMatch := !requireBlockedMove || (possibleDirection(snapshot) != "" && blockedDirection(snapshot) != "")
		if itemMatches && directionsMatch {
			return code, snapshot
		}
		if err := app.handler.Matches.Leave(code, client.sessionID(t)); err != nil {
			t.Fatalf("remove unusable candidate room %s: %v", code, err)
		}
		if _, err := app.handler.Matches.Snapshot(code, client.sessionID(t)); !errors.Is(err, match.ErrRoomNotFound) {
			t.Fatalf("unusable candidate room %s remains after leave: snapshot error = %v, want ErrRoomNotFound", code, err)
		}
	}
	t.Fatalf("failed to create suitable room after %d candidates", maxCandidates)
	return "", match.Snapshot{}
}

func TestActionMoveDefaultAndWaitForms(t *testing.T) {
	t.Run("blank action defaults to move and wait trims and lowercases", func(t *testing.T) {
		app := newRoomTestApp()
		host := app.client()
		code, active := createActiveMovableRoom(t, app, host)
		direction := possibleDirection(active)
		startPosition := active.Viewer.Player.Position
		beforeRevision := active.Revision

		legacyMove := host.post("/rooms/"+code+"/actions", url.Values{
			"direction": {"  " + strings.ToUpper(direction) + "  "},
		})
		assertStatus(t, legacyMove, http.StatusSeeOther)
		assertNoStore(t, legacyMove)
		if got := legacyMove.Header().Get("Location"); got != "/rooms/"+code {
			t.Fatalf("move Location = %q, want /rooms/%s", got, code)
		}
		afterMove := mustSnapshot(t, app, code, host.sessionID(t))
		if afterMove.Revision <= beforeRevision {
			t.Fatalf("move revision = %d, want greater than %d", afterMove.Revision, beforeRevision)
		}
		if afterMove.Round != 2 {
			t.Fatalf("round after single-player move = %d, want 2", afterMove.Round)
		}
		if afterMove.Viewer.Player.Position == startPosition {
			t.Fatalf("default move %q did not change position %+v", direction, startPosition)
		}
		if afterMove.Viewer.Locked {
			t.Fatal("single-player move left viewer locked after resolution")
		}
		if !containsLog(afterMove.Log, "Seat 1 moved to") {
			t.Fatalf("move log missing movement entry: %v", afterMove.Log)
		}

		wait := host.postHTMX("/rooms/"+code+"/actions", url.Values{
			"action": {"  WaIt  "},
		})
		assertStatus(t, wait, http.StatusOK)
		assertNoStore(t, wait)
		assertRoomStateFragment(t, wait.Body.String(), `data-round="3"`)
		if !strings.Contains(wait.Body.String(), "Round 3 begins.") {
			t.Errorf("wait response missing round update log: %s", wait.Body.String())
		}
		afterWait := mustSnapshot(t, app, code, host.sessionID(t))
		if afterWait.Round != 3 {
			t.Fatalf("round after single-player wait = %d, want 3", afterWait.Round)
		}
		if afterWait.Viewer.Player.Position != afterMove.Viewer.Player.Position {
			t.Fatalf("wait moved player from %+v to %+v", afterMove.Viewer.Player.Position, afterWait.Viewer.Player.Position)
		}
		if afterWait.Viewer.Locked {
			t.Fatal("wait left viewer locked after single-player resolution")
		}
	})

	t.Run("explicit move action trims and lowercases", func(t *testing.T) {
		app := newRoomTestApp()
		host := app.client()
		code, active := createActiveMovableRoom(t, app, host)
		direction := possibleDirection(active)
		startPosition := active.Viewer.Player.Position

		move := host.post("/rooms/"+code+"/actions", url.Values{
			"action":    {"  MOVE  "},
			"direction": {" " + strings.ToUpper(direction) + " "},
		})
		assertStatus(t, move, http.StatusSeeOther)
		assertNoStore(t, move)
		afterMove := mustSnapshot(t, app, code, host.sessionID(t))
		if afterMove.Viewer.Player.Position == startPosition {
			t.Fatalf("explicit move %q did not change position %+v", direction, startPosition)
		}
		if afterMove.Round != 2 {
			t.Fatalf("round after explicit single-player move = %d, want 2", afterMove.Round)
		}
	})
}

func TestActionPartialLockSecondActionConflictAndPeerResolution(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createMovableRoom(t, app, host, "Host")
	member := app.client()
	member.get("/")
	joined := member.post("/rooms/"+code+"/join", url.Values{"username": {"Member"}})
	assertStatus(t, joined, http.StatusSeeOther)
	if response := host.post("/rooms/"+code+"/start", url.Values{}); response.Code != http.StatusSeeOther {
		t.Fatalf("start status = %d; body=%s", response.Code, response.Body.String())
	}
	active := mustSnapshot(t, app, code, host.sessionID(t))
	direction := possibleDirection(active)
	if direction == "" {
		t.Fatal("active multi-player room has no possible move")
	}
	hostStartPosition := active.Viewer.Player.Position

	lock := host.postHTMX("/rooms/"+code+"/actions", url.Values{
		"action":    {"move"},
		"direction": {direction},
	})
	assertStatus(t, lock, http.StatusOK)
	assertNoStore(t, lock)
	for _, fragment := range []string{
		`data-viewer-locked="true"`,
		`data-locked-count="1"`,
		`data-living-count="2"`,
		`data-round="1"`,
	} {
		if !strings.Contains(lock.Body.String(), fragment) {
			t.Errorf("partial lock response missing %q: %s", fragment, lock.Body.String())
		}
	}
	if !strings.Contains(lock.Body.String(), "Locked in") {
		t.Errorf("partial lock response missing locked roster badge: %s", lock.Body.String())
	}
	partial := mustSnapshot(t, app, code, host.sessionID(t))
	if !partial.Viewer.Locked || partial.Players[1].Locked {
		t.Fatalf("partial lock flags: viewer=%v players=%+v, want only host locked", partial.Viewer.Locked, partial.Players)
	}
	if partial.Viewer.Player.Position != hostStartPosition {
		t.Fatalf("host moved before peer locked: %+v -> %+v", hostStartPosition, partial.Viewer.Player.Position)
	}
	if partial.Round != 1 {
		t.Fatalf("round before peer lock = %d, want 1", partial.Round)
	}

	secondHTMX := host.postHTMX("/rooms/"+code+"/actions", url.Values{"action": {"wait"}})
	assertStatus(t, secondHTMX, http.StatusConflict)
	assertNoStore(t, secondHTMX)
	if !strings.Contains(secondHTMX.Body.String(), `id="room-state"`) || !strings.Contains(secondHTMX.Body.String(), match.ErrAlreadyLocked.Error()) {
		t.Fatalf("locked second action HTMX response missing state/message: %s", secondHTMX.Body.String())
	}
	secondPlain := host.post("/rooms/"+code+"/actions", url.Values{"action": {"wait"}})
	assertStatus(t, secondPlain, http.StatusConflict)
	assertNoStore(t, secondPlain)
	if !strings.Contains(secondPlain.Body.String(), `id="room-state"`) || !strings.Contains(secondPlain.Body.String(), match.ErrAlreadyLocked.Error()) {
		t.Fatalf("locked second action response missing state/message: %s", secondPlain.Body.String())
	}
	if afterRejected := mustSnapshot(t, app, code, host.sessionID(t)); afterRejected.Revision != partial.Revision {
		t.Fatalf("rejected locked action changed revision %d -> %d", partial.Revision, afterRejected.Revision)
	}

	resolve := member.postHTMX("/rooms/"+code+"/actions", url.Values{"action": {"wait"}})
	assertStatus(t, resolve, http.StatusOK)
	assertNoStore(t, resolve)
	for _, fragment := range []string{
		`data-viewer-locked="false"`,
		`data-locked-count="0"`,
		`data-living-count="2"`,
		`data-round="2"`,
	} {
		if !strings.Contains(resolve.Body.String(), fragment) {
			t.Errorf("resolution response missing %q: %s", fragment, resolve.Body.String())
		}
	}
	if !strings.Contains(resolve.Body.String(), "Round 2 begins.") {
		t.Errorf("resolution response missing round 2 log: %s", resolve.Body.String())
	}
	afterResolve := mustSnapshot(t, app, code, host.sessionID(t))
	if afterResolve.Round != 2 {
		t.Fatalf("round after all living locked = %d, want 2", afterResolve.Round)
	}
	if afterResolve.Viewer.Player.Position == hostStartPosition {
		t.Fatalf("host move %q did not apply after peer lock", direction)
	}
	for _, participant := range afterResolve.Players {
		if participant.Locked {
			t.Fatalf("participant %q remained locked after resolution", participant.Username)
		}
	}
	if !containsLog(afterResolve.Log, "Seat 1 moved to") || !containsLog(afterResolve.Log, "Round 2 begins.") {
		t.Fatalf("resolution log missing expected entries: %v", afterResolve.Log)
	}
}

func TestActionPickupDropAndUseItemForms(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createRoomWithStartItem(t, app, host, game.ItemBandage, false)
	if response := host.post("/rooms/"+code+"/start", url.Values{}); response.Code != http.StatusSeeOther {
		t.Fatalf("start status = %d; body=%s", response.Code, response.Body.String())
	}
	active := mustSnapshot(t, app, code, host.sessionID(t))
	beforeHealth := active.Viewer.Player.Health

	pickup := host.post("/rooms/"+code+"/actions", url.Values{
		"action": {"pickup"},
		"item":   {"  bandage  "},
	})
	assertStatus(t, pickup, http.StatusSeeOther)
	assertNoStore(t, pickup)
	afterPickup := mustSnapshot(t, app, code, host.sessionID(t))
	if !playerHasItem(afterPickup.Viewer.Player, game.ItemBandage) {
		t.Fatalf("pickup did not add bandage to inventory: %+v", afterPickup.Viewer.Player.Inventory)
	}
	if roomHasItem(afterPickup.World.Rooms[afterPickup.Viewer.Player.Position], game.ItemBandage) {
		t.Fatal("pickup left bandage in room")
	}
	if afterPickup.Round != 2 || !containsLog(afterPickup.Log, "Seat 1 picked up an item.") {
		t.Fatalf("pickup result round=%d log=%v", afterPickup.Round, afterPickup.Log)
	}

	drop := host.postHTMX("/rooms/"+code+"/actions", url.Values{
		"action": {" DROP_ITEM "},
		"item":   {" bandage "},
	})
	assertStatus(t, drop, http.StatusOK)
	assertNoStore(t, drop)
	afterDrop := mustSnapshot(t, app, code, host.sessionID(t))
	if playerHasItem(afterDrop.Viewer.Player, game.ItemBandage) {
		t.Fatalf("drop left bandage in inventory: %+v", afterDrop.Viewer.Player.Inventory)
	}
	if !roomHasItem(afterDrop.World.Rooms[afterDrop.Viewer.Player.Position], game.ItemBandage) {
		t.Fatal("drop did not place bandage in room")
	}
	if afterDrop.Round != 3 || !containsLog(afterDrop.Log, "Seat 1 dropped an item.") {
		t.Fatalf("drop result round=%d log=%v", afterDrop.Round, afterDrop.Log)
	}

	repickup := host.post("/rooms/"+code+"/actions", url.Values{
		"action": {"PickUp"},
		"item":   {"bandage"},
	})
	assertStatus(t, repickup, http.StatusSeeOther)
	afterRepickup := mustSnapshot(t, app, code, host.sessionID(t))
	if !playerHasItem(afterRepickup.Viewer.Player, game.ItemBandage) {
		t.Fatalf("second pickup did not add bandage to inventory: %+v", afterRepickup.Viewer.Player.Inventory)
	}
	bandagePower := 0
	for _, item := range afterRepickup.Viewer.Player.Inventory {
		if item.Type == game.ItemBandage {
			bandagePower = item.EffectivePower()
		}
	}
	if bandagePower < game.BandageHealMin || bandagePower > game.BandageHealMax {
		t.Fatalf("picked bandage heal power = %d, want %d..%d", bandagePower, game.BandageHealMin, game.BandageHealMax)
	}

	use := host.post("/rooms/"+code+"/actions", url.Values{
		"action": {" USE_ITEM "},
		"item":   {" bandage "},
	})
	assertStatus(t, use, http.StatusSeeOther)
	assertNoStore(t, use)
	afterUse := mustSnapshot(t, app, code, host.sessionID(t))
	if playerHasItem(afterUse.Viewer.Player, game.ItemBandage) {
		t.Fatalf("use_item left bandage in inventory: %+v", afterUse.Viewer.Player.Inventory)
	}
	wantHealth := beforeHealth + bandagePower
	if wantHealth > 100 {
		wantHealth = 100
	}
	if afterUse.Viewer.Player.Health != wantHealth {
		t.Fatalf("health after bandage = %d, want %d", afterUse.Viewer.Player.Health, wantHealth)
	}
	wantLog := "Seat 1 used a bandage and healed " + strconv.Itoa(bandagePower) + " health."
	if afterUse.Round != 5 || !containsLog(afterUse.Log, wantLog) {
		t.Fatalf("use result round=%d log=%v, want %q", afterUse.Round, afterUse.Log, wantLog)
	}
}

func TestActionAttackPlayerTargetRejected(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createRoom(t, host, "Host")
	member := app.client()
	member.get("/")
	if response := member.post("/rooms/"+code+"/join", url.Values{"username": {"Member"}}); response.Code != http.StatusSeeOther {
		t.Fatalf("member join status = %d; body=%s", response.Code, response.Body.String())
	}
	if response := host.post("/rooms/"+code+"/start", url.Values{}); response.Code != http.StatusSeeOther {
		t.Fatalf("start status = %d; body=%s", response.Code, response.Body.String())
	}
	hostBefore := mustSnapshot(t, app, code, host.sessionID(t))
	memberBefore := mustSnapshot(t, app, code, member.sessionID(t))
	hostID := hostBefore.Viewer.ID
	memberID := memberBefore.Viewer.ID
	if hostID == "" || memberID == "" || hostID == memberID {
		t.Fatalf("unexpected participant IDs host=%q member=%q", hostID, memberID)
	}
	if hostBefore.Viewer.Player.Position != memberBefore.Viewer.Player.Position {
		t.Fatalf("players did not start in same room: host=%+v member=%+v", hostBefore.Viewer.Player.Position, memberBefore.Viewer.Player.Position)
	}

	attack := host.post("/rooms/"+code+"/actions", url.Values{
		"action":      {"  ATTACK  "},
		"target_kind": {"  PLAYER  "},
		"target_id":   {"  " + memberID + "  "},
	})
	assertStatus(t, attack, http.StatusUnprocessableEntity)
	assertNoStore(t, attack)
	if !strings.Contains(attack.Body.String(), match.ErrInvalidAction.Error()) {
		t.Fatalf("player attack response missing invalid action error: %s", attack.Body.String())
	}
	after := mustSnapshot(t, app, code, member.sessionID(t))
	if after.Revision != memberBefore.Revision {
		t.Fatalf("player attack changed revision from %d to %d", memberBefore.Revision, after.Revision)
	}
	if after.Round != 1 || after.Viewer.Locked || after.Players[0].Locked {
		t.Fatalf("player attack mutated lock state: round=%d players=%+v viewer=%+v", after.Round, after.Players, after.Viewer)
	}
	if after.Viewer.Player.Health != memberBefore.Viewer.Player.Health {
		t.Fatalf("player attack changed member health %d -> %d", memberBefore.Viewer.Player.Health, after.Viewer.Player.Health)
	}
}

func TestActionInvalidFormsReturn422AndRenderedRoomState(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createRoomWithStartItem(t, app, host, "", true)
	if response := host.post("/rooms/"+code+"/start", url.Values{}); response.Code != http.StatusSeeOther {
		t.Fatalf("start status = %d; body=%s", response.Code, response.Body.String())
	}
	active := mustSnapshot(t, app, code, host.sessionID(t))
	blocked := blockedDirection(active)
	if blocked == "" {
		t.Fatal("active room has no blocked direction")
	}
	selfID := active.Viewer.ID
	beforeRevision := active.Revision
	beforePosition := active.Viewer.Player.Position

	cases := []struct {
		name string
		form url.Values
	}{
		{name: "unknown action kind", form: url.Values{"action": {"dance"}, "direction": {"north"}}},
		{name: "move invalid direction", form: url.Values{"action": {"move"}, "direction": {"sideways"}}},
		{name: "move blocked direction", form: url.Values{"action": {"move"}, "direction": {blocked}}},
		{name: "blank action defaults to move and blank direction is invalid", form: url.Values{}},
		{name: "pickup missing item", form: url.Values{"action": {"pickup"}}},
		{name: "pickup absent item", form: url.Values{"action": {"pickup"}, "item": {"no_such_item"}}},
		{name: "drop item not held", form: url.Values{"action": {"drop_item"}, "item": {"bandage"}}},
		{name: "use item not held", form: url.Values{"action": {"use_item"}, "item": {"bandage"}}},
		{name: "use keycard invalid", form: url.Values{"action": {"use_item"}, "item": {"keycard"}}},
		{name: "attack self", form: url.Values{"action": {"attack"}, "target_kind": {"player"}, "target_id": {selfID}}},
		{name: "attack missing target id", form: url.Values{"action": {"attack"}, "target_kind": {"player"}}},
		{name: "attack missing intruder", form: url.Values{"action": {"attack"}, "target_kind": {"intruder"}, "target_id": {"intruder-1"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := host.postHTMX("/rooms/"+code+"/actions", tc.form)
			assertStatus(t, response, http.StatusUnprocessableEntity)
			assertNoStore(t, response)
			body := response.Body.String()
			if !strings.Contains(body, `id="room-state"`) || strings.Contains(body, "<!DOCTYPE html>") {
				t.Fatalf("invalid action response is not a room-state fragment: %s", body)
			}
			if !strings.Contains(body, `role="alert"`) || !strings.Contains(body, match.ErrInvalidAction.Error()) {
				t.Fatalf("invalid action response missing rendered error message: %s", body)
			}
		})
	}

	plainBlocked := host.post("/rooms/"+code+"/actions", url.Values{"action": {"move"}, "direction": {blocked}})
	assertStatus(t, plainBlocked, http.StatusUnprocessableEntity)
	assertNoStore(t, plainBlocked)
	if !strings.Contains(plainBlocked.Body.String(), `id="room-state"`) || !strings.Contains(plainBlocked.Body.String(), `role="alert"`) || !strings.Contains(plainBlocked.Body.String(), match.ErrInvalidAction.Error()) {
		t.Fatalf("plain invalid action response missing rendered room/message: %s", plainBlocked.Body.String())
	}

	after := mustSnapshot(t, app, code, host.sessionID(t))
	if after.Revision != beforeRevision || after.Viewer.Locked || after.Viewer.Player.Position != beforePosition {
		t.Fatalf("invalid forms mutated state: revision %d -> %d locked=%v position %+v -> %+v", beforeRevision, after.Revision, after.Viewer.Locked, beforePosition, after.Viewer.Player.Position)
	}
}

func TestRoomUIHidesOtherRolesUntilFinished(t *testing.T) {
	var app *roomTestApp
	var host, member *roomTestClient
	var code string
	var hostRole, memberRole game.Role
	const maxAttempts = 64
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		candidate := newRoomTestApp()
		candidateHost := candidate.client()
		candidateCode, _ := createRoom(t, candidateHost, "Host")
		candidateMember := candidate.client()
		candidateMember.get("/")
		join := candidateMember.post("/rooms/"+candidateCode+"/join", url.Values{"username": {"Member"}})
		if join.Code != http.StatusSeeOther {
			t.Fatalf("member join status = %d; body=%s", join.Code, join.Body.String())
		}
		start := candidateHost.post("/rooms/"+candidateCode+"/start", url.Values{})
		if start.Code != http.StatusSeeOther {
			t.Fatalf("start status = %d; body=%s", start.Code, start.Body.String())
		}
		hostSnapshot := mustSnapshot(t, candidate, candidateCode, candidateHost.sessionID(t))
		memberSnapshot := mustSnapshot(t, candidate, candidateCode, candidateMember.sessionID(t))
		hostCandidateRole := hostSnapshot.Viewer.Player.Role
		memberCandidateRole := memberSnapshot.Viewer.Player.Role
		if hostCandidateRole.Label() != "" && memberCandidateRole.Label() != "" &&
			hostCandidateRole.Label() != memberCandidateRole.Label() &&
			hostCandidateRole.ObjectiveText() != memberCandidateRole.ObjectiveText() {
			app = candidate
			host = candidateHost
			member = candidateMember
			code = candidateCode
			hostRole = hostCandidateRole
			memberRole = memberCandidateRole
			break
		}
	}
	if app == nil {
		t.Fatalf("could not create two-player room with distinct roles after %d attempts", maxAttempts)
	}

	hostSnapshot := mustSnapshot(t, app, code, host.sessionID(t))
	memberSnapshot := mustSnapshot(t, app, code, member.sessionID(t))
	if hostSnapshot.Viewer.Player.Role != hostRole || memberSnapshot.Viewer.Player.Role != memberRole {
		t.Fatalf("viewer roles changed between snapshots: host=%+v want %+v member=%+v want %+v", hostSnapshot.Viewer.Player.Role, hostRole, memberSnapshot.Viewer.Player.Role, memberRole)
	}
	otherSeenByHost := participantByUsername(t, hostSnapshot, "Member")
	if otherSeenByHost.Player.Role != (game.Role{}) || otherSeenByHost.Player.FoundKeycard || otherSeenByHost.Player.IntrudersKilled != 0 {
		t.Fatalf("host snapshot leaked member role/state: %+v", otherSeenByHost.Player)
	}
	otherSeenByMember := participantByUsername(t, memberSnapshot, "Host")
	if otherSeenByMember.Player.Role != (game.Role{}) || otherSeenByMember.Player.FoundKeycard || otherSeenByMember.Player.IntrudersKilled != 0 {
		t.Fatalf("member snapshot leaked host role/state: %+v", otherSeenByMember.Player)
	}

	hostPage := host.get("/rooms/" + code)
	assertStatus(t, hostPage, http.StatusOK)
	assertNoStore(t, hostPage)
	hostHTML := hostPage.Body.String()
	for _, fragment := range []string{hostRole.Label(), hostRole.ObjectiveText()} {
		if !strings.Contains(hostHTML, fragment) {
			t.Errorf("host active room page missing own role/objective %q", fragment)
		}
	}
	for _, leaked := range []string{memberRole.Label(), memberRole.ObjectiveText()} {
		if strings.Contains(hostHTML, leaked) {
			t.Errorf("host active room page leaked member role/objective %q", leaked)
		}
	}
	if strings.Contains(hostHTML, "data-result-panel") {
		t.Error("active room page rendered finished result panel")
	}

	memberPage := member.get("/rooms/" + code)
	assertStatus(t, memberPage, http.StatusOK)
	assertNoStore(t, memberPage)
	memberHTML := memberPage.Body.String()
	for _, fragment := range []string{memberRole.Label(), memberRole.ObjectiveText()} {
		if !strings.Contains(memberHTML, fragment) {
			t.Errorf("member active room page missing own role/objective %q", fragment)
		}
	}
	for _, leaked := range []string{hostRole.Label(), hostRole.ObjectiveText()} {
		if strings.Contains(memberHTML, leaked) {
			t.Errorf("member active room page leaked host role/objective %q", leaked)
		}
	}

	finish := host.post("/rooms/"+code+"/finish", url.Values{})
	assertStatus(t, finish, http.StatusSeeOther)
	assertNoStore(t, finish)
	finished := mustSnapshot(t, app, code, host.sessionID(t))
	if finished.Status != match.Finished {
		t.Fatalf("status after finish = %q, want finished", finished.Status)
	}
	if finished.EndReason != "The host ended the game." {
		t.Fatalf("finished EndReason = %q, want host ended reason", finished.EndReason)
	}
	if participantByUsername(t, finished, "Host").Player.Role != hostRole {
		t.Fatalf("finished snapshot did not reveal host role: got %+v want %+v", participantByUsername(t, finished, "Host").Player.Role, hostRole)
	}
	if participantByUsername(t, finished, "Member").Player.Role != memberRole {
		t.Fatalf("finished snapshot did not reveal member role: got %+v want %+v", participantByUsername(t, finished, "Member").Player.Role, memberRole)
	}
	for _, participant := range finished.Players {
		if participant.Winner != participant.ObjectiveComplete {
			t.Fatalf("participant %q winner=%v objectiveComplete=%v, want equal", participant.Username, participant.Winner, participant.ObjectiveComplete)
		}
	}

	finishedPage := host.get("/rooms/" + code)
	assertStatus(t, finishedPage, http.StatusOK)
	assertNoStore(t, finishedPage)
	finishedHTML := finishedPage.Body.String()
	for _, fragment := range []string{
		`data-status="finished"`,
		`data-result-panel`,
		`data-end-reason="The host ended the game."`,
		hostRole.Label(),
		hostRole.ObjectiveText(),
		memberRole.Label(),
		memberRole.ObjectiveText(),
		`data-result-player-id="` + hostSnapshot.Viewer.ID + `"`,
		`data-result-player-id="` + memberSnapshot.Viewer.ID + `"`,
	} {
		if !strings.Contains(finishedHTML, fragment) {
			t.Errorf("finished room page missing %q", fragment)
		}
	}
}

func containsLog(entries []string, prefix string) bool {
	for _, entry := range entries {
		if strings.HasPrefix(entry, prefix) {
			return true
		}
	}
	return false
}

func playerHasItem(player game.Player, itemType game.ItemType) bool {
	for _, item := range player.Inventory {
		if item.Type == itemType {
			return true
		}
	}
	return false
}

func roomHasItem(room *game.Room, itemType game.ItemType) bool {
	if room == nil {
		return false
	}
	for _, item := range room.Items {
		if item.Type == itemType {
			return true
		}
	}
	return false
}

func TestResolvePendingHostResolvesPartialLock(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createMovableRoom(t, app, host, "Host")
	member := app.client()
	member.get("/")
	joined := member.post("/rooms/"+code+"/join", url.Values{"username": {"Member"}})
	assertStatus(t, joined, http.StatusSeeOther)
	start := host.post("/rooms/"+code+"/start", url.Values{})
	assertStatus(t, start, http.StatusSeeOther)

	activeHost := mustSnapshot(t, app, code, host.sessionID(t))
	activeMember := mustSnapshot(t, app, code, member.sessionID(t))
	direction := possibleDirection(activeHost)
	if direction == "" {
		t.Fatal("active multi-player room has no possible move")
	}
	hostStart := activeHost.Viewer.Player.Position
	memberStart := activeMember.Viewer.Player.Position

	lock := host.post("/rooms/"+code+"/actions", url.Values{
		"action":    {"move"},
		"direction": {direction},
	})
	assertStatus(t, lock, http.StatusSeeOther)
	partial := mustSnapshot(t, app, code, host.sessionID(t))
	if !partial.Viewer.Locked || partial.Players[1].Locked || partial.Round != 1 {
		t.Fatalf("partial lock not established: round=%d viewer=%v players=%+v", partial.Round, partial.Viewer.Locked, partial.Players)
	}
	if partial.Viewer.Player.Position != hostStart {
		t.Fatalf("host moved before resolve: %+v -> %+v", hostStart, partial.Viewer.Player.Position)
	}

	nonHost := member.postHTMX("/rooms/"+code+"/resolve", url.Values{})
	assertStatus(t, nonHost, http.StatusForbidden)
	assertNoStore(t, nonHost)
	if !strings.Contains(nonHost.Body.String(), `id="room-state"`) || !strings.Contains(nonHost.Body.String(), match.ErrNotHost.Error()) {
		t.Fatalf("non-host resolve response missing state/message: %s", nonHost.Body.String())
	}
	afterNonHost := mustSnapshot(t, app, code, host.sessionID(t))
	if afterNonHost.Revision != partial.Revision || afterNonHost.Round != partial.Round || !afterNonHost.Viewer.Locked {
		t.Fatalf("non-host resolve changed state: revision %d -> %d round %d -> %d locked=%v", partial.Revision, afterNonHost.Revision, partial.Round, afterNonHost.Round, afterNonHost.Viewer.Locked)
	}

	resolve := host.postHTMX("/rooms/"+code+"/resolve", url.Values{})
	assertStatus(t, resolve, http.StatusOK)
	assertNoStore(t, resolve)
	if got := resolve.Header().Get("HX-Redirect"); got != "" {
		t.Errorf("HTMX resolve HX-Redirect = %q, want none", got)
	}
	for _, fragment := range []string{
		`id="room-state"`,
		`data-round="2"`,
		`data-viewer-locked="false"`,
		`data-locked-count="0"`,
		`data-living-count="2"`,
		"Seat 2 waited (host resolved).",
		"Round 2 begins.",
	} {
		if !strings.Contains(resolve.Body.String(), fragment) {
			t.Errorf("host resolve response missing %q: %s", fragment, resolve.Body.String())
		}
	}
	if strings.Contains(resolve.Body.String(), "<!DOCTYPE html>") {
		t.Fatal("HTMX resolve returned full document")
	}

	hostAfter := mustSnapshot(t, app, code, host.sessionID(t))
	memberAfter := mustSnapshot(t, app, code, member.sessionID(t))
	if hostAfter.Round != 2 || memberAfter.Round != 2 {
		t.Fatalf("round after host resolve = host %d member %d, want 2", hostAfter.Round, memberAfter.Round)
	}
	if hostAfter.Viewer.Player.Position == hostStart {
		t.Fatalf("host pending move %q not applied on resolve", direction)
	}
	if memberAfter.Viewer.Player.Position != memberStart {
		t.Fatalf("member missing action did not wait: %+v -> %+v", memberStart, memberAfter.Viewer.Player.Position)
	}
	for _, participant := range hostAfter.Players {
		if participant.Locked {
			t.Fatalf("participant %q remained locked after host resolve", participant.Username)
		}
	}
	if !containsLog(hostAfter.Log, "Seat 2 waited (host resolved).") || !containsLog(hostAfter.Log, "Seat 1 moved to") || !containsLog(hostAfter.Log, "Round 2 begins.") {
		t.Fatalf("host resolve log missing expected entries: %v", hostAfter.Log)
	}
	if memberAfter.Revision != hostAfter.Revision {
		t.Fatalf("member snapshot revision = %d, want %d", memberAfter.Revision, hostAfter.Revision)
	}
	if memberAfter.Viewer.ID != activeMember.Viewer.ID || memberAfter.Viewer.Locked {
		t.Fatalf("member snapshot after host resolve = viewer %+v, want unlocked member", memberAfter.Viewer)
	}
	if !containsLog(memberAfter.Log, "Seat 2 waited (host resolved).") || !containsLog(memberAfter.Log, "Round 2 begins.") {
		t.Fatalf("member snapshot did not receive resolved state/log: %v", memberAfter.Log)
	}

	lockWait := host.post("/rooms/"+code+"/actions", url.Values{"action": {"wait"}})
	assertStatus(t, lockWait, http.StatusSeeOther)
	partialWait := mustSnapshot(t, app, code, host.sessionID(t))
	if partialWait.Round != 2 || !partialWait.Viewer.Locked {
		t.Fatalf("wait lock before plain resolve: round=%d locked=%v", partialWait.Round, partialWait.Viewer.Locked)
	}
	plainResolve := host.post("/rooms/"+code+"/resolve", url.Values{})
	assertStatus(t, plainResolve, http.StatusSeeOther)
	assertNoStore(t, plainResolve)
	if got := plainResolve.Header().Get("Location"); got != "/rooms/"+code {
		t.Fatalf("plain resolve Location = %q, want /rooms/%s", got, code)
	}
	afterPlain := mustSnapshot(t, app, code, host.sessionID(t))
	if afterPlain.Round != 3 || afterPlain.Viewer.Locked {
		t.Fatalf("plain resolve result round=%d locked=%v, want round 3 unlocked", afterPlain.Round, afterPlain.Viewer.Locked)
	}
	if afterPlain.Viewer.Player.Position != hostAfter.Viewer.Player.Position {
		t.Fatalf("host wait move changed position from %+v to %+v", hostAfter.Viewer.Player.Position, afterPlain.Viewer.Player.Position)
	}
}

func TestResolvePendingErrorStatusesAndNoStateChange(t *testing.T) {
	t.Run("lobby returns 409 not active", func(t *testing.T) {
		app := newRoomTestApp()
		host := app.client()
		code, _ := createRoom(t, host, "Host")
		before := mustSnapshot(t, app, code, host.sessionID(t))
		response := host.post("/rooms/"+code+"/resolve", url.Values{})
		assertStatus(t, response, http.StatusConflict)
		assertNoStore(t, response)
		if !strings.Contains(response.Body.String(), `id="room-state"`) || !strings.Contains(response.Body.String(), match.ErrNotActive.Error()) {
			t.Fatalf("lobby resolve response missing state/message: %s", response.Body.String())
		}
		after := mustSnapshot(t, app, code, host.sessionID(t))
		if after.Revision != before.Revision || after.Status != match.Lobby {
			t.Fatalf("lobby resolve changed state: revision %d -> %d status %q", before.Revision, after.Revision, after.Status)
		}
	})

	t.Run("finished returns 409 not active", func(t *testing.T) {
		app := newRoomTestApp()
		host := app.client()
		code, _ := createRoom(t, host, "Host")
		start := host.post("/rooms/"+code+"/start", url.Values{})
		assertStatus(t, start, http.StatusSeeOther)
		finish := host.post("/rooms/"+code+"/finish", url.Values{})
		assertStatus(t, finish, http.StatusSeeOther)
		before := mustSnapshot(t, app, code, host.sessionID(t))
		response := host.postHTMX("/rooms/"+code+"/resolve", url.Values{})
		assertStatus(t, response, http.StatusConflict)
		assertNoStore(t, response)
		if !strings.Contains(response.Body.String(), `id="room-state"`) || !strings.Contains(response.Body.String(), match.ErrNotActive.Error()) {
			t.Fatalf("finished resolve response missing state/message: %s", response.Body.String())
		}
		after := mustSnapshot(t, app, code, host.sessionID(t))
		if after.Revision != before.Revision || after.Status != match.Finished {
			t.Fatalf("finished resolve changed state: revision %d -> %d status %q", before.Revision, after.Revision, after.Status)
		}
	})

	t.Run("nonmember returns 401", func(t *testing.T) {
		app := newRoomTestApp()
		host := app.client()
		code, _ := createRoom(t, host, "Host")
		before := mustSnapshot(t, app, code, host.sessionID(t))

		unjoined := app.client()
		unjoined.get("/")
		plain := unjoined.post("/rooms/"+code+"/resolve", url.Values{})
		assertStatus(t, plain, http.StatusUnauthorized)
		assertNoStore(t, plain)
		if strings.Contains(plain.Body.String(), `id="room-state"`) || strings.Contains(plain.Body.String(), `data-player-id=`) {
			t.Fatal("nonmember resolve response leaked room state")
		}

		anonymous := app.client()
		htmx := anonymous.postHTMX("/rooms/"+code+"/resolve", url.Values{})
		assertStatus(t, htmx, http.StatusUnauthorized)
		assertNoStore(t, htmx)
		if got := htmx.Header().Get("HX-Redirect"); got != "/rooms/"+code {
			t.Errorf("anonymous HTMX resolve HX-Redirect = %q, want room URL", got)
		}
		if htmx.Body.Len() != 0 {
			t.Errorf("anonymous HTMX resolve body = %q, want empty", htmx.Body.String())
		}

		after := mustSnapshot(t, app, code, host.sessionID(t))
		if after.Revision != before.Revision || after.Status != match.Lobby {
			t.Fatalf("nonmember resolve changed state: revision %d -> %d status %q", before.Revision, after.Revision, after.Status)
		}
	})
}
