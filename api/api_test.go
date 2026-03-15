package api

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"launcher/secrets"
	"launcher/store"
)

func TestTokenAuthRejectsNoHeader(t *testing.T) {
	e := echo.New()
	mw := tokenAuth("secret")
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
	mw := tokenAuth("secret")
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
	mw := tokenAuth("secret")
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

func TestLogsHandler(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	// Insert some test data
	actionID, _ := s.InsertAction("containers.run", "alpine", "127.0.0.1")
	s.InsertLog(actionID, "ctr-111", "alpine:latest", "[echo hi]")
	s.InsertLog(actionID, "ctr-222", "alpine:latest", "[echo bye]")

	handler := logs(s)

	// Default limit
	req := httptest.NewRequest(http.MethodGet, "/logs", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	if err := handler(c); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result []store.ContainerLog
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(result))
	}
	// Newest first
	if result[0].ContainerID != "ctr-222" {
		t.Errorf("expected ctr-222 first, got %s", result[0].ContainerID)
	}
}

func TestLogsHandlerWithLimit(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	actionID, _ := s.InsertAction("containers.run", "alpine", "127.0.0.1")
	s.InsertLog(actionID, "ctr-1", "alpine:latest", "cmd1")
	s.InsertLog(actionID, "ctr-2", "alpine:latest", "cmd2")
	s.InsertLog(actionID, "ctr-3", "alpine:latest", "cmd3")

	handler := logs(s)

	req := httptest.NewRequest(http.MethodGet, "/logs?limit=2", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)

	var result []store.ContainerLog
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result) != 2 {
		t.Errorf("expected 2 logs with limit=2, got %d", len(result))
	}
}

func TestActionsHandler(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.InsertAction("images.pull", "alpine:latest", "10.0.0.1")
	s.InsertAction("containers.run", "alpine:latest", "10.0.0.2")

	handler := actions(s)

	req := httptest.NewRequest(http.MethodGet, "/actions", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	if err := handler(c); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result []store.Action
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(result))
	}
	// Newest first
	if result[0].Action != "containers.run" {
		t.Errorf("expected containers.run first, got %s", result[0].Action)
	}
	if result[1].IP != "10.0.0.1" {
		t.Errorf("expected IP 10.0.0.1, got %s", result[1].IP)
	}
}

func TestActionsHandlerWithLimit(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.InsertAction("a1", "", "1.1.1.1")
	s.InsertAction("a2", "", "1.1.1.1")
	s.InsertAction("a3", "", "1.1.1.1")

	handler := actions(s)

	req := httptest.NewRequest(http.MethodGet, "/actions?limit=1", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)

	var result []store.Action
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result) != 1 {
		t.Errorf("expected 1 action with limit=1, got %d", len(result))
	}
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

func TestSetRegistryAuthMissingHost(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	handler := setRegistryAuth(nil, sec, s)

	body := strings.NewReader(`{"username":"user","password":"pass"}`)
	req := httptest.NewRequest(http.MethodPut, "/registries", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing host, got %d", rec.Code)
	}
}

func TestSetRegistryAuthMissingCredentials(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	handler := setRegistryAuth(nil, sec, s)

	// Has host but no credentials at all
	body := strings.NewReader(`{"host":"ghcr.io"}`)
	req := httptest.NewRequest(http.MethodPut, "/registries", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing credentials, got %d", rec.Code)
	}

	// Has host and username but no password
	body = strings.NewReader(`{"host":"ghcr.io","username":"user"}`)
	req = httptest.NewRequest(http.MethodPut, "/registries", body)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for username without password, got %d", rec.Code)
	}
}

func TestDeleteRegistryAuth(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	sec.Put("registry:ghcr.io", `{"host":"ghcr.io","username":"u","password":"p"}`)

	handler := deleteRegistryAuth(sec, s)

	body := strings.NewReader(`{"host":"ghcr.io"}`)
	req := httptest.NewRequest(http.MethodDelete, "/registries", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	_, err := sec.Get("registry:ghcr.io")
	if err == nil {
		t.Error("expected credential to be deleted")
	}
}

func TestDeleteRegistryAuthMissingHost(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	handler := deleteRegistryAuth(sec, s)

	body := strings.NewReader(`{}`)
	req := httptest.NewRequest(http.MethodDelete, "/registries", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing host, got %d", rec.Code)
	}
}

func TestListRegistries(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	sec.Put("registry:ghcr.io", `{"host":"ghcr.io","username":"u","password":"p"}`)
	sec.Put("registry:docker.io", `{"host":"docker.io","username":"u","password":"p"}`)
	sec.Put("other:unrelated", "data") // should be filtered out

	handler := listRegistries(sec, s)

	req := httptest.NewRequest(http.MethodGet, "/registries", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result struct {
		Registries []string `json:"registries"`
	}
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Registries) != 2 {
		t.Fatalf("expected 2 registries, got %d", len(result.Registries))
	}
}
