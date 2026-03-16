package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/urfave/cli/v2"
)

// normalizeHost ensures the host has a scheme. Uses http for localhost/127.0.0.1,
// https for everything else.
func normalizeHost(host string) string {
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		return host
	}
	// Strip any trailing slashes for hostname check.
	bare := strings.TrimRight(host, "/")
	hostPart := bare
	if i := strings.Index(bare, ":"); i != -1 {
		hostPart = bare[:i]
	}
	if hostPart == "localhost" || hostPart == "127.0.0.1" {
		return "http://" + host
	}
	return "https://" + host
}

type Client struct {
	Host  string
	Token string
	HTTP  *http.Client
}

func clientFromCtx(c *cli.Context) *Client {
	cfg := loadConfig()
	host := c.String("host")
	if host == "" {
		host = cfg.Host
	}
	token := c.String("token")
	if token == "" {
		token = cfg.Token
	}
	host = strings.TrimRight(host, "/")
	host = normalizeHost(host)
	return &Client{Host: host, Token: token, HTTP: &http.Client{}}
}

func (cl *Client) do(method, path string, body any) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}

	u := cl.Host + path
	req, err := http.NewRequest(method, u, bodyReader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cl.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cl.Token)
	}

	resp, err := cl.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &errBody) == nil && errBody.Error != "" {
			return nil, fmt.Errorf("%s", errBody.Error)
		}
		return nil, fmt.Errorf("request failed")
	}
	return data, nil
}

// doWithStatus is like do but also returns the HTTP status code.
func (cl *Client) doWithStatus(method, path string, body any) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		bodyReader = bytes.NewReader(data)
	}

	u := cl.Host + path
	req, err := http.NewRequest(method, u, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cl.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cl.Token)
	}

	resp, err := cl.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	if resp.StatusCode >= 400 {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &errBody) == nil && errBody.Error != "" {
			return nil, resp.StatusCode, fmt.Errorf("%s", errBody.Error)
		}
		return nil, resp.StatusCode, fmt.Errorf("request failed")
	}
	return data, resp.StatusCode, nil
}

