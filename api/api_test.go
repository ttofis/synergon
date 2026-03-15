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

// ---------------------------------------------------------------------------
// Logs handler
// ---------------------------------------------------------------------------

func TestLogsHandler(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	actionID, _ := s.InsertAction("containers.run", "alpine", "127.0.0.1", "global")
	s.InsertLog(actionID, "ctr-111", "", "alpine:latest", "[echo hi]", "global")
	s.InsertLog(actionID, "ctr-222", "", "alpine:latest", "[echo bye]", "global")

	handler := logs(s)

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
	if result[0].ContainerID != "ctr-222" {
		t.Errorf("expected ctr-222 first, got %s", result[0].ContainerID)
	}
}

func TestLogsHandlerWithLimit(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	actionID, _ := s.InsertAction("containers.run", "alpine", "127.0.0.1", "global")
	s.InsertLog(actionID, "ctr-1", "", "alpine:latest", "cmd1", "global")
	s.InsertLog(actionID, "ctr-2", "", "alpine:latest", "cmd2", "global")
	s.InsertLog(actionID, "ctr-3", "", "alpine:latest", "cmd3", "global")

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

func TestLogsHandlerEnvironmentFilter(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")
	e := echo.New()

	a, _ := s.InsertAction("containers.run", "", "127.0.0.1", "global")
	s.InsertLog(a, "g1", "", "img", "cmd", "global")
	s.InsertLog(a, "s1", "", "img", "cmd", "staging")

	handler := logs(s)

	// Filter to staging
	req := httptest.NewRequest(http.MethodGet, "/logs?environment=staging", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	handler(c)

	var result []store.ContainerLog
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result) != 1 {
		t.Errorf("expected 1 staging log, got %d", len(result))
	}
}

// ---------------------------------------------------------------------------
// Log output handler
// ---------------------------------------------------------------------------

func TestLogOutputHandler(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	actionID, _ := s.InsertAction("containers.run", "alpine", "127.0.0.1", "global")
	id, _ := s.InsertLog(actionID, "ctr-111", "", "alpine:latest", "[echo hi]", "global")
	s.SaveContainerOutput(id, "hello stdout", "hello stderr")

	handler := logOutput(s)

	req := httptest.NewRequest(http.MethodGet, "/logs/1/output", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("1")

	if err := handler(c); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result store.ContainerOutput
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.Stdout != "hello stdout" {
		t.Errorf("expected 'hello stdout', got %q", result.Stdout)
	}
	if result.Stderr != "hello stderr" {
		t.Errorf("expected 'hello stderr', got %q", result.Stderr)
	}
}

func TestLogOutputHandlerNotFound(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := logOutput(s)

	req := httptest.NewRequest(http.MethodGet, "/logs/9999/output", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("9999")

	handler(c)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}

func TestLogOutputHandlerInvalidID(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := logOutput(s)

	req := httptest.NewRequest(http.MethodGet, "/logs/abc/output", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("abc")

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Actions handler
// ---------------------------------------------------------------------------

func TestActionsHandler(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.InsertAction("images.pull", "alpine:latest", "10.0.0.1", "global")
	s.InsertAction("containers.run", "alpine:latest", "10.0.0.2", "global")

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
	if result[0].Action != "containers.run" {
		t.Errorf("expected containers.run first, got %s", result[0].Action)
	}
}

func TestActionsHandlerWithLimit(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.InsertAction("a1", "", "1.1.1.1", "global")
	s.InsertAction("a2", "", "1.1.1.1", "global")
	s.InsertAction("a3", "", "1.1.1.1", "global")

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

// ---------------------------------------------------------------------------
// Registry auth
// ---------------------------------------------------------------------------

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

	body := strings.NewReader(`{"host":"ghcr.io"}`)
	req := httptest.NewRequest(http.MethodPut, "/registries", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing credentials, got %d", rec.Code)
	}
}

func TestDeleteRegistryAuth(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	sec.Put("internal-registries", "registry:ghcr.io", `{"host":"ghcr.io","username":"u","password":"p"}`)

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

	_, err := sec.Get("internal-registries", "registry:ghcr.io")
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

	sec.Put("internal-registries", "registry:ghcr.io", `{"host":"ghcr.io"}`)
	sec.Put("internal-registries", "registry:docker.io", `{"host":"docker.io"}`)
	sec.Put("global", "OTHER_SECRET", "data") // should not appear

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

// ---------------------------------------------------------------------------
// Environments
// ---------------------------------------------------------------------------

func TestCreateEnvironment(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := createEnvironment(s)

	body := strings.NewReader(`{"name":"staging"}`)
	req := httptest.NewRequest(http.MethodPost, "/environments", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	exists, _ := s.EnvironmentExists("staging")
	if !exists {
		t.Error("expected staging to exist")
	}
}

func TestCreateEnvironmentReservedName(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := createEnvironment(s)

	for _, name := range []string{"global", "internal-foo"} {
		body := strings.NewReader(`{"name":"` + name + `"}`)
		req := httptest.NewRequest(http.MethodPost, "/environments", body)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler(c)
		if rec.Code == http.StatusCreated {
			t.Errorf("expected error creating %q, got 201", name)
		}
	}
}

func TestListEnvironments(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")
	s.CreateEnvironment("prod")
	e := echo.New()

	handler := listEnvironments(s)

	req := httptest.NewRequest(http.MethodGet, "/environments", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)

	var result struct {
		Environments []store.Environment `json:"environments"`
	}
	json.Unmarshal(rec.Body.Bytes(), &result)
	// global + staging + prod (internal-registries hidden)
	if len(result.Environments) != 3 {
		t.Errorf("expected 3 environments, got %d", len(result.Environments))
	}
}

func TestDeleteEnvironment(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	s.CreateEnvironment("staging")
	sec.Put("staging", "KEY", "val")
	e := echo.New()

	handler := deleteEnvironment(s, sec)

	req := httptest.NewRequest(http.MethodDelete, "/environments/staging", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("staging")

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	exists, _ := s.EnvironmentExists("staging")
	if exists {
		t.Error("expected staging to be deleted")
	}

	// Secrets should also be cleaned up
	names, _ := sec.List("staging")
	if len(names) != 0 {
		t.Errorf("expected 0 secrets after env deletion, got %d", len(names))
	}
}

// ---------------------------------------------------------------------------
// Environment secrets (env vars)
// ---------------------------------------------------------------------------

func TestSetEnvVar(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	s.CreateEnvironment("staging")
	e := echo.New()

	handler := setEnvVar(sec, s)

	body := strings.NewReader(`{"key":"DB_HOST","value":"localhost"}`)
	req := httptest.NewRequest(http.MethodPut, "/environments/staging/secrets", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("staging")

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	val, err := sec.Get("staging", "DB_HOST")
	if err != nil {
		t.Fatalf("secret not stored: %v", err)
	}
	if val != "localhost" {
		t.Errorf("expected localhost, got %s", val)
	}
}

func TestSetEnvVarInternalForbidden(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	handler := setEnvVar(sec, s)

	body := strings.NewReader(`{"key":"K","value":"V"}`)
	req := httptest.NewRequest(http.MethodPut, "/environments/internal-registries/secrets", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("internal-registries")

	handler(c)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for internal env, got %d", rec.Code)
	}
}

func TestDeleteEnvVar(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	s.CreateEnvironment("staging")
	sec.Put("staging", "DB_HOST", "localhost")
	e := echo.New()

	handler := deleteEnvVar(sec, s)

	body := strings.NewReader(`{"key":"DB_HOST"}`)
	req := httptest.NewRequest(http.MethodDelete, "/environments/staging/secrets", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("staging")

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestListEnvVars(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	s.CreateEnvironment("staging")
	sec.Put("staging", "DB_HOST", "localhost")
	sec.Put("staging", "DB_PORT", "5432")
	e := echo.New()

	handler := listEnvVars(sec, s)

	req := httptest.NewRequest(http.MethodGet, "/environments/staging/secrets", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("staging")

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result struct {
		Environment string   `json:"environment"`
		Keys        []string `json:"keys"`
	}
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Keys) != 2 {
		t.Errorf("expected 2 keys, got %d", len(result.Keys))
	}
	if result.Environment != "staging" {
		t.Errorf("expected staging, got %s", result.Environment)
	}
}

func TestListEnvVarsInternalForbidden(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	handler := listEnvVars(sec, s)

	req := httptest.NewRequest(http.MethodGet, "/environments/internal-registries/secrets", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("internal-registries")

	handler(c)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// List images
// ---------------------------------------------------------------------------

func TestListImages(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")
	e := echo.New()

	s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)
	s.RecordImagePull("nginx:latest", "sha256:bbb", "staging", 7)

	handler := listImages(s)

	// List all
	req := httptest.NewRequest(http.MethodGet, "/images", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result struct {
		Images []store.ImageSummary `json:"images"`
	}
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Images) != 2 {
		t.Errorf("expected 2 images, got %d", len(result.Images))
	}

	// Filter by environment
	req = httptest.NewRequest(http.MethodGet, "/images?environment=staging", nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)

	handler(c)

	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Images) != 1 {
		t.Errorf("expected 1 staging image, got %d", len(result.Images))
	}
}

// ---------------------------------------------------------------------------
// Image polls
// ---------------------------------------------------------------------------

func TestCreateImagePoll(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	// Pull the image first so it's allowed
	s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)

	handler := createImagePoll(nil, s)

	body := strings.NewReader(`{"image":"alpine:latest","interval_sec":600}`)
	req := httptest.NewRequest(http.MethodPost, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	polls, _ := s.ListImagePolls("global")
	if len(polls) != 1 {
		t.Fatalf("expected 1 poll, got %d", len(polls))
	}
	if polls[0].IntervalSec != 600 {
		t.Errorf("expected interval 600, got %d", polls[0].IntervalSec)
	}
}

func TestCreateImagePollNotPulled(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := createImagePoll(nil, s)

	body := strings.NewReader(`{"image":"notpulled:latest","interval_sec":600}`)
	req := httptest.NewRequest(http.MethodPost, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusConflict {
		t.Errorf("expected 409 for unpulled image, got %d", rec.Code)
	}
}

func TestCreateImagePollMissingInterval(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)

	handler := createImagePoll(nil, s)

	body := strings.NewReader(`{"image":"alpine:latest"}`)
	req := httptest.NewRequest(http.MethodPost, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing interval, got %d", rec.Code)
	}
}

func TestListImagePolls(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")
	e := echo.New()

	s.CreateImagePoll("alpine:latest", "global", 600)
	s.CreateImagePoll("nginx:latest", "staging", 300)

	handler := listImagePolls(s)

	// List all
	req := httptest.NewRequest(http.MethodGet, "/images/polls", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result struct {
		Polls []store.ImagePollConfig `json:"polls"`
	}
	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Polls) != 2 {
		t.Errorf("expected 2 polls, got %d", len(result.Polls))
	}

	// Filter by environment
	req = httptest.NewRequest(http.MethodGet, "/images/polls?environment=staging", nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)

	handler(c)

	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Polls) != 1 {
		t.Errorf("expected 1 staging poll, got %d", len(result.Polls))
	}
}

func TestUpdateImagePoll(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.CreateImagePoll("alpine:latest", "global", 600)

	handler := updateImagePoll(s)

	body := strings.NewReader(`{"image":"alpine:latest","interval_sec":120}`)
	req := httptest.NewRequest(http.MethodPut, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	polls, _ := s.ListImagePolls("global")
	if polls[0].IntervalSec != 120 {
		t.Errorf("expected interval 120, got %d", polls[0].IntervalSec)
	}
}

func TestUpdateImagePollNotFound(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := updateImagePoll(s)

	body := strings.NewReader(`{"image":"nonexistent:latest","interval_sec":120}`)
	req := httptest.NewRequest(http.MethodPut, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}

func TestDeleteImagePoll(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.CreateImagePoll("alpine:latest", "global", 600)

	handler := deleteImagePoll(s)

	body := strings.NewReader(`{"image":"alpine:latest"}`)
	req := httptest.NewRequest(http.MethodDelete, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	polls, _ := s.ListImagePolls("global")
	if len(polls) != 0 {
		t.Errorf("expected 0 polls after delete, got %d", len(polls))
	}
}

func TestDeleteImagePollNotFound(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := deleteImagePoll(s)

	body := strings.NewReader(`{"image":"nonexistent:latest"}`)
	req := httptest.NewRequest(http.MethodDelete, "/images/polls", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler(c)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}

func TestListEnvVarsNotFound(t *testing.T) {
	s := tempStore(t)
	sec := tempSecrets(t, s)
	e := echo.New()

	handler := listEnvVars(sec, s)

	req := httptest.NewRequest(http.MethodGet, "/environments/nonexistent/secrets", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("name")
	c.SetParamValues("nonexistent")

	handler(c)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}
