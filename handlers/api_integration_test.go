package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/handlers"
	"seesharpsi/web_roguelike/match"
	"seesharpsi/web_roguelike/session"
)

type apiTestClient struct {
	app    *roomTestApp
	cookie *http.Cookie
}

func newAPITestApp(seed uint64) *roomTestApp {
	h := &handlers.Handler{
		Manager: session.NewManager(),
		Matches: match.NewSeededRegistry(seed),
	}
	return &roomTestApp{handler: h, router: h.Routes()}
}

func (client *apiTestClient) request(method, path, rawBody string) (*httptest.ResponseRecorder, map[string]any) {
	request := httptest.NewRequest(method, path, strings.NewReader(rawBody))
	if rawBody != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if client.cookie != nil {
		request.AddCookie(client.cookie)
	}
	recorder := httptest.NewRecorder()
	client.app.router.ServeHTTP(recorder, request)
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "session_id" {
			copied := *cookie
			client.cookie = &copied
			break
		}
	}
	var decoded map[string]any
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
			panic("API response body was not JSON: " + err.Error() + "; body=" + recorder.Body.String())
		}
	}
	return recorder, decoded
}

func (client *apiTestClient) post(path string, payload any) (*httptest.ResponseRecorder, map[string]any) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return client.request(http.MethodPost, path, string(encoded))
}

func (client *apiTestClient) get(path string) (*httptest.ResponseRecorder, map[string]any) {
	return client.request(http.MethodGet, path, "")
}

func assertAPIError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("API status = %d, want %d; body=%s", recorder.Code, status, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("API error Content-Type = %q, want JSON", contentType)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode API error: %v; body=%s", err, recorder.Body.String())
	}
	if body.Error.Code != code || body.Error.Message == "" {
		t.Fatalf("API error = %+v, want code %q with message", body.Error, code)
	}
}

