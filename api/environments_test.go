package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"launcher/store"
)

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

func TestCreateEnvironmentInvalidName(t *testing.T) {
	s := tempStore(t)
	e := echo.New()

	handler := createEnvironment(s)

	for _, name := range []string{"", "has spaces", "special!char", ".dotstart", "-dashstart"} {
		body := strings.NewReader(`{"name":"` + name + `"}`)
		req := httptest.NewRequest(http.MethodPost, "/environments", body)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler(c)
		if rec.Code == http.StatusCreated {
			t.Errorf("expected rejection for name %q, got 201", name)
		}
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
