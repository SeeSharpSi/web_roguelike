package handlers_test

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"seesharpsi/web_roguelike/handlers"
)

func readSSEKeepalive(t *testing.T, reader *bufio.Reader) {
	t.Helper()
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE keepalive: %v", err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			return
		}
		if !strings.HasPrefix(line, ":") {
			t.Fatalf("expected SSE keepalive comment, got %q", line)
		}
	}
}

func TestRoomEventsHeartbeatDoesNotRefreshSessionAndTouchesRoom(t *testing.T) {
	app := newRoomTestApp()
	app.handler.HeartbeatInterval = 50 * time.Millisecond
	host := app.client()
	code, _ := createRoom(t, host, "Host")
	server := startEventServer(t, app)

	_, reader := openEventStream(t, server, host, code, "")
	readServerEvent(t, reader)
	hostID := host.sessionID(t)
	baseline := app.handler.Manager.PeekSession(hostID)
	if baseline == nil {
		t.Fatal("host session missing after opening event stream")
	}
	for index := 0; index < 5; index++ {
		readSSEKeepalive(t, reader)
	}
	after := app.handler.Manager.PeekSession(hostID)
	if after == nil {
		t.Fatal("host session disappeared during heartbeats")
	}
	if !after.LastAccessed.Equal(baseline.LastAccessed) {
		t.Fatalf("heartbeats refreshed session idle time from %v to %v", baseline.LastAccessed, after.LastAccessed)
	}

	// Without Touch, the initial Watch would now be about 250ms old and the
	// room would be closed by this cleanup threshold.
	app.handler.Matches.Cleanup(time.Now(), 150*time.Millisecond)
	if _, err := app.handler.Matches.Snapshot(code, hostID); err != nil {
		t.Fatalf("heartbeats did not refresh room activity: %v", err)
	}
}

func TestRoomEventsHeartbeatRedirectsAfterSessionCleanup(t *testing.T) {
	app := newRoomTestApp()
	app.handler.HeartbeatInterval = 20 * time.Millisecond
	host := app.client()
	code, _ := createRoom(t, host, "Host")
	server := startEventServer(t, app)

	_, reader := openEventStream(t, server, host, code, "")
	readServerEvent(t, reader)

	app.handler.Manager.Cleanup(time.Now().Add(48*time.Hour), time.Hour)
	redirect := readServerEvent(t, reader)
	if redirect.event != "room-redirect" || redirect.data != "/rooms/"+code {
		t.Fatalf("expired-session heartbeat event = %+v, want redirect to /rooms/%s", redirect, code)
	}
	if _, err := reader.ReadString('\n'); err != io.EOF {
		t.Fatalf("stream read after expired-session redirect error = %v, want EOF", err)
	}
}

func TestRoomEventsPeerUpdateDoesNotRefreshSession(t *testing.T) {
	app := newRoomTestApp()
	app.handler.HeartbeatInterval = time.Hour
	host := app.client()
	code, _ := createRoom(t, host, "Host")
	server := startEventServer(t, app)

	_, reader := openEventStream(t, server, host, code, "")
	readServerEvent(t, reader)
	hostID := host.sessionID(t)
	baseline := app.handler.Manager.PeekSession(hostID)
	if baseline == nil {
		t.Fatal("host session missing after opening event stream")
	}

	guest := app.client()
	guest.get("/")
	joined := guest.post("/rooms/"+code+"/join", mapValues("username", "Guest"))
	if joined.Code != http.StatusSeeOther {
		t.Fatalf("guest join status = %d; body=%s", joined.Code, joined.Body.String())
	}
	update := readServerEvent(t, reader)
	if update.event != "" {
		t.Fatalf("peer update event name = %q, want unnamed room state", update.event)
	}
	after := app.handler.Manager.PeekSession(hostID)
	if after == nil {
		t.Fatal("host session disappeared during peer update")
	}
	if !after.LastAccessed.Equal(baseline.LastAccessed) {
		t.Fatalf("peer update refreshed session idle time from %v to %v", baseline.LastAccessed, after.LastAccessed)
	}
}

