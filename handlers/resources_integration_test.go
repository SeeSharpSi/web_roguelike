package handlers_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/handlers"
	"seesharpsi/web_roguelike/match"
	"seesharpsi/web_roguelike/session"
)

func TestCreateRoomLimitReturnsTooManyRequests(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	host.get("/")
	sessionID := host.sessionID(t)
	for index := 0; index < match.MaxRoomsPerSession; index++ {
		if _, err := app.handler.Matches.Create(sessionID, fmt.Sprintf("Host%d", index)); err != nil {
			t.Fatalf("create seeded room %d: %v", index, err)
		}
	}
	response := host.post("/rooms", url.Values{"username": {"Overflow"}})
	assertStatus(t, response, http.StatusTooManyRequests)
	if !strings.Contains(response.Body.String(), match.ErrRoomLimit.Error()) {
		t.Fatalf("room limit response missing explanation: %s", response.Body.String())
	}
}

func TestJoinAlreadyInRoomReturnsConflict(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createRoom(t, host, "Host")

	joinByForm := host.post("/rooms/join", url.Values{"code": {code}, "username": {"Other"}})
	assertStatus(t, joinByForm, http.StatusConflict)
	if !strings.Contains(joinByForm.Body.String(), match.ErrAlreadyInRoom.Error()) {
		t.Fatalf("already-in-room form response missing explanation: %s", joinByForm.Body.String())
	}

	joinByCode := host.post("/rooms/"+code+"/join", url.Values{"username": {"Other"}})
	assertStatus(t, joinByCode, http.StatusConflict)
	if !strings.Contains(joinByCode.Body.String(), match.ErrAlreadyInRoom.Error()) {
		t.Fatalf("already-in-room code response missing explanation: %s", joinByCode.Body.String())
	}
}

func TestFailedFormsDoNotCreateSessions(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createRoom(t, host, "Host")
	oversized := strings.Repeat("x", 17*1024)

	cases := []struct {
		name       string
		path       string
		rawBody    string
		wantStatus int
		wantText   string
	}{
		{name: "create malformed", path: "/rooms", rawBody: "username=%ZZ", wantStatus: http.StatusBadRequest, wantText: "Unable to read form submission"},
		{name: "create oversized", path: "/rooms", rawBody: "username=" + oversized, wantStatus: http.StatusRequestEntityTooLarge, wantText: "too large"},
		{name: "join malformed", path: "/rooms/join", rawBody: "code=%ZZ", wantStatus: http.StatusBadRequest, wantText: "Unable to read form submission"},
		{name: "join oversized", path: "/rooms/join", rawBody: "username=" + oversized, wantStatus: http.StatusRequestEntityTooLarge, wantText: "too large"},
		{name: "join by code malformed", path: "/rooms/" + code + "/join", rawBody: "username=%ZZ", wantStatus: http.StatusBadRequest, wantText: "Unable to read form submission"},
		{name: "join by code oversized", path: "/rooms/" + code + "/join", rawBody: "username=" + oversized, wantStatus: http.StatusRequestEntityTooLarge, wantText: "too large"},
		{name: "action malformed", path: "/rooms/" + code + "/actions", rawBody: "direction=%ZZ", wantStatus: http.StatusBadRequest, wantText: "Unable to read form submission"},
		{name: "action oversized", path: "/rooms/" + code + "/actions", rawBody: "direction=" + oversized, wantStatus: http.StatusRequestEntityTooLarge, wantText: "too large"},
		{name: "leave malformed", path: "/rooms/" + code + "/leave", rawBody: "x=%ZZ", wantStatus: http.StatusBadRequest, wantText: "Unable to read form submission"},
		{name: "leave oversized", path: "/rooms/" + code + "/leave", rawBody: "x=" + oversized, wantStatus: http.StatusRequestEntityTooLarge, wantText: "too large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := app.client()
			response := client.request(http.MethodPost, tc.path, nil, tc.rawBody, false)
			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, tc.wantStatus, response.Body.String())
			}
			if got := response.Header().Get("Set-Cookie"); got != "" {
				t.Fatalf("failed form set cookie %q", got)
			}
			if client.cookie != nil {
				t.Fatalf("failed form created client cookie %+v", client.cookie)
			}
			if !strings.Contains(response.Body.String(), tc.wantText) {
				t.Fatalf("response body missing %q: %s", tc.wantText, response.Body.String())
			}
		})
	}
}

func TestAuthorizedMutationFormErrorPreservesStatusAndState(t *testing.T) {
	app := newRoomTestApp()
	host := app.client()
	code, _ := createRoom(t, host, "Host")

	malformed := host.request(http.MethodPost, "/rooms/"+code+"/actions", nil, "direction=%ZZ", false)
	assertStatus(t, malformed, http.StatusBadRequest)
	if got := malformed.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("authorized malformed action set cookie %q", got)
	}
	if !strings.Contains(malformed.Body.String(), `id="room-state"`) || !strings.Contains(malformed.Body.String(), "Unable to read form submission") {
		t.Fatalf("authorized malformed action body = %s", malformed.Body.String())
	}

	oversized := host.request(http.MethodPost, "/rooms/"+code+"/leave", nil, "x="+strings.Repeat("y", 17*1024), false)
	assertStatus(t, oversized, http.StatusRequestEntityTooLarge)
	if got := oversized.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("authorized oversized leave set cookie %q", got)
	}
	if !strings.Contains(oversized.Body.String(), `id="room-state"`) || !strings.Contains(oversized.Body.String(), "too large") {
		t.Fatalf("authorized oversized leave body = %s", oversized.Body.String())
	}
}

func TestSessionLimitReturnsServiceUnavailable(t *testing.T) {
	manager := session.NewManager()
	firstID, err := manager.CreateSession()
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index < session.MaxSessions; index++ {
		if _, err := manager.CreateSession(); err != nil {
			t.Fatalf("seed session %d: %v", index, err)
		}
	}
	app := &roomTestApp{
		handler: &handlers.Handler{
			Manager: manager,
			Matches: match.NewRegistry(),
		},
	}
	app.router = app.handler.Routes()

	client := app.client()
	response := client.get("/")
	assertStatus(t, response, http.StatusServiceUnavailable)
	if got := response.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("session limit response set cookie %q", got)
	}

	existing := app.client()
	existing.cookie = &http.Cookie{Name: "session_id", Value: firstID}
	reuse := existing.get("/")
	assertStatus(t, reuse, http.StatusOK)
	if got := reuse.Header().Get("Set-Cookie"); !strings.Contains(got, "session_id="+firstID) {
		t.Fatalf("existing session reuse Set-Cookie = %q, want session %q", got, firstID)
	}
}
