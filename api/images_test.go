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

	// Environment param is ignored — all images returned
	req = httptest.NewRequest(http.MethodGet, "/images?environment=staging", nil)
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)

	handler(c)

	json.Unmarshal(rec.Body.Bytes(), &result)
	if len(result.Images) != 2 {
		t.Errorf("expected 2 images (no env filtering), got %d", len(result.Images))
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
