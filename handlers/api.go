package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/gameapi"
	"seesharpsi/web_roguelike/match"
	"seesharpsi/web_roguelike/session"
)

const maxAPIBody = 16 << 10

type apiErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiErrorResponse struct {
	Error apiErrorBody `json:"error"`
}

type apiCreateRoomRequest struct {
	Username string `json:"username"`
}

type apiJoinRoomRequest struct {
	Code     string `json:"code"`
	Username string `json:"username"`
}

type apiActionRequest struct {
	ActionID   string `json:"action_id"`
	Action     string `json:"action"`
	Direction  string `json:"direction"`
	Item       string `json:"item"`
	Weapon     string `json:"weapon"`
	Distance   int    `json:"distance"`
	Count      int    `json:"count"`
	TargetKind string `json:"target_kind"`
	TargetID   string `json:"target_id"`
}

// APICreateRoom creates a lobby through the JSON API and returns the creator's
// observation. The session cookie is set on the response.
func (h *Handler) APICreateRoom(w http.ResponseWriter, r *http.Request) {
	var request apiCreateRoomRequest
	if !decodeAPIJSON(w, r, &request) {
		return
	}
	sess, ok := h.getAPISession(w, r, true)
	if !ok {
		return
	}
	snapshot, err := h.Matches.Create(sess.ID, request.Username)
	if err != nil {
		h.writeAPIMatchError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusCreated, gameapi.Build(snapshot))
}

// APIJoinRoom joins a lobby or reconnects by username and returns the
// player's observation.
func (h *Handler) APIJoinRoom(w http.ResponseWriter, r *http.Request) {
	var request apiJoinRoomRequest
	if !decodeAPIJSON(w, r, &request) {
		return
	}
	sess, ok := h.getAPISession(w, r, true)
	if !ok {
		return
	}
	code := match.NormalizeCode(request.Code)
	snapshot, err := h.Matches.Join(code, sess.ID, request.Username)
	if err != nil {
		h.writeAPIMatchError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, gameapi.Build(snapshot))
}

// APIObservation returns the viewer-specific JSON observation, including
// legal actions and host actions currently available.
func (h *Handler) APIObservation(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.getAPISession(w, r, false)
	if !ok {
		return
	}
	code := match.NormalizeCode(r.PathValue("code"))
	snapshot, err := h.Matches.Snapshot(code, sess.ID)
	if err != nil {
		h.writeAPIMatchError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, gameapi.Build(snapshot))
}

func (h *Handler) APIStart(w http.ResponseWriter, r *http.Request) {
	h.apiMutate(w, r, func(code, sessionID string) (match.Snapshot, error) {
		return h.Matches.Start(code, sessionID)
	})
}

func (h *Handler) APIResolve(w http.ResponseWriter, r *http.Request) {
	h.apiMutate(w, r, func(code, sessionID string) (match.Snapshot, error) {
		return h.Matches.ResolvePending(code, sessionID)
	})
}

func (h *Handler) APIFinish(w http.ResponseWriter, r *http.Request) {
	h.apiMutate(w, r, func(code, sessionID string) (match.Snapshot, error) {
		return h.Matches.Finish(code, sessionID)
	})
}

func (h *Handler) APIAction(w http.ResponseWriter, r *http.Request) {
	var request apiActionRequest
	if !decodeAPIJSON(w, r, &request) {
		return
	}
	sess, ok := h.getAPISession(w, r, false)
	if !ok {
		return
	}
	code := match.NormalizeCode(r.PathValue("code"))
	actionID := strings.TrimSpace(request.ActionID)
	var action match.Action
	if actionID != "" {
		snapshot, err := h.Matches.Snapshot(code, sess.ID)
		if err != nil {
			h.writeAPIMatchError(w, err)
			return
		}
		legal, found := match.FindLegalAction(snapshot, actionID)
		if !found {
			switch {
			case snapshot.Status != match.Active:
				h.writeAPIMatchError(w, match.ErrNotActive)
			case snapshot.Viewer.Locked:
				h.writeAPIMatchError(w, match.ErrAlreadyLocked)
			case !snapshot.Viewer.Player.Alive:
				h.writeAPIMatchError(w, match.ErrInvalidAction)
			default:
				h.writeAPIMatchError(w, match.ErrInvalidAction)
			}
			return
		}
		action = legal.Action
	} else {
		kind := strings.ToLower(strings.TrimSpace(request.Action))
		if kind == "" {
			kind = string(match.ActionMove)
		}
		action = match.Action{
			Kind:       match.ActionKind(kind),
			Direction:  strings.ToLower(strings.TrimSpace(request.Direction)),
			Item:       game.ItemType(strings.TrimSpace(request.Item)),
			Weapon:     game.ItemType(strings.TrimSpace(request.Weapon)),
			Distance:   request.Distance,
			Count:      request.Count,
			TargetKind: match.TargetKind(strings.ToLower(strings.TrimSpace(request.TargetKind))),
			TargetID:   strings.TrimSpace(request.TargetID),
		}
	}
	snapshot, err := h.Matches.SubmitAction(code, sess.ID, action)
	if err != nil {
		h.writeAPIMatchError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, gameapi.Build(snapshot))
}

