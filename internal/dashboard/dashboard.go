package dashboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"crowdnfo-cli/internal/app"
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/runlock"
	"crowdnfo-cli/internal/state"
)

const (
	artifactNFO       = "NFO"
	artifactMediaInfo = "MediaInfo"
	artifactFileList  = "FileList"
)

var artifactOrder = []struct {
	key   string
	label string
}{
	{key: "nfo", label: artifactNFO},
	{key: "mediainfo", label: artifactMediaInfo},
	{key: "filelist", label: artifactFileList},
}

// ArtifactStats counts the entries currently stored for one upload type.
// Uploaded, Duplicates, Rejected and Failed are current state counts, not a
// cumulative history. Skipped is only known from the last stored run report.
type ArtifactStats struct {
	Name       string     `json:"name"`
	Uploaded   int        `json:"uploaded"`
	Duplicates int        `json:"duplicates"`
	Rejected   int        `json:"rejected"`
	Failed     int        `json:"failed"`
	Attempts   int        `json:"attempts"`
	NextRetry  *time.Time `json:"next_retry,omitempty"`
	Skipped    *int       `json:"skipped_last_run"`
}

type RunSummary struct {
	GeneratedAt    time.Time `json:"generated_at"`
	Mode           string    `json:"mode"`
	DryRun         bool      `json:"dry_run"`
	Result         string    `json:"result"`
	FoundNFOs      int       `json:"found_nfos"`
	ValidReleases  int       `json:"valid_releases"`
	Uploaded       int       `json:"uploaded"`
	Duplicates     int       `json:"duplicates"`
	Rejected       int       `json:"rejected"`
	Skipped        int       `json:"skipped"`
	Failed         int       `json:"failed"`
	PendingRetries int       `json:"pending_retries"`
	SkippedNFOs    int       `json:"skipped_nfos"`

	artifactSkipped map[string]int
}

type ArtifactState struct {
	Name      string    `json:"name"`
	Result    string    `json:"result"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Attempts  int       `json:"attempts,omitempty"`
}

type ReleaseActivity struct {
	Name         string          `json:"name"`
	LastActivity time.Time       `json:"last_activity"`
	Artifacts    []ArtifactState `json:"artifacts,omitempty"`
	OpenFailures int             `json:"open_failures,omitempty"`
	NextRetry    *time.Time      `json:"next_retry,omitempty"`
}

type Retry struct {
	Release     string    `json:"release"`
	Artifact    string    `json:"artifact"`
	Attempts    int       `json:"attempts"`
	NextAttempt time.Time `json:"next_attempt"`
	LastError   string    `json:"last_error,omitempty"`
}

type WatcherStatus struct {
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"started_at"`
	Heartbeat time.Time `json:"heartbeat"`
	Active    bool      `json:"active"`
}

type Overview struct {
	GeneratedAt      time.Time         `json:"generated_at"`
	StateConfigured  bool              `json:"state_configured"`
	StatusConfigured bool              `json:"status_configured"`
	TotalReleases    int               `json:"total_releases"`
	Artifacts        []ArtifactStats   `json:"artifacts"`
	Totals           ArtifactStats     `json:"totals"`
	LastActivity     *time.Time        `json:"last_activity,omitempty"`
	LastRun          *RunSummary       `json:"last_run,omitempty"`
	Recent           []ReleaseActivity `json:"recent_releases"`
	OpenRetryCount   int               `json:"open_retry_count"`
	NextRetry        *time.Time        `json:"next_retry,omitempty"`
	OpenRetries      []Retry           `json:"open_retries"`
	Watcher          *WatcherStatus    `json:"watcher,omitempty"`
	Warnings         []string          `json:"warnings,omitempty"`
}

type Options struct {
	StatePath   string
	StatusPath  string
	LockPath    string
	Limit       int
	RedactPaths []string
	Now         func() time.Time
	Language    i18n.Language
}

