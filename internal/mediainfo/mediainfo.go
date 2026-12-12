package mediainfo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Runner func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)

type Generator struct {
	Binary  string
	Timeout time.Duration
	Run     Runner
}

// FindBinary returns the configured MediaInfo CLI or looks it up in PATH.
func FindBinary(configured string) (string, error) {
	if configured != "" {
		info, err := os.Stat(configured)
		if err != nil {
			return "", fmt.Errorf("MediaInfo binary %q is not accessible: %w", configured, err)
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("MediaInfo binary %q is not a regular file", configured)
		}
		return configured, nil
	}
	found, err := exec.LookPath("mediainfo")
	if err != nil {
		return "", errors.New("MediaInfo CLI not found: configure media_info_path or install mediainfo")
	}
	return found, nil
}

func (g Generator) Generate(ctx context.Context, mediaPath string) ([]byte, error) {
	if g.Binary == "" {
		return nil, errors.New("MediaInfo CLI is not available")
	}
	run := g.Run
	if run == nil {
		run = defaultRunner
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if g.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, g.Timeout)
		defer cancel()
	}

	stdout, stderr, err := run(runCtx, g.Binary, "--Output=JSON", mediaPath)
	if err != nil {
		if runCtx.Err() != nil {
			return nil, fmt.Errorf("MediaInfo timed out or was cancelled: %w", runCtx.Err())
		}
		detail := strings.TrimSpace(string(stderr))
		if detail != "" {
			return nil, fmt.Errorf("MediaInfo failed: %v: %s", err, truncate(detail, 300))
		}
		return nil, fmt.Errorf("MediaInfo failed: %w", err)
	}
	if !json.Valid(stdout) {
		return nil, errors.New("MediaInfo returned invalid JSON")
	}
	var document struct {
		Media json.RawMessage `json:"media"`
	}
	if err := json.Unmarshal(stdout, &document); err != nil || len(document.Media) == 0 {
		return nil, errors.New("MediaInfo output does not contain a media section")
	}
	return stdout, nil
}

func defaultRunner(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	command := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
