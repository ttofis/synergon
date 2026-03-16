package api

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"ergon/secrets"
	"ergon/store"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func tempStore(t *testing.T) *store.Store {
	t.Helper()
	f, err := os.CreateTemp("", "api-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	s, err := store.New(f.Name())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func tempSecrets(t *testing.T, s *store.Store) *secrets.Engine {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sec, err := secrets.New(s.DB(), key)
	if err != nil {
		t.Fatal(err)
	}
	return sec
}

// ---------------------------------------------------------------------------
// Token auth
// ---------------------------------------------------------------------------

func TestTokenAuthRejectsNoHeader(t *testing.T) {
	e := echo.New()
	mw := tokenAuth("secret", newAuthTracker(context.Background(), 5, time.Minute, 5*time.Minute))
	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestTokenAuthRejectsBadToken(t *testing.T) {
	e := echo.New()
	mw := tokenAuth("secret", newAuthTracker(context.Background(), 5, time.Minute, 5*time.Minute))
	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestTokenAuthAcceptsValid(t *testing.T) {
	e := echo.New()
	mw := tokenAuth("secret", newAuthTracker(context.Background(), 5, time.Minute, 5*time.Minute))
	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Auth failure blocking
// ---------------------------------------------------------------------------

func TestAuthTrackerBlocksAfterThreshold(t *testing.T) {
	tracker := newAuthTracker(context.Background(), 3, time.Minute, 5*time.Minute)

	for i := range 3 {
		blocked := tracker.recordFailure("1.2.3.4")
		if i < 2 && blocked {
			t.Fatalf("should not be blocked after %d failures", i+1)
		}
	}

	if !tracker.isBlocked("1.2.3.4") {
		t.Error("expected IP to be blocked after 3 failures")
	}
	if tracker.isBlocked("5.6.7.8") {
		t.Error("unrelated IP should not be blocked")
	}
}

func TestAuthTrackerBlockExpires(t *testing.T) {
	tracker := newAuthTracker(context.Background(), 2, time.Minute, 1*time.Millisecond)

	tracker.recordFailure("1.2.3.4")
	tracker.recordFailure("1.2.3.4")

	if !tracker.isBlocked("1.2.3.4") {
		t.Fatal("expected IP to be blocked")
	}

	time.Sleep(5 * time.Millisecond)

	if tracker.isBlocked("1.2.3.4") {
		t.Error("expected block to have expired")
	}
}

func TestAuthBlockMiddlewareReturns429(t *testing.T) {
	tracker := newAuthTracker(context.Background(), 1, time.Minute, 5*time.Minute)
	tracker.recordFailure("192.0.2.1")

	e := echo.New()
	mw := authBlockMiddleware(tracker)
	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.0.2.1:12345"
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429, got %d", rec.Code)
	}
}

func TestTokenAuthRecordsFailure(t *testing.T) {
	tracker := newAuthTracker(context.Background(), 2, time.Minute, 5*time.Minute)
	e := echo.New()
	mw := tokenAuth("secret", tracker)
	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	// Two bad attempts
	for range 2 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer wrong")
		req.RemoteAddr = "10.0.0.1:9999"
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		handler(c)
	}

	if !tracker.isBlocked("10.0.0.1") {
		t.Error("expected IP to be blocked after 2 bad tokens")
	}
}
