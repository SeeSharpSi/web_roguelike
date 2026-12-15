package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"seesharpsi/web_roguelike/match"
)

func TestErrorStatusMappings(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{name: "room not found", err: match.ErrRoomNotFound, want: http.StatusNotFound},
		{name: "not member", err: match.ErrNotMember, want: http.StatusUnauthorized},
		{name: "invalid username", err: match.ErrInvalidUsername, want: http.StatusUnprocessableEntity},
		{name: "invalid move", err: match.ErrInvalidMove, want: http.StatusUnprocessableEntity},
		{name: "invalid action", err: match.ErrInvalidAction, want: http.StatusUnprocessableEntity},
		{name: "not host", err: match.ErrNotHost, want: http.StatusForbidden},
		{name: "room full", err: match.ErrRoomFull, want: http.StatusConflict},
		{name: "game started", err: match.ErrGameStarted, want: http.StatusConflict},
		{name: "not active", err: match.ErrNotActive, want: http.StatusConflict},
		{name: "already in room", err: match.ErrAlreadyInRoom, want: http.StatusConflict},
		{name: "already locked", err: match.ErrAlreadyLocked, want: http.StatusConflict},
		{name: "room limit", err: match.ErrRoomLimit, want: http.StatusTooManyRequests},
		{name: "closed", err: match.ErrClosed, want: http.StatusGone},
		{name: "wrapped closed", err: fmt.Errorf("leave failed: %w", match.ErrClosed), want: http.StatusGone},
		{name: "unknown", err: errors.New("boom"), want: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := errorStatus(tc.err); got != tc.want {
				t.Fatalf("errorStatus(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

func TestRenderJoinErrorStatuses(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{name: "closed", err: match.ErrClosed, want: http.StatusGone},
		{name: "not found", err: match.ErrRoomNotFound, want: http.StatusNotFound},
		{name: "already in room", err: match.ErrAlreadyInRoom, want: http.StatusConflict},
		{name: "already locked", err: match.ErrAlreadyLocked, want: http.StatusConflict},
		{name: "room limit", err: match.ErrRoomLimit, want: http.StatusTooManyRequests},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handler{}
			request := httptest.NewRequest(http.MethodPost, "/rooms/ABCDEF/join", nil)
			recorder := httptest.NewRecorder()
			h.renderJoinError(recorder, request, "ABCDEF", "Player", tc.err)
			if recorder.Code != tc.want {
				t.Fatalf("renderJoinError(%v) status = %d, want %d; body=%s", tc.err, recorder.Code, tc.want, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), tc.err.Error()) {
				t.Errorf("renderJoinError body missing %q: %s", tc.err.Error(), recorder.Body.String())
			}
		})
	}
}

func TestRenderMutationErrorClosedReturnsGone(t *testing.T) {
	h := &Handler{Matches: match.NewRegistry()}
	request := httptest.NewRequest(http.MethodPost, "/rooms/ABCDEF/leave", nil)
	request.SetPathValue("code", "ABCDEF")
	recorder := httptest.NewRecorder()
	h.renderMutationError(recorder, request, "session-id", http.StatusGone, match.ErrClosed.Error(), match.ErrClosed)
	if recorder.Code != http.StatusGone {
		t.Fatalf("closed mutation error status = %d, want %d; body=%s", recorder.Code, http.StatusGone, recorder.Body.String())
	}

	htmxRequest := httptest.NewRequest(http.MethodPost, "/rooms/ABCDEF/leave", nil)
	htmxRequest.SetPathValue("code", "ABCDEF")
	htmxRequest.Header.Set("HX-Request", "true")
	htmxRecorder := httptest.NewRecorder()
	h.renderMutationError(htmxRecorder, htmxRequest, "session-id", http.StatusGone, match.ErrClosed.Error(), match.ErrClosed)
	if htmxRecorder.Code != http.StatusGone {
		t.Fatalf("closed HTMX mutation error status = %d, want %d", htmxRecorder.Code, http.StatusGone)
	}
	if got := htmxRecorder.Header().Get("HX-Redirect"); got != "/rooms/ABCDEF" {
		t.Fatalf("closed HTMX HX-Redirect = %q, want /rooms/ABCDEF", got)
	}
	if htmxRecorder.Body.Len() != 0 {
		t.Fatalf("closed HTMX body = %q, want empty", htmxRecorder.Body.String())
	}
}

func TestRenderMutationErrorNotFoundReturnsNotFound(t *testing.T) {
	h := &Handler{Matches: match.NewRegistry()}
	request := httptest.NewRequest(http.MethodPost, "/rooms/ABCDEF/leave", nil)
	request.SetPathValue("code", "ABCDEF")
	recorder := httptest.NewRecorder()
	h.renderMutationError(recorder, request, "session-id", http.StatusNotFound, match.ErrRoomNotFound.Error(), match.ErrRoomNotFound)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing mutation error status = %d, want %d; body=%s", recorder.Code, http.StatusNotFound, recorder.Body.String())
	}
}

func TestHeartbeatIntervalDefaults(t *testing.T) {
	h := &Handler{}
	if got := h.heartbeatInterval(); got != defaultHeartbeatInterval {
		t.Fatalf("default heartbeat interval = %v, want %v", got, defaultHeartbeatInterval)
	}
	if defaultHeartbeatInterval != 15*time.Second {
		t.Fatalf("default heartbeat interval = %v, want 15s", defaultHeartbeatInterval)
	}
}

func TestParseActionForm(t *testing.T) {
	cases := []struct {
		name string
		form url.Values
		want match.Action
	}{
		{
			name: "blank action defaults to move and preserves direction normalization",
			form: url.Values{"direction": {" North "}},
			want: match.Action{Kind: match.ActionMove, Direction: "north"},
		},
		{
			name: "blank action with blank direction remains invalid move payload",
			form: url.Values{},
			want: match.Action{Kind: match.ActionMove},
		},
		{
			name: "all fields trimmed and lowercased",
			form: url.Values{
				"action":      {" Attack "},
				"direction":   {" East "},
				"item":        {" Med_Gel "},
				"target_kind": {" Player "},
				"target_id":   {" p2 "},
			},
			want: match.Action{
				Kind:       match.ActionAttack,
				Direction:  "east",
				Item:       "Med_Gel",
				TargetKind: match.TargetPlayer,
				TargetID:   "p2",
			},
		},
		{
			name: "wait action ignores unrelated fields except trimming",
			form: url.Values{
				"action": {" WAIT "},
				"item":   {" charge "},
			},
			want: match.Action{Kind: match.ActionWait, Item: "charge"},
		},
		{
			name: "use item action",
			form: url.Values{
				"action":    {" USE_ITEM "},
				"item":      {" clapper "},
				"direction": {" West "},
			},
			want: match.Action{Kind: match.ActionUseItem, Item: "clapper", Direction: "west"},
		},
		{
			name: "drop and pickup actions",
			form: url.Values{
				"action": {"drop_item"},
				"item":   {" keycard"},
			},
			want: match.Action{Kind: match.ActionDropItem, Item: "keycard"},
		},
		{
			name: "intruder target kind lowercased",
			form: url.Values{
				"action":      {"attack"},
				"target_kind": {" INTRUDER "},
				"target_id":   {" intruder-1 "},
			},
			want: match.Action{Kind: match.ActionAttack, TargetKind: match.TargetIntruder, TargetID: "intruder-1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/rooms/ABCDEF/actions", strings.NewReader(tc.form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm error = %v", err)
			}
			if got := parseActionForm(request); got != tc.want {
				t.Fatalf("parseActionForm() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
