package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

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
