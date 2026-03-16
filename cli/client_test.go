package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testServer(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &Client{Host: srv.URL, Token: "testtoken", HTTP: srv.Client()}
}

func TestClient_Healthz(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/healthz")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	data, err := cl.Healthz()
	if err != nil {
		t.Fatalf("Healthz: %v", err)
	}
	var result map[string]string
	json.Unmarshal(data, &result)
	if result["status"] != "ok" {
		t.Errorf("got status=%q, want ok", result["status"])
	}
}

func TestClient_Status(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/status")
		json.NewEncoder(w).Encode(map[string]int{"running": 3})
	})

	data, err := cl.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	var result map[string]int
	json.Unmarshal(data, &result)
	if result["running"] != 3 {
		t.Errorf("got running=%d, want 3", result["running"])
	}
}

func TestClient_ListContainers(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/containers")
		if r.URL.Query().Get("environment") != "staging" {
			t.Errorf("expected environment=staging, got %q", r.URL.Query().Get("environment"))
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.ListContainers("staging")
	if err != nil {
		t.Fatalf("ListContainers: %v", err)
	}
}

func TestClient_RunContainer(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/containers/run")
		var body RunContainerRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Image != "alpine" {
			t.Errorf("got image=%q, want alpine", body.Image)
		}
		if body.MemoryMB != 512 {
			t.Errorf("got memory=%d, want 512", body.MemoryMB)
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"container_id":"abc123","log_id":1}`))
	})

	data, status, err := cl.RunContainer(RunContainerRequest{
		Image:    "alpine",
		MemoryMB: 512,
		CPUs:     1,
	})
	if err != nil {
		t.Fatalf("RunContainer: %v", err)
	}
	if status != 201 {
		t.Errorf("got status=%d, want 201", status)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if result["container_id"] != "abc123" {
		t.Errorf("got container_id=%v", result["container_id"])
	}
}

func TestClient_RunContainerWithName(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/containers/run")
		var body RunContainerRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Name != "my-worker" {
			t.Errorf("got name=%q, want my-worker", body.Name)
		}
		if body.Image != "alpine" {
			t.Errorf("got image=%q, want alpine", body.Image)
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"container_id":"abc123","log_id":1}`))
	})

	data, _, err := cl.RunContainer(RunContainerRequest{
		Image:    "alpine",
		Name:     "my-worker",
		MemoryMB: 512,
		CPUs:     1,
	})
	if err != nil {
		t.Fatalf("RunContainer with name: %v", err)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if result["container_id"] != "abc123" {
		t.Errorf("got container_id=%v", result["container_id"])
	}
}

func TestClient_RunContainerWithPool(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/containers/run")
		var body RunContainerRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Pool != "shared" {
			t.Errorf("got pool=%q, want shared", body.Pool)
		}
		if body.Image != "alpine" {
			t.Errorf("got image=%q, want alpine", body.Image)
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"container_id":"abc123","log_id":1}`))
	})

	data, _, err := cl.RunContainer(RunContainerRequest{
		Image:    "alpine",
		MemoryMB: 512,
		CPUs:     1,
		Pool:     "shared",
	})
	if err != nil {
		t.Fatalf("RunContainer with pool: %v", err)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if result["container_id"] != "abc123" {
		t.Errorf("got container_id=%v", result["container_id"])
	}
}

func TestClient_RemoveContainer(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "DELETE", "/containers/abc123")
		w.Write([]byte(`{"status":"stopped"}`))
	})

	_, err := cl.RemoveContainer("abc123")
	if err != nil {
		t.Fatalf("RemoveContainer: %v", err)
	}
}

func TestClient_ListImages(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/images")
		w.Write([]byte(`{"images":[{"image":"alpine:latest"}]}`))
	})

	data, err := cl.ListImages()
	if err != nil {
		t.Fatalf("ListImages: %v", err)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	images := result["images"].([]any)
	if len(images) != 1 {
		t.Errorf("expected 1 image, got %d", len(images))
	}
}

func TestClient_PullImage(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/images/pull")
		var body ImageRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Image != "alpine:latest" {
			t.Errorf("got image=%q", body.Image)
		}
		w.Write([]byte(`{"status":"pulled"}`))
	})

	_, err := cl.PullImage("alpine:latest")
	if err != nil {
		t.Fatalf("PullImage: %v", err)
	}
}

func TestClient_ListImageTags(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/images/tags")
		if r.URL.Query().Get("image") != "alpine" {
			t.Errorf("expected image=alpine")
		}
		w.Write([]byte(`{"tags":["latest","3.19"]}`))
	})

	_, err := cl.ListImageTags("alpine")
	if err != nil {
		t.Fatalf("ListImageTags: %v", err)
	}
}

func TestClient_CreateImagePoll(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/images/polls")
		var body ImagePollRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.IntervalSec != 300 {
			t.Errorf("got interval=%d, want 300", body.IntervalSec)
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"status":"created"}`))
	})

	_, err := cl.CreateImagePoll("alpine", 300)
	if err != nil {
		t.Fatalf("CreateImagePoll: %v", err)
	}
}

