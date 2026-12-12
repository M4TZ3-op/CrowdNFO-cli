package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type SkipReport struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type ArtifactReport struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
	AuthError bool   `json:"auth_error,omitempty"`
}

type ReleaseReport struct {
	Name      string           `json:"name"`
	Dir       string           `json:"dir"`
	Artifacts []ArtifactReport `json:"artifacts"`
	Notes     []string         `json:"notes,omitempty"`
}

type Report struct {
	GeneratedAt    time.Time       `json:"generated_at"`
	Mode           string          `json:"mode"`
	DryRun         bool            `json:"dry_run"`
	Result         string          `json:"result"`
	AuthFailed     bool            `json:"auth_failed,omitempty"`
	FoundNFOs      int             `json:"found_nfos"`
	ValidReleases  int             `json:"valid_releases"`
	Uploaded       int             `json:"uploaded"`
	Duplicates     int             `json:"duplicates"`
	Rejected       int             `json:"rejected"`
	Skipped        int             `json:"skipped"`
	Failed         int             `json:"failed"`
	Planned        int             `json:"planned"`
	PendingRetries int             `json:"pending_retries"`
	Warnings       []string        `json:"warnings,omitempty"`
	RootErrors     []string        `json:"root_errors,omitempty"`
	SkippedNFOs    []SkipReport    `json:"skipped_nfos,omitempty"`
	Releases       []ReleaseReport `json:"releases,omitempty"`
}

// Report converts a run summary into the stable JSON shape used by --json,
// the status file and webhook notifications.
func (s Summary) Report(mode string, dryRun bool, now time.Time) Report {
	result := "ok"
	switch {
	case dryRun:
		result = "dry-run"
	case s.HasFailures() || len(s.RootErrors) > 0:
		result = "failed"
	case s.PendingRetries > 0:
		result = "pending"
	}
	report := Report{
		GeneratedAt:    now.UTC(),
		Mode:           mode,
		DryRun:         dryRun,
		Result:         result,
		AuthFailed:     s.AuthFailed,
		FoundNFOs:      s.FoundNFOs,
		ValidReleases:  s.ValidReleases,
		Uploaded:       s.Uploaded,
		Duplicates:     s.Duplicates,
		Rejected:       s.Rejected,
		Skipped:        s.Skipped,
		Failed:         s.Failed,
		Planned:        s.Planned,
		PendingRetries: s.PendingRetries,
		Warnings:       append([]string(nil), s.Warnings...),
		RootErrors:     append([]string(nil), s.RootErrors...),
	}
	for _, skip := range s.SkippedNFOs {
		report.SkippedNFOs = append(report.SkippedNFOs, SkipReport{Path: skip.Path, Reason: skip.Reason})
	}
	sort.Slice(report.SkippedNFOs, func(i, j int) bool {
		return report.SkippedNFOs[i].Path < report.SkippedNFOs[j].Path
	})
	for _, releaseResult := range s.Releases {
		release := ReleaseReport{
			Name:  releaseResult.Name,
			Dir:   releaseResult.Dir,
			Notes: append([]string(nil), releaseResult.Notes...),
		}
		for _, artifact := range releaseResult.Artifacts {
			release.Artifacts = append(release.Artifacts, ArtifactReport{
				Name:      artifact.Artifact,
				Status:    string(artifact.Status),
				Detail:    artifact.Detail,
				AuthError: artifact.AuthError,
			})
		}
		report.Releases = append(report.Releases, release)
	}
	return report
}

func writeJSONAtomic(path string, value any) error {
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create status directory %s: %w", dir, err)
	}
	temp, err := os.CreateTemp(dir, ".crowdnfo-status-*")
	if err != nil {
		return fmt.Errorf("cannot create temporary status file: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempName)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("cannot set status file permissions: %w", err)
	}
	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		cleanup()
		return fmt.Errorf("cannot encode status file: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("cannot flush status file: %w", err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot close status file: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot replace status file %s: %w", path, err)
	}
	return nil
}