// Build reads the persistent state and the optional last-run report. It never
// changes the state and never returns secrets or local directory paths.
func Build(opts Options) (Overview, error) {
	tr := i18n.New(opts.Language)
	now := time.Now().UTC()
	if opts.Now != nil {
		now = opts.Now().UTC()
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 5
	}
	overview := Overview{
		GeneratedAt:      now,
		StateConfigured:  strings.TrimSpace(opts.StatePath) != "",
		StatusConfigured: strings.TrimSpace(opts.StatusPath) != "",
		Artifacts:        make([]ArtifactStats, 0, len(artifactOrder)),
		Recent:           []ReleaseActivity{},
		OpenRetries:      []Retry{},
	}
	for _, item := range artifactOrder {
		overview.Artifacts = append(overview.Artifacts, ArtifactStats{Name: item.label})
	}
	statsByKey := make(map[string]*ArtifactStats, len(artifactOrder))
	for index, item := range artifactOrder {
		statsByKey[item.key] = &overview.Artifacts[index]
	}

	store, warnings, err := state.Open(opts.StatePath)
	if err != nil {
		return Overview{}, err
	}
	for _, warning := range warnings {
		overview.Warnings = append(overview.Warnings, redact(warning, opts.RedactPaths))
	}

	entries := store.Entries()
	overview.TotalReleases = len(entries)
	var lastActivity time.Time
	recent := make([]ReleaseActivity, 0, len(entries))
	retries := make([]Retry, 0)

	for key, release := range entries {
		activityTime := releaseActivity(release)
		if activityTime.After(lastActivity) {
			lastActivity = activityTime
		}
		name := strings.TrimSpace(release.ReleaseName)
		if name == "" {
			name = filepath.Base(key)
		}
		activity := ReleaseActivity{Name: name, LastActivity: activityTime}

		for _, item := range artifactOrder {
			artifact, ok := release.Artifacts[item.key]
			if !ok {
				continue
			}
			stats := statsByKey[item.key]
			switch artifact.Result {
			case "uploaded":
				stats.Uploaded++
			case "duplicate":
				stats.Duplicates++
			case "rejected":
				stats.Rejected++
			}
			activity.Artifacts = append(activity.Artifacts, ArtifactState{
				Name:      item.label,
				Result:    artifact.Result,
				UpdatedAt: artifact.UpdatedAt,
			})
		}

		for _, item := range artifactOrder {
			failure, ok := release.Failures[item.key]
			if !ok {
				continue
			}
			stats := statsByKey[item.key]
			stats.Failed++
			stats.Attempts += failure.Attempts
			if stats.NextRetry == nil || failure.NextAttemptAt.Before(*stats.NextRetry) {
				next := failure.NextAttemptAt
				stats.NextRetry = &next
			}
			activity.OpenFailures++
			if activity.NextRetry == nil || failure.NextAttemptAt.Before(*activity.NextRetry) {
				next := failure.NextAttemptAt
				activity.NextRetry = &next
			}
			activity.Artifacts = upsertArtifact(activity.Artifacts, ArtifactState{
				Name:      item.label,
				Result:    "retry",
				UpdatedAt: failure.UpdatedAt,
				Attempts:  failure.Attempts,
			})
			retries = append(retries, Retry{
				Release:     name,
				Artifact:    item.label,
				Attempts:    failure.Attempts,
				NextAttempt: failure.NextAttemptAt,
				LastError:   truncate(redact(failure.LastError, opts.RedactPaths), 200),
			})
		}

		if len(activity.Artifacts) == 0 && activity.OpenFailures == 0 {
			continue
		}
		sortArtifacts(activity.Artifacts)
		recent = append(recent, activity)
	}

	if !lastActivity.IsZero() {
		value := lastActivity
		overview.LastActivity = &value
	}
	sort.Slice(recent, func(i, j int) bool {
		if !recent[i].LastActivity.Equal(recent[j].LastActivity) {
			return recent[i].LastActivity.After(recent[j].LastActivity)
		}
		return recent[i].Name < recent[j].Name
	})
	if len(recent) > limit {
		recent = recent[:limit]
	}
	overview.Recent = recent

	sort.Slice(retries, func(i, j int) bool {
		if !retries[i].NextAttempt.Equal(retries[j].NextAttempt) {
			return retries[i].NextAttempt.Before(retries[j].NextAttempt)
		}
		if retries[i].Release != retries[j].Release {
			return retries[i].Release < retries[j].Release
		}
		return retries[i].Artifact < retries[j].Artifact
	})
	overview.OpenRetryCount = len(retries)
	if len(retries) > 0 {
		next := retries[0].NextAttempt
		overview.NextRetry = &next
	}
	if len(retries) > limit {
		retries = retries[:limit]
	}
	overview.OpenRetries = retries

	if opts.StatusPath != "" {
		lastRun, err := readLastRun(opts.StatusPath, tr)
		switch {
		case err != nil:
			overview.Warnings = append(overview.Warnings, tr.T("dashboard.warning.status_read", redact(err.Error(), opts.RedactPaths)))
		case lastRun == nil:
			overview.Warnings = append(overview.Warnings, tr.T("dashboard.warning.status_missing"))
		default:
			overview.LastRun = lastRun
			for index := range overview.Artifacts {
				label := overview.Artifacts[index].Name
				if value, ok := lastRun.artifactSkipped[label]; ok {
					count := value
					overview.Artifacts[index].Skipped = &count
				}
			}
		}
	}

	if opts.LockPath != "" {
		info, err := runlock.Read(opts.LockPath)
		switch {
		case err == nil:
			overview.Watcher = &WatcherStatus{
				PID:       info.PID,
				StartedAt: info.StartedAt,
				Heartbeat: info.Heartbeat,
				Active:    !info.Stale(now),
			}
		case !errors.Is(err, os.ErrNotExist):
			overview.Warnings = append(overview.Warnings, tr.T("dashboard.warning.watcher_read", redact(err.Error(), opts.RedactPaths)))
		}
	}

	overview.Totals = totalStats(overview.Artifacts)
	return overview, nil
}