func TestClient_AddRegistry(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "PUT", "/registries")
		var body RegistryAddRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Host != "ghcr.io" {
			t.Errorf("got host=%q", body.Host)
		}
		if body.Username != "user" {
			t.Errorf("got username=%q", body.Username)
		}
		w.Write([]byte(`{"status":"saved"}`))
	})

	_, err := cl.AddRegistry(RegistryAddRequest{Host: "ghcr.io", Username: "user", Password: "pass"})
	if err != nil {
		t.Fatalf("AddRegistry: %v", err)
	}
}

func TestClient_Environments(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			assertRequest(t, r, "GET", "/environments")
		case "POST":
			assertRequest(t, r, "POST", "/environments")
		case "DELETE":
			assertRequest(t, r, "DELETE", "/environments/staging")
		}
		w.Write([]byte(`{"status":"ok"}`))
	})

	if _, err := cl.ListEnvironments(); err != nil {
		t.Fatalf("ListEnvironments: %v", err)
	}
	if _, err := cl.CreateEnvironment("staging"); err != nil {
		t.Fatalf("CreateEnvironment: %v", err)
	}
	if _, err := cl.RemoveEnvironment("staging"); err != nil {
		t.Fatalf("RemoveEnvironment: %v", err)
	}
}

func TestClient_Secrets(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"ok"}`))
	})

	if _, err := cl.ListSecrets("prod"); err != nil {
		t.Fatalf("ListSecrets: %v", err)
	}
	if _, err := cl.SetSecret("prod", "DB_HOST", "localhost"); err != nil {
		t.Fatalf("SetSecret: %v", err)
	}
	if _, err := cl.RemoveSecret("prod", "DB_HOST"); err != nil {
		t.Fatalf("RemoveSecret: %v", err)
	}
}

func TestClient_Logs(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/logs")
		if r.URL.Query().Get("limit") != "10" {
			t.Errorf("expected limit=10, got %q", r.URL.Query().Get("limit"))
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.Logs(10, "", 0)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
}

func TestClient_LogsWithBefore(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/logs")
		if r.URL.Query().Get("before") != "42" {
			t.Errorf("expected before=42, got %q", r.URL.Query().Get("before"))
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.Logs(50, "", 42)
	if err != nil {
		t.Fatalf("Logs with before: %v", err)
	}
}

func TestClient_LogOutput(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/logs/42/output")
		w.Write([]byte(`{"id":42,"container_id":"abc","stdout":"hello","stderr":"world"}`))
	})

	data, err := cl.LogOutput(42)
	if err != nil {
		t.Fatalf("LogOutput: %v", err)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if result["stdout"] != "hello" {
		t.Errorf("got stdout=%v, want hello", result["stdout"])
	}
}

func TestClient_Actions(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/actions")
		if r.URL.Query().Get("environment") != "prod" {
			t.Errorf("expected environment=prod")
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.Actions(50, "prod", 0)
	if err != nil {
		t.Fatalf("Actions: %v", err)
	}
}

func TestClient_ActionsWithBefore(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/actions")
		if r.URL.Query().Get("before") != "99" {
			t.Errorf("expected before=99, got %q", r.URL.Query().Get("before"))
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.Actions(50, "", 99)
	if err != nil {
		t.Fatalf("Actions with before: %v", err)
	}
}

func TestClient_RunContainerWithForce(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/containers/run")
		var body RunContainerRequest
		json.NewDecoder(r.Body).Decode(&body)
		if !body.Force {
			t.Errorf("expected force=true")
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"container_id":"abc123","log_id":1}`))
	})

	data, status, err := cl.RunContainer(RunContainerRequest{
		Image:    "alpine",
		MemoryMB: 512,
		CPUs:     1,
		Force:    true,
	})
	if err != nil {
		t.Fatalf("RunContainer with force: %v", err)
	}
	if status != 201 {
		t.Errorf("got status=%d, want 201", status)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if result["container_id"] != "abc123" {
		t.Errorf("got container_id=%v", result["container_id"])
	}
}