func (h *Handler) APILeave(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.getAPISession(w, r, false)
	if !ok {
		return
	}
	code := match.NormalizeCode(r.PathValue("code"))
	if err := h.Matches.Leave(code, sess.ID); err != nil {
		h.writeAPIMatchError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]bool{"left": true})
}

func (h *Handler) apiMutate(w http.ResponseWriter, r *http.Request, apply func(code, sessionID string) (match.Snapshot, error)) {
	sess, ok := h.getAPISession(w, r, false)
	if !ok {
		return
	}
	code := match.NormalizeCode(r.PathValue("code"))
	snapshot, err := apply(code, sess.ID)
	if err != nil {
		h.writeAPIMatchError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, gameapi.Build(snapshot))
}

func (h *Handler) getAPISession(w http.ResponseWriter, r *http.Request, create bool) (*session.Session, bool) {
	if h.Manager == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Session manager unavailable")
		return nil, false
	}
	if create {
		sess, cookie, err := h.Manager.GetOrCreateSession(r)
		if err != nil {
			if errors.Is(err, session.ErrSessionLimit) {
				writeAPIError(w, http.StatusServiceUnavailable, "session_limit", "Session limit reached")
				return nil, false
			}
			writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unable to load session")
			return nil, false
		}
		http.SetCookie(w, &cookie)
		return sess, true
	}
	cookie, err := r.Cookie("session_id")
	if err != nil || cookie.Value == "" {
		writeAPIError(w, http.StatusUnauthorized, "not_member", match.ErrNotMember.Error())
		return nil, false
	}
	sess := h.Manager.GetSession(cookie.Value)
	if sess == nil {
		writeAPIError(w, http.StatusUnauthorized, "not_member", match.ErrNotMember.Error())
		return nil, false
	}
	return sess, true
}

func decodeAPIJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAPIBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeAPIError(w, http.StatusRequestEntityTooLarge, "body_too_large", "JSON request body is too large")
			return false
		}
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "Request body must be a single JSON object")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "Request body must contain one JSON object")
		return false
	}
	return true
}

func writeAPIJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeAPIJSON(w, status, apiErrorResponse{Error: apiErrorBody{Code: code, Message: message}})
}

func (h *Handler) writeAPIMatchError(w http.ResponseWriter, err error) {
	writeAPIError(w, errorStatus(err), apiErrorCode(err), err.Error())
}

func apiErrorCode(err error) string {
	switch {
	case errors.Is(err, match.ErrRoomNotFound):
		return "room_not_found"
	case errors.Is(err, match.ErrNotMember):
		return "not_member"
	case errors.Is(err, match.ErrInvalidUsername):
		return "invalid_username"
	case errors.Is(err, match.ErrRoomFull):
		return "room_full"
	case errors.Is(err, match.ErrGameStarted):
		return "game_started"
	case errors.Is(err, match.ErrNotHost):
		return "not_host"
	case errors.Is(err, match.ErrNotActive):
		return "not_active"
	case errors.Is(err, match.ErrInvalidAction), errors.Is(err, match.ErrInvalidMove):
		return "invalid_action"
	case errors.Is(err, match.ErrAlreadyLocked):
		return "already_locked"
	case errors.Is(err, match.ErrClosed):
		return "closed"
	case errors.Is(err, match.ErrAlreadyInRoom):
		return "already_in_room"
	case errors.Is(err, match.ErrRoomLimit):
		return "room_limit"
	default:
		return "internal_error"
	}
}
