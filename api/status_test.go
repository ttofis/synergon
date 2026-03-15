package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"launcher/store"
)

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

func TestLogsHandlerWithBefore(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	actionID, _ := s.InsertAction("containers.run", "alpine", "127.0.0.1", "global")
	s.InsertLog(actionID, "ctr-1", "", "alpine:latest", "cmd1", "global")
	s.InsertLog(actionID, "ctr-2", "", "alpine:latest", "cmd2", "global")
	s.InsertLog(actionID, "ctr-3", "", "alpine:latest", "cmd3", "global")

	handler := logs(s)

	// Get all to find a cursor
	req := httptest.NewRequest(http.MethodGet, "/logs", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	handler(c)

	var all []store.ContainerLog
	json.Unmarshal(rec.Body.Bytes(), &all)
	// all[0]=ctr-3, all[1]=ctr-2, all[2]=ctr-1
	before := all[1].ID // ctr-2's ID

	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/logs?before=%d", before), nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	handler(c)

	var page []store.ContainerLog
	json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page) != 1 {
		t.Errorf("expected 1 log before cursor, got %d", len(page))
	}
}

func TestActionsHandlerWithBefore(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	s.InsertAction("a1", "", "1.1.1.1", "global")
	s.InsertAction("a2", "", "1.1.1.1", "global")
	s.InsertAction("a3", "", "1.1.1.1", "global")

	handler := actions(s)

	req := httptest.NewRequest(http.MethodGet, "/actions", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	handler(c)

	var all []store.Action
	json.Unmarshal(rec.Body.Bytes(), &all)
	before := all[1].ID

	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/actions?before=%d", before), nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	handler(c)

	var page []store.Action
	json.Unmarshal(rec.Body.Bytes(), &page)
	if len(page) != 1 {
		t.Errorf("expected 1 action before cursor, got %d", len(page))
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