func TestRoomEventsStreamLimitPerSession(t *testing.T) {
	app := newRoomTestApp()
	app.handler.HeartbeatInterval = time.Hour
	host := app.client()
	code, _ := createRoom(t, host, "Host")

	var active atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active.Add(1)
		defer active.Add(-1)
		app.router.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	responses := make([]*http.Response, 0, handlers.MaxEventStreamsPerSession)
	for index := 0; index < handlers.MaxEventStreamsPerSession; index++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/rooms/"+code+"/events", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(host.cookie)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("open stream %d: %v", index, err)
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			t.Fatalf("stream %d status = %d, want %d", index, response.StatusCode, http.StatusOK)
		}
		responses = append(responses, response)
		readServerEvent(t, bufio.NewReader(response.Body))
	}

	excessRequest, err := http.NewRequest(http.MethodGet, server.URL+"/rooms/"+code+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	excessRequest.AddCookie(host.cookie)
	excessResponse, err := http.DefaultClient.Do(excessRequest)
	if err != nil {
		t.Fatal(err)
	}
	excessBody, err := io.ReadAll(excessResponse.Body)
	excessResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if excessResponse.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("excess stream status = %d, want %d; body=%s", excessResponse.StatusCode, http.StatusTooManyRequests, excessBody)
	}
	if !strings.Contains(string(excessBody), "Too many") {
		t.Fatalf("excess stream body = %q, want limit explanation", excessBody)
	}

	cancel()
	for _, response := range responses {
		response.Body.Close()
	}
	deadline := time.Now().Add(2 * time.Second)
	for active.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("stream handlers did not exit after cancellation; active=%d", active.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}

	freshCtx, freshCancel := context.WithCancel(context.Background())
	defer freshCancel()
	freshRequest, err := http.NewRequestWithContext(freshCtx, http.MethodGet, server.URL+"/rooms/"+code+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	freshRequest.AddCookie(host.cookie)
	freshResponse, err := http.DefaultClient.Do(freshRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer freshResponse.Body.Close()
	if freshResponse.StatusCode != http.StatusOK {
		t.Fatalf("stream after release status = %d, want %d", freshResponse.StatusCode, http.StatusOK)
	}
	readServerEvent(t, bufio.NewReader(freshResponse.Body))
}

func TestRoomEventsShutdownContextReturns(t *testing.T) {
	app := newRoomTestApp()
	app.handler.HeartbeatInterval = time.Hour
	shutdownCtx, cancelShutdown := context.WithCancel(context.Background())
	defer cancelShutdown()
	app.handler.ShutdownCtx = shutdownCtx
	host := app.client()
	code, _ := createRoom(t, host, "Host")

	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		app.router.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	response, reader := openEventStream(t, server, host, code, "")
	readServerEvent(t, reader)
	cancelShutdown()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("event handler did not return after shutdown cancellation")
	}
	if _, err := reader.ReadString('\n'); err != io.EOF {
		t.Fatalf("stream read after shutdown error = %v, want EOF", err)
	}
	response.Body.Close()
}

func TestRoomEventsSurviveServerTimeouts(t *testing.T) {
	app := newRoomTestApp()
	app.handler.HeartbeatInterval = 25 * time.Millisecond
	host := app.client()
	code, _ := createRoom(t, host, "Host")

	server := httptest.NewUnstartedServer(app.router)
	server.Config.ReadHeaderTimeout = 100 * time.Millisecond
	server.Config.ReadTimeout = 100 * time.Millisecond
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Config.IdleTimeout = 100 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)

	_, reader := openEventStream(t, server, host, code, "")
	readServerEvent(t, reader)
	deadline := time.Now().Add(350 * time.Millisecond)
	for time.Now().Before(deadline) {
		readSSEKeepalive(t, reader)
	}
}