func TestClient_RunContainerWithQueue(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/containers/run")
		var body RunContainerRequest
		json.NewDecoder(r.Body).Decode(&body)
		if !body.Queue {
			t.Errorf("expected queue=true")
		}
		if body.Image != "alpine" {
			t.Errorf("got image=%q, want alpine", body.Image)
		}
		w.WriteHeader(202)
		w.Write([]byte(`{"queue_id":1,"status":"queued"}`))
	})

	data, status, err := cl.RunContainer(RunContainerRequest{
		Image:    "alpine",
		MemoryMB: 512,
		CPUs:     1,
		Queue:    true,
	})
	if err != nil {
		t.Fatalf("RunContainer with queue: %v", err)
	}
	if status != 202 {
		t.Errorf("got status=%d, want 202", status)
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if result["status"] != "queued" {
		t.Errorf("got status=%v, want queued", result["status"])
	}
}

func TestClient_ListQueue(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/queue")
		if r.URL.Query().Get("environment") != "staging" {
			t.Errorf("expected environment=staging, got %q", r.URL.Query().Get("environment"))
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.ListQueue("staging")
	if err != nil {
		t.Fatalf("ListQueue: %v", err)
	}
}

func TestClient_DeleteQueueItem(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "DELETE", "/queue/42")
		w.Write([]byte(`{"status":"deleted","queue_id":42}`))
	})

	_, err := cl.DeleteQueueItem("42")
	if err != nil {
		t.Fatalf("DeleteQueueItem: %v", err)
	}
}

func TestClient_ClearQueue(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "DELETE", "/queue")
		w.Write([]byte(`{"status":"cleared","count":3}`))
	})

	_, err := cl.ClearQueue("")
	if err != nil {
		t.Fatalf("ClearQueue: %v", err)
	}
}

