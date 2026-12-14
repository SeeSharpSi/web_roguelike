package session

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPeekSessionDoesNotUpdateLastAccessed(t *testing.T) {
	manager := NewManager()
	id, err := manager.CreateSession()
	if err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-time.Hour)
	manager.mutex.Lock()
	manager.sessions[id].LastAccessed = stale
	manager.mutex.Unlock()

	got := manager.PeekSession(id)
	if got == nil || got.ID != id {
		t.Fatalf("PeekSession(%q) = %+v, want stored session", id, got)
	}
	if !got.LastAccessed.Equal(stale) {
		t.Fatalf("PeekSession LastAccessed = %v, want %v", got.LastAccessed, stale)
	}
	got.ID = "mutated-copy"
	got.LastAccessed = time.Now()

	manager.mutex.Lock()
	stored := *manager.sessions[id]
	manager.mutex.Unlock()
	if stored.ID != id || !stored.LastAccessed.Equal(stale) {
		t.Fatalf("stored session changed by PeekSession caller: %+v", stored)
	}
	if manager.PeekSession("missing-session") != nil {
		t.Fatal("PeekSession returned a session for unknown ID")
	}
}

func TestSessionLimitRejectsNewSessionsButReusesExisting(t *testing.T) {
	manager := NewManager()
	manager.maxSessions = 2
	first, err := manager.CreateSession()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateSession(); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateSession(); !errors.Is(err, ErrSessionLimit) {
		t.Fatalf("third CreateSession error = %v, want ErrSessionLimit", err)
	}

	reuseRequest := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	reuseRequest.AddCookie(&http.Cookie{Name: "session_id", Value: first})
	reused, cookie, err := manager.GetOrCreateSession(reuseRequest)
	if err != nil {
		t.Fatalf("GetOrCreateSession with existing cookie at limit error = %v", err)
	}
	if reused.ID != first || cookie.Value != first {
		t.Fatalf("reused session = %q, cookie = %q, want %q", reused.ID, cookie.Value, first)
	}

	staleRequest := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	staleRequest.AddCookie(&http.Cookie{Name: "session_id", Value: "expired-session"})
	if _, _, err := manager.GetOrCreateSession(staleRequest); !errors.Is(err, ErrSessionLimit) {
		t.Fatalf("GetOrCreateSession with stale cookie at limit error = %v, want ErrSessionLimit", err)
	}
	if _, _, err := manager.GetOrCreateSession(httptest.NewRequest(http.MethodGet, "http://example.test/", nil)); !errors.Is(err, ErrSessionLimit) {
		t.Fatalf("GetOrCreateSession without cookie at limit error = %v, want ErrSessionLimit", err)
	}

	manager.mutex.Lock()
	count := len(manager.sessions)
	manager.mutex.Unlock()
	if count != 2 {
		t.Fatalf("session count after rejected creates = %d, want 2", count)
	}

	manager.Cleanup(time.Now().Add(48*time.Hour), time.Hour)
	if _, err := manager.CreateSession(); err != nil {
		t.Fatalf("CreateSession after cleanup failed: %v", err)
	}
}