func readLastRun(path string, tr *i18n.Translator) (*RunSummary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var report app.Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("%s: %w", tr.T("dashboard.error.status_invalid"), err)
	}
	if report.GeneratedAt.IsZero() && strings.TrimSpace(report.Mode) == "" && strings.TrimSpace(report.Result) == "" {
		return nil, errors.New(tr.T("dashboard.error.status_empty"))
	}
	skipped := map[string]int{artifactNFO: 0, artifactMediaInfo: 0, artifactFileList: 0}
	for _, release := range report.Releases {
		for _, artifact := range release.Artifacts {
			if artifact.Status == "skipped" {
				if _, ok := skipped[artifact.Name]; ok {
					skipped[artifact.Name]++
				}
			}
		}
	}
	return &RunSummary{
		GeneratedAt:     report.GeneratedAt,
		Mode:            report.Mode,
		DryRun:          report.DryRun,
		Result:          report.Result,
		FoundNFOs:       report.FoundNFOs,
		ValidReleases:   report.ValidReleases,
		Uploaded:        report.Uploaded,
		Duplicates:      report.Duplicates,
		Rejected:        report.Rejected,
		Skipped:         report.Skipped,
		Failed:          report.Failed,
		PendingRetries:  report.PendingRetries,
		SkippedNFOs:     len(report.SkippedNFOs),
		artifactSkipped: skipped,
	}, nil
}

// releaseActivity returns the last actual update, excluding a future retry
// time so that "last activity" does not point into the future.
func releaseActivity(release state.Release) time.Time {
	var latest time.Time
	for _, artifact := range release.Artifacts {
		if artifact.UpdatedAt.After(latest) {
			latest = artifact.UpdatedAt
		}
	}
	for _, failure := range release.Failures {
		if failure.UpdatedAt.After(latest) {
			latest = failure.UpdatedAt
		}
	}
	if release.HashCache != nil && release.HashCache.UpdatedAt.After(latest) {
		latest = release.HashCache.UpdatedAt
	}
	return latest
}

func upsertArtifact(values []ArtifactState, value ArtifactState) []ArtifactState {
	for index := range values {
		if values[index].Name == value.Name {
			values[index] = value
			return values
		}
	}
	return append(values, value)
}

func sortArtifacts(values []ArtifactState) {
	rank := map[string]int{}
	for index, item := range artifactOrder {
		rank[item.label] = index
	}
	sort.Slice(values, func(i, j int) bool {
		left, lok := rank[values[i].Name]
		right, rok := rank[values[j].Name]
		if lok && rok {
			return left < right
		}
		return values[i].Name < values[j].Name
	})
}

func totalStats(artifacts []ArtifactStats) ArtifactStats {
	total := ArtifactStats{Name: "Gesamt"}
	for _, artifact := range artifacts {
		total.Uploaded += artifact.Uploaded
		total.Duplicates += artifact.Duplicates
		total.Rejected += artifact.Rejected
		total.Failed += artifact.Failed
		total.Attempts += artifact.Attempts
		if artifact.NextRetry != nil && (total.NextRetry == nil || artifact.NextRetry.Before(*total.NextRetry)) {
			next := *artifact.NextRetry
			total.NextRetry = &next
		}
		if artifact.Skipped != nil {
			if total.Skipped == nil {
				count := 0
				total.Skipped = &count
			}
			*total.Skipped += *artifact.Skipped
		}
	}
	return total
}

// redact removes known local paths from free-form text. Sorting by length
// first keeps nested paths from leaving partial directory names behind.
func redact(text string, paths []string) string {
	if text == "" {
		return text
	}
	sorted := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if len(path) < 3 {
			continue
		}
		sorted = append(sorted, path)
	}
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	for _, path := range sorted {
		text = strings.ReplaceAll(text, path, "<Pfad>")
		if slashed := filepath.ToSlash(path); slashed != path {
			text = strings.ReplaceAll(text, slashed, "<Pfad>")
		}
	}
	return text
}

func truncate(text string, max int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max]) + "…"
}
