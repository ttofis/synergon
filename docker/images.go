package docker

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/registry"
)

// RegistryCredentials holds auth info for a Docker registry.
type RegistryCredentials struct {
	Host          string `json:"host"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password,omitempty"`
	IdentityToken string `json:"identity_token,omitempty"`
	RegistryToken string `json:"registry_token,omitempty"`
}

// toAuthConfig converts credentials to the Docker SDK's AuthConfig.
func (r RegistryCredentials) toAuthConfig() registry.AuthConfig {
	return registry.AuthConfig{
		Username:      r.Username,
		Password:      r.Password,
		IdentityToken: r.IdentityToken,
		RegistryToken: r.RegistryToken,
		ServerAddress: r.Host,
	}
}

// TestRegistryAuth validates credentials against the registry.
func (m *Manager) TestRegistryAuth(ctx context.Context, creds RegistryCredentials) error {
	_, err := m.cli.RegistryLogin(ctx, creds.toAuthConfig())
	if err != nil {
		return fmt.Errorf("authentication failed for %s: %w", creds.Host, err)
	}
	return nil
}

// registryAuth returns the base64-encoded auth config for an image's registry,
// or empty string if no credentials are stored.
func (m *Manager) registryAuth(imageName string) string {
	if m.secrets == nil {
		return ""
	}
	ref, err := reference.ParseNormalizedNamed(imageName)
	if err != nil {
		return ""
	}
	host := reference.Domain(ref)
	raw, err := m.secrets.Get("internal-registries", "registry:"+host)
	if err != nil {
		return ""
	}
	var creds RegistryCredentials
	if json.Unmarshal([]byte(raw), &creds) != nil {
		return ""
	}
	creds.Host = host
	encoded, err := json.Marshal(creds.toAuthConfig())
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(encoded)
}

// PullImage pulls the latest version of an image and records it within an environment.
func (m *Manager) PullImage(ctx context.Context, imageName, environment string) (string, error) {
	if environment == "" {
		environment = "global"
	}
	reader, err := m.cli.ImagePull(ctx, imageName, image.PullOptions{
		RegistryAuth: m.registryAuth(imageName),
	})
	if err != nil {
		return "", err
	}
	defer reader.Close()
	if _, err = io.Copy(io.Discard, reader); err != nil {
		return "", err
	}

	inspect, err := m.cli.ImageInspect(ctx, imageName)
	if err != nil {
		return "", fmt.Errorf("inspecting pulled image: %w", err)
	}
	digest := inspect.ID

	if err := m.store.RecordImagePull(imageName, digest, environment, 7); err != nil {
		return "", fmt.Errorf("recording pull: %w", err)
	}

	return digest, nil
}

// RevertImage re-tags the previous version of an image as current within an environment.
func (m *Manager) RevertImage(ctx context.Context, imageName, environment string) (string, error) {
	if environment == "" {
		environment = "global"
	}
	prevDigest, err := m.store.PreviousPullDigest(imageName, environment)
	if err != nil {
		return "", err
	}

	if err := m.cli.ImageTag(ctx, prevDigest, imageName); err != nil {
		return "", fmt.Errorf("tagging image: %w", err)
	}

	if err := m.store.RecordImagePull(imageName, prevDigest, environment, 7); err != nil {
		return "", fmt.Errorf("recording revert: %w", err)
	}

	return prevDigest, nil
}

// ListImageTags returns locally available tags for a given image name.
func (m *Manager) ListImageTags(ctx context.Context, imageName string) ([]string, error) {
	f := filters.NewArgs()
	f.Add("reference", imageName)

	images, err := m.cli.ImageList(ctx, image.ListOptions{Filters: f})
	if err != nil {
		return nil, err
	}

	var tags []string
	for _, img := range images {
		tags = append(tags, img.RepoTags...)
	}
	return tags, nil
}

// CheckImageForUpdate pulls the latest version of an image and compares its
// digest to the most recent pull on record. If the digest has changed, it records
// the pull, logs the update, and returns the new digest. If unchanged, it returns
// empty string with changed=false.
func (m *Manager) CheckImageForUpdate(ctx context.Context, imageName, environment string) (string, bool, error) {
	if environment == "" {
		environment = "global"
	}

	// Get current digest before pulling
	currentPulls, err := m.store.ImagePullHistory(imageName, 1, environment)
	if err != nil {
		return "", false, fmt.Errorf("checking pull history: %w", err)
	}
	var currentDigest string
	if len(currentPulls) > 0 {
		currentDigest = currentPulls[0].Digest
	}

	// Pull latest
	reader, err := m.cli.ImagePull(ctx, imageName, image.PullOptions{
		RegistryAuth: m.registryAuth(imageName),
	})
	if err != nil {
		return "", false, fmt.Errorf("pulling image: %w", err)
	}
	defer reader.Close()
	if _, err = io.Copy(io.Discard, reader); err != nil {
		return "", false, fmt.Errorf("reading pull response: %w", err)
	}

	inspect, err := m.cli.ImageInspect(ctx, imageName)
	if err != nil {
		return "", false, fmt.Errorf("inspecting image: %w", err)
	}
	newDigest := inspect.ID

	if newDigest == currentDigest {
		return "", false, nil
	}

	// New version found
	if err := m.store.RecordImagePull(imageName, newDigest, environment, 7); err != nil {
		return "", false, fmt.Errorf("recording pull: %w", err)
	}

	slog.Info("image update detected",
		"image", imageName,
		"environment", environment,
		"old_digest", currentDigest,
		"new_digest", newDigest,
	)

	return newDigest, true, nil
}

// StartPollLoop runs a background goroutine that checks for image updates based
// on configured poll intervals. It ticks every 30 seconds and processes any polls
// that are due.
func (m *Manager) StartPollLoop(ctx context.Context) {
	// Run an initial check immediately
	m.runDuePolls(ctx)

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.runDuePolls(ctx)
			}
		}
	}()
}

func (m *Manager) runDuePolls(ctx context.Context) {
	polls, err := m.store.DueImagePolls()
	if err != nil {
		slog.Error("failed to fetch due image polls", "error", err)
		return
	}

	for _, p := range polls {
		select {
		case <-ctx.Done():
			return
		default:
		}

		newDigest, changed, err := m.CheckImageForUpdate(ctx, p.Image, p.Environment)
		if err != nil {
			slog.Error("image poll check failed",
				"image", p.Image,
				"environment", p.Environment,
				"error", err,
			)
		} else if changed {
			// Record an action for the auto-update
			if _, err := m.store.InsertAction("images.poll_update", p.Image+" -> "+newDigest, "system", p.Environment); err != nil {
				slog.Error("failed to record poll update action", "error", err)
			}
		}

		if err := m.store.TouchImagePoll(p.ID); err != nil {
			slog.Error("failed to update poll timestamp", "id", p.ID, "error", err)
		}
	}
}