func TestClient_ErrorResponse(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"message":"unauthorized"}`))
	})

	_, err := cl.Status()
	if err == nil {
		t.Fatal("expected error for 401")
	}
}

func TestClient_AuthHeader(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer testtoken" {
			t.Errorf("got auth=%q", r.Header.Get("Authorization"))
		}
		w.Write([]byte(`{}`))
	})

	cl.Status()
}

func TestQuery(t *testing.T) {
	tests := []struct {
		path   string
		params []string
		want   string
	}{
		{"/containers", nil, "/containers"},
		{"/containers", []string{"environment", ""}, "/containers"},
		{"/containers", []string{"environment", "prod"}, "/containers?environment=prod"},
		{"/logs", []string{"limit", "10", "environment", "staging"}, "/logs?environment=staging&limit=10"},
	}
	for _, tt := range tests {
		got := query(tt.path, tt.params...)
		if got != tt.want {
			t.Errorf("query(%q, %v) = %q, want %q", tt.path, tt.params, got, tt.want)
		}
	}
}

func TestNormalizeHost(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"http://localhost:8080", "http://localhost:8080"},
		{"https://myserver:8080", "https://myserver:8080"},
		{"localhost:8080", "http://localhost:8080"},
		{"127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"myserver:8080", "https://myserver:8080"},
		{"myserver.example.com:443", "https://myserver.example.com:443"},
		{"myserver.example.com", "https://myserver.example.com"},
	}
	for _, tt := range tests {
		got := normalizeHost(tt.input)
		if got != tt.want {
			t.Errorf("normalizeHost(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestClient_ListCrons(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/crons")
		w.Write([]byte(`[]`))
	})

	_, err := cl.ListCrons()
	if err != nil {
		t.Fatalf("ListCrons: %v", err)
	}
}

func TestClient_CreateCron(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "POST", "/crons")
		var body CronCreateRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Name != "my-cron" {
			t.Errorf("got name=%q, want my-cron", body.Name)
		}
		if body.Image != "alpine" {
			t.Errorf("got image=%q, want alpine", body.Image)
		}
		if body.Interval != "5m" {
			t.Errorf("got interval=%q, want 5m", body.Interval)
		}
		if body.MemoryMB != 256 {
			t.Errorf("got memory=%d, want 256", body.MemoryMB)
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"name":"my-cron","next_run_at":"2026-03-16T15:00:00Z"}`))
	})

	data, err := cl.CreateCron(CronCreateRequest{
		Name:     "my-cron",
		Interval: "5m",
		Image:    "alpine",
		MemoryMB: 256,
		CPUs:     1,
	})
	if err != nil {
		t.Fatalf("CreateCron: %v", err)
	}
	var result map[string]string
	json.Unmarshal(data, &result)
	if result["name"] != "my-cron" {
		t.Errorf("got name=%v", result["name"])
	}
}

func TestClient_DeleteCron(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "DELETE", "/crons/my-cron")
		w.Write([]byte(`{"status":"deleted","name":"my-cron"}`))
	})

	_, err := cl.DeleteCron("my-cron")
	if err != nil {
		t.Fatalf("DeleteCron: %v", err)
	}
}

func TestClient_SetCronNext(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "PUT", "/crons/my-cron/next")
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["time"] != "5m" {
			t.Errorf("got time=%q, want 5m", body["time"])
		}
		w.Write([]byte(`{"name":"my-cron","next_run_at":"2026-03-16T15:05:00Z"}`))
	})

	_, err := cl.SetCronNext("my-cron", "5m")
	if err != nil {
		t.Fatalf("SetCronNext: %v", err)
	}
}

func TestClient_ListDeadLetters(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "GET", "/dead-letters")
		if r.URL.Query().Get("environment") != "staging" {
			t.Errorf("expected environment=staging, got %q", r.URL.Query().Get("environment"))
		}
		w.Write([]byte(`[]`))
	})

	_, err := cl.ListDeadLetters("staging")
	if err != nil {
		t.Fatalf("ListDeadLetters: %v", err)
	}
}

func TestClient_DeleteDeadLetter(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "DELETE", "/dead-letters/7")
		w.Write([]byte(`{"status":"deleted","dead_letter_id":7}`))
	})

	_, err := cl.DeleteDeadLetter("7")
	if err != nil {
		t.Fatalf("DeleteDeadLetter: %v", err)
	}
}

func TestClient_ClearDeadLetters(t *testing.T) {
	cl := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertRequest(t, r, "DELETE", "/dead-letters")
		w.Write([]byte(`{"status":"cleared","count":2}`))
	})

	_, err := cl.ClearDeadLetters("")
	if err != nil {
		t.Fatalf("ClearDeadLetters: %v", err)
	}
}

func assertRequest(t *testing.T, r *http.Request, method, path string) {
	t.Helper()
	if r.Method != method {
		t.Errorf("expected method %s, got %s", method, r.Method)
	}
	if r.URL.Path != path {
		t.Errorf("expected path %s, got %s", path, r.URL.Path)
	}
}