func TestAPIFullMultiplayerFlow(t *testing.T) {
	app := newAPITestApp(1)
	alice := &apiTestClient{app: app}
	bob := &apiTestClient{app: app}

	recorder, created := alice.post("/api/rooms", map[string]string{"username": "Alice"})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201; body=%s", recorder.Code, recorder.Body.String())
	}
	if alice.cookie == nil || alice.cookie.Value == "" {
		t.Fatal("create room did not set session_id cookie")
	}
	if created["schema_version"].(float64) != 1 {
		t.Fatalf("schema_version = %v, want 1", created["schema_version"])
	}
	room := created["room"].(map[string]any)
	code := room["code"].(string)
	if code == "" || room["status"] != "lobby" {
		t.Fatalf("created room = %+v", room)
	}
	viewer := created["viewer"].(map[string]any)
	if viewer["username"] != "Alice" || viewer["is_host"] != true {
		t.Fatalf("created viewer = %+v", viewer)
	}
	if _, hasResults := created["results"]; hasResults {
		t.Fatal("lobby observation exposed results")
	}
	if len(created["legal_actions"].([]any)) != 0 {
		t.Fatal("lobby viewer has legal game actions")
	}
	hostActions := created["host_actions"].([]any)
	if len(hostActions) != 1 || hostActions[0].(map[string]any)["id"] != "start" {
		t.Fatalf("lobby host_actions = %+v, want start", hostActions)
	}

	recorder, joined := bob.post("/api/rooms/join", map[string]string{"code": strings.ToLower(code), "username": "Bob"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("join status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if bob.cookie == nil || bob.cookie.Value == "" {
		t.Fatal("join did not set session_id cookie")
	}
	if crew := joined["crew"].([]any); len(crew) != 2 {
		t.Fatalf("lobby crew len = %d, want 2", len(crew))
	}
	if len(joined["host_actions"].([]any)) != 0 {
		t.Fatal("non-host join observation exposed host actions")
	}

	recorder, _ = bob.post("/api/rooms/"+code+"/start", map[string]string{})
	assertAPIError(t, recorder, http.StatusForbidden, "not_host")

	recorder, started := alice.post("/api/rooms/"+code+"/start", map[string]string{})
	if recorder.Code != http.StatusOK {
		t.Fatalf("start status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	room = started["room"].(map[string]any)
	if room["status"] != "active" || room["round"].(float64) != 1 {
		t.Fatalf("started room = %+v", room)
	}
	aliceViewer := started["viewer"].(map[string]any)
	if aliceViewer["role"] == nil || len(started["legal_actions"].([]any)) == 0 {
		t.Fatalf("started viewer missing role or legal actions: viewer=%+v actions=%+v", aliceViewer, started["legal_actions"])
	}
	// Bob's observation must not contain Alice's hidden role or results.
	recorder, bobObservation := bob.get("/api/rooms/" + code + "/observation")
	if recorder.Code != http.StatusOK {
		t.Fatalf("observation status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if _, hasResults := bobObservation["results"]; hasResults {
		t.Fatal("active observation exposed results")
	}
	for _, rawCrew := range bobObservation["crew"].([]any) {
		member := rawCrew.(map[string]any)
		if _, hasRole := member["role"]; hasRole {
			t.Fatalf("crew member exposed role before finish: %+v", member)
		}
	}
	if bobObservation["viewer"].(map[string]any)["role"] == nil {
		t.Fatal("viewer observation missing own role")
	}

	// Alice locks wait; Bob sees Alice locked and can still observe state.
	recorder, aliceLocked := alice.post("/api/rooms/"+code+"/actions", map[string]string{"action_id": "wait"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("alice lock status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if aliceLocked["viewer"].(map[string]any)["locked"] != true ||
		len(aliceLocked["legal_actions"].([]any)) != 0 ||
		aliceLocked["room"].(map[string]any)["round"].(float64) != 1 {
		t.Fatalf("alice locked observation = %+v", aliceLocked)
	}
	// Locking again is rejected with already_locked.
	recorder, _ = alice.post("/api/rooms/"+code+"/actions", map[string]string{"action_id": "wait"})
	assertAPIError(t, recorder, http.StatusConflict, "already_locked")

	recorder, bobObservation = bob.get("/api/rooms/" + code + "/observation")
	if recorder.Code != http.StatusOK {
		t.Fatalf("bob observation status = %d", recorder.Code)
	}
	crewBeforeResolution := bobObservation["crew"].([]any)
	if crewBeforeResolution[0].(map[string]any)["locked"] != true {
		t.Fatalf("bob does not see alice locked: %+v", crewBeforeResolution)
	}

	// Bob's wait is the last lock and resolves round 1.
	recorder, afterRound := bob.post("/api/rooms/"+code+"/actions", map[string]string{"action_id": "wait"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("bob lock status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if afterRound["room"].(map[string]any)["round"].(float64) != 2 {
		t.Fatalf("round after resolution = %v, want 2", afterRound["room"].(map[string]any)["round"])
	}
	if afterRound["viewer"].(map[string]any)["locked"] != false {
		t.Fatal("viewer remained locked after resolution")
	}
	if len(afterRound["legal_actions"].([]any)) == 0 {
		t.Fatal("viewer has no legal actions at start of round 2")
	}

	// Explicit action fields also work and reject direct PvP targeting.
	recorder, _ = alice.post("/api/rooms/"+code+"/actions", map[string]any{
		"action":      "attack",
		"target_kind": "player",
		"target_id":   "p2",
	})
	assertAPIError(t, recorder, http.StatusUnprocessableEntity, "invalid_action")

	// Partial lock then host resolve (AFK escape) advances the round.
	recorder, _ = alice.post("/api/rooms/"+code+"/actions", map[string]string{"action_id": "wait"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("alice round-2 lock status = %d", recorder.Code)
	}
	recorder, resolved := alice.post("/api/rooms/"+code+"/resolve", map[string]string{})
	if recorder.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if resolved["room"].(map[string]any)["round"].(float64) != 3 {
		t.Fatalf("round after resolve = %v, want 3", resolved["room"].(map[string]any)["round"])
	}

	// Invalid action id and malformed JSON use structured JSON errors.
	recorder, _ = alice.post("/api/rooms/"+code+"/actions", map[string]string{"action_id": "attack:nobody"})
	assertAPIError(t, recorder, http.StatusUnprocessableEntity, "invalid_action")
	recorder, _ = alice.request(http.MethodPost, "/api/rooms/"+code+"/actions", "{not-json")
	assertAPIError(t, recorder, http.StatusBadRequest, "invalid_json")
	recorder, _ = alice.request(http.MethodPost, "/api/rooms/"+code+"/actions", `{"bogus":true}`)
	assertAPIError(t, recorder, http.StatusBadRequest, "invalid_json")

	// Host finish reveals results.
	recorder, finished := alice.post("/api/rooms/"+code+"/finish", map[string]string{})
	if recorder.Code != http.StatusOK {
		t.Fatalf("finish status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	finishedRoom := finished["room"].(map[string]any)
	if finishedRoom["status"] != "finished" || finishedRoom["end_reason"] != "The host ended the game." {
		t.Fatalf("finished room = %+v", finishedRoom)
	}
	results := finished["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("finished results len = %d, want 2", len(results))
	}
	for _, rawResult := range results {
		result := rawResult.(map[string]any)
		if result["role"].(map[string]any)["label"] == "" {
			t.Fatalf("finished result missing revealed role: %+v", result)
		}
	}
	if len(finished["legal_actions"].([]any)) != 0 || len(finished["host_actions"].([]any)) != 0 {
		t.Fatalf("finished observation exposed actions: %+v", finished)
	}
	recorder, bobFinished := bob.get("/api/rooms/" + code + "/observation")
	if recorder.Code != http.StatusOK {
		t.Fatalf("bob finished observation status = %d", recorder.Code)
	}
	if len(bobFinished["results"].([]any)) != 2 {
		t.Fatalf("bob finished results len = %d, want 2", len(bobFinished["results"].([]any)))
	}
}

func TestAPIErrorsAndLeave(t *testing.T) {
	app := newAPITestApp(2)
	client := &apiTestClient{app: app}

	// Malformed/oversized create does not set a cookie.
	recorder, _ := client.request(http.MethodPost, "/api/rooms", "{bad")
	assertAPIError(t, recorder, http.StatusBadRequest, "invalid_json")
	if len(recorder.Result().Cookies()) != 0 {
		t.Fatal("invalid JSON create set a cookie")
	}
	recorder, _ = client.request(http.MethodPost, "/api/rooms", `{"username":"`+strings.Repeat("x", 17*1024)+`"}`)
	assertAPIError(t, recorder, http.StatusRequestEntityTooLarge, "body_too_large")

	// Observation requires an existing session and membership.
	recorder, _ = client.get("/api/rooms/ABCDEF/observation")
	assertAPIError(t, recorder, http.StatusUnauthorized, "not_member")
	recorder, created := client.post("/api/rooms", map[string]string{"username": "Host"})
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d", recorder.Code)
	}
	code := created["room"].(map[string]any)["code"].(string)
	recorder, _ = client.get("/api/rooms/NOTREAL/observation")
	assertAPIError(t, recorder, http.StatusNotFound, "room_not_found")
	recorder, _ = client.post("/api/rooms/join", map[string]string{"code": "NOTREAL", "username": "X"})
	assertAPIError(t, recorder, http.StatusNotFound, "room_not_found")

	// Starting/skipping through host actions, then leave returns JSON.
	recorder, _ = client.post("/api/rooms/"+code+"/start", map[string]string{})
	if recorder.Code != http.StatusOK {
		t.Fatalf("start status = %d", recorder.Code)
	}
	recorder, left := client.post("/api/rooms/"+code+"/leave", map[string]string{})
	if recorder.Code != http.StatusOK || left["left"] != true {
		t.Fatalf("leave response = status %d body %+v", recorder.Code, left)
	}
	recorder, _ = client.get("/api/rooms/" + code + "/observation")
	assertAPIError(t, recorder, http.StatusNotFound, "room_not_found")
}