// query builds a path with optional query parameters, skipping empty values.
func query(path string, params ...string) string {
	q := url.Values{}
	for i := 0; i+1 < len(params); i += 2 {
		if params[i+1] != "" {
			q.Set(params[i], params[i+1])
		}
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

// --- Health ---

func (cl *Client) Healthz() ([]byte, error) {
	return cl.do("GET", "/healthz", nil)
}

// --- Status ---

func (cl *Client) Status() ([]byte, error) {
	return cl.do("GET", "/status", nil)
}

// --- Containers ---

type RunContainerRequest struct {
	Image       string   `json:"image"`
	Command     []string `json:"command,omitempty"`
	Name        string   `json:"name,omitempty"`
	Environment string   `json:"environment,omitempty"`
	TimeoutSec  int      `json:"timeout_sec,omitempty"`
	MemoryMB    int64    `json:"memory_mb"`
	CPUs        int64    `json:"cpus"`
	Pool        string   `json:"pool,omitempty"`
	Queue       bool     `json:"queue,omitempty"`
	Force       bool     `json:"force,omitempty"`
}

func (cl *Client) ListContainers(environment string) ([]byte, error) {
	return cl.do("GET", query("/containers", "environment", environment), nil)
}

func (cl *Client) RunContainer(req RunContainerRequest) ([]byte, int, error) {
	return cl.doWithStatus("POST", "/containers/run", req)
}

func (cl *Client) RemoveContainer(id string) ([]byte, error) {
	return cl.do("DELETE", "/containers/"+url.PathEscape(id), nil)
}

func (cl *Client) RemoveAllContainers(environment string) ([]byte, error) {
	return cl.do("DELETE", query("/containers", "environment", environment), nil)
}

// --- Images ---

type ImageRequest struct {
	Image string `json:"image"`
}

func (cl *Client) ListImages() ([]byte, error) {
	return cl.do("GET", "/images", nil)
}

func (cl *Client) PullImage(image string) ([]byte, error) {
	return cl.do("POST", "/images/pull", ImageRequest{Image: image})
}

func (cl *Client) RevertImage(image string) ([]byte, error) {
	return cl.do("POST", "/images/revert", ImageRequest{Image: image})
}

func (cl *Client) ListImageTags(image string) ([]byte, error) {
	return cl.do("GET", query("/images/tags", "image", image), nil)
}

// --- Image Polls ---

type ImagePollRequest struct {
	Image       string `json:"image"`
	IntervalSec int    `json:"interval_sec,omitempty"`
}

func (cl *Client) ListImagePolls() ([]byte, error) {
	return cl.do("GET", "/images/polls", nil)
}

func (cl *Client) CreateImagePoll(image string, intervalSec int) ([]byte, error) {
	return cl.do("POST", "/images/polls", ImagePollRequest{Image: image, IntervalSec: intervalSec})
}

func (cl *Client) UpdateImagePoll(image string, intervalSec int) ([]byte, error) {
	return cl.do("PUT", "/images/polls", ImagePollRequest{Image: image, IntervalSec: intervalSec})
}

func (cl *Client) DeleteImagePoll(image string) ([]byte, error) {
	return cl.do("DELETE", "/images/polls", ImageRequest{Image: image})
}

// --- Registries ---

type RegistryAddRequest struct {
	Host          string `json:"host"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password,omitempty"`
	IdentityToken string `json:"identity_token,omitempty"`
	RegistryToken string `json:"registry_token,omitempty"`
}

func (cl *Client) ListRegistries() ([]byte, error) {
	return cl.do("GET", "/registries", nil)
}

func (cl *Client) AddRegistry(req RegistryAddRequest) ([]byte, error) {
	return cl.do("PUT", "/registries", req)
}

func (cl *Client) RemoveRegistry(host string) ([]byte, error) {
	return cl.do("DELETE", "/registries", map[string]string{"host": host})
}

// --- Environments ---

func (cl *Client) ListEnvironments() ([]byte, error) {
	return cl.do("GET", "/environments", nil)
}

func (cl *Client) CreateEnvironment(name string) ([]byte, error) {
	return cl.do("POST", "/environments", map[string]string{"name": name})
}

func (cl *Client) RemoveEnvironment(name string) ([]byte, error) {
	return cl.do("DELETE", "/environments/"+url.PathEscape(name), nil)
}

// --- Secrets ---

func (cl *Client) ListSecrets(environment string) ([]byte, error) {
	return cl.do("GET", "/environments/"+url.PathEscape(environment)+"/secrets", nil)
}

func (cl *Client) SetSecret(environment, key, value string) ([]byte, error) {
	return cl.do("PUT", "/environments/"+url.PathEscape(environment)+"/secrets", map[string]string{"key": key, "value": value})
}

func (cl *Client) RemoveSecret(environment, key string) ([]byte, error) {
	return cl.do("DELETE", "/environments/"+url.PathEscape(environment)+"/secrets", map[string]string{"key": key})
}

// --- Queue ---

func (cl *Client) ListQueue(environment string) ([]byte, error) {
	return cl.do("GET", query("/queue", "environment", environment), nil)
}

func (cl *Client) DeleteQueueItem(id string) ([]byte, error) {
	return cl.do("DELETE", "/queue/"+url.PathEscape(id), nil)
}

func (cl *Client) ClearQueue(environment string) ([]byte, error) {
	return cl.do("DELETE", query("/queue", "environment", environment), nil)
}

// --- Dead Letters ---

func (cl *Client) ListDeadLetters(environment string) ([]byte, error) {
	return cl.do("GET", query("/dead-letters", "environment", environment), nil)
}

func (cl *Client) DeleteDeadLetter(id string) ([]byte, error) {
	return cl.do("DELETE", "/dead-letters/"+url.PathEscape(id), nil)
}

func (cl *Client) ClearDeadLetters(environment string) ([]byte, error) {
	return cl.do("DELETE", query("/dead-letters", "environment", environment), nil)
}

// --- Crons ---

type CronCreateRequest struct {
	Name        string   `json:"name"`
	Schedule    string   `json:"schedule,omitempty"`
	Interval    string   `json:"interval,omitempty"`
	Image       string   `json:"image"`
	Command     []string `json:"command,omitempty"`
	Environment string   `json:"environment,omitempty"`
	TimeoutSec  int      `json:"timeout_sec,omitempty"`
	MemoryMB    int64    `json:"memory_mb"`
	CPUs        int64    `json:"cpus"`
	Pool        string   `json:"pool,omitempty"`
	Force       bool     `json:"force,omitempty"`
}

func (cl *Client) ListCrons() ([]byte, error) {
	return cl.do("GET", "/crons", nil)
}

func (cl *Client) CreateCron(req CronCreateRequest) ([]byte, error) {
	return cl.do("POST", "/crons", req)
}

func (cl *Client) DeleteCron(name string) ([]byte, error) {
	return cl.do("DELETE", "/crons/"+url.PathEscape(name), nil)
}

func (cl *Client) SetCronNext(name, timeStr string) ([]byte, error) {
	return cl.do("PUT", "/crons/"+url.PathEscape(name)+"/next", map[string]string{"time": timeStr})
}

// --- Logs & Actions ---

func (cl *Client) Logs(limit int, environment string, before int64) ([]byte, error) {
	var beforeStr string
	if before > 0 {
		beforeStr = strconv.FormatInt(before, 10)
	}
	return cl.do("GET", query("/logs", "limit", strconv.Itoa(limit), "environment", environment, "before", beforeStr), nil)
}

func (cl *Client) LogOutput(id int) ([]byte, error) {
	return cl.do("GET", "/logs/"+strconv.Itoa(id)+"/output", nil)
}

func (cl *Client) Actions(limit int, environment string, before int64) ([]byte, error) {
	var beforeStr string
	if before > 0 {
		beforeStr = strconv.FormatInt(before, 10)
	}
	return cl.do("GET", query("/actions", "limit", strconv.Itoa(limit), "environment", environment, "before", beforeStr), nil)
}
