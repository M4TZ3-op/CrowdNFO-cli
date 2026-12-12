package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const currentVersion = 1

type Source struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	ModTimeNS int64  `json:"mod_time_ns"`
}

type Artifact struct {
	Fingerprint string    `json:"fingerprint"`
	Result      string    `json:"result"`
	UpdatedAt   time.Time `json:"updated_at"`
	Detail      string    `json:"detail,omitempty"`
	Source      *Source   `json:"source,omitempty"`
}

type Failure struct {
	Attempts      int       `json:"attempts"`
	NextAttemptAt time.Time `json:"next_attempt_at"`
	LastError     string    `json:"last_error,omitempty"`
	Fingerprint   string    `json:"fingerprint,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type HashCache struct {
	Source    Source    `json:"source"`
	Hash      string    `json:"hash"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Release struct {
	ReleaseName string              `json:"release_name"`
	Artifacts   map[string]Artifact `json:"artifacts,omitempty"`
	Failures    map[string]Failure  `json:"failures,omitempty"`
	HashCache   *HashCache          `json:"hash_cache,omitempty"`
}

// LastActivity returns the most recent timestamp stored for a release.
func (r Release) LastActivity() time.Time {
	var latest time.Time
	for _, artifact := range r.Artifacts {
		if artifact.UpdatedAt.After(latest) {
			latest = artifact.UpdatedAt
		}
	}
	for _, failure := range r.Failures {
		if failure.UpdatedAt.After(latest) {
			latest = failure.UpdatedAt
		}
		if failure.NextAttemptAt.After(latest) {
			latest = failure.NextAttemptAt
		}
	}
	if r.HashCache != nil && r.HashCache.UpdatedAt.After(latest) {
		latest = r.HashCache.UpdatedAt
	}
	return latest
}

type fileFormat struct {
	Version int                `json:"version"`
	Entries map[string]Release `json:"entries"`
}

type Store struct {
	mu      sync.Mutex
	path    string
	entries map[string]Release
}

// Open loads the state file. A missing file is not an error and is not created.
// A corrupt file is moved aside and replaced by an empty state.
func Open(path string) (*Store, []string, error) {
	store := &Store{path: path, entries: map[string]Release{}}
	var warnings []string
	if path == "" {
		return store, warnings, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, warnings, nil
		}
		return nil, nil, fmt.Errorf("cannot read state file %s: %w", path, err)
	}
	if len(data) == 0 {
		return store, warnings, nil
	}

	var parsed fileFormat
	if err := json.Unmarshal(data, &parsed); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%s", path, time.Now().UTC().Format("20060102-150405"))
		if renameErr := os.Rename(path, backup); renameErr != nil {
			return nil, nil, fmt.Errorf("state file %s is corrupt and cannot be moved aside: %w", path, renameErr)
		}
		warnings = append(warnings, fmt.Sprintf("state file %s was corrupt and has been moved to %s", path, backup))
		return store, warnings, nil
	}
	if parsed.Version > currentVersion {
		return nil, nil, fmt.Errorf("state file %s uses unsupported version %d", path, parsed.Version)
	}
	if parsed.Entries != nil {
		store.entries = parsed.Entries
	}
	for key, entry := range store.entries {
		if entry.Artifacts == nil {
			entry.Artifacts = map[string]Artifact{}
		}
		if entry.Failures == nil {
			entry.Failures = map[string]Failure{}
		}
		store.entries[key] = entry
	}
	return store, warnings, nil
}

func (s *Store) Path() string { return s.path }

func (s *Store) Lookup(releaseDir, artifact string) (Artifact, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[releaseDir]
	if !ok {
		return Artifact{}, false
	}
	value, ok := entry.Artifacts[artifact]
	return value, ok
}

func (s *Store) Record(releaseDir, releaseName, artifact string, value Artifact) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[releaseDir]
	if !ok {
		entry = Release{ReleaseName: releaseName}
	}
	entry.ReleaseName = releaseName
	if entry.Artifacts == nil {
		entry.Artifacts = map[string]Artifact{}
	}
	if entry.Failures == nil {
		entry.Failures = map[string]Failure{}
	}
	entry.Artifacts[artifact] = value
	delete(entry.Failures, artifact)
	s.entries[releaseDir] = entry
	return s.saveLocked()
}

func (s *Store) Failure(releaseDir, artifact string) (Failure, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[releaseDir]
	if !ok {
		return Failure{}, false
	}
	value, ok := entry.Failures[artifact]
	return value, ok
}

func (s *Store) RecordFailure(releaseDir, releaseName, artifact string, value Failure) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[releaseDir]
	if !ok {
		entry = Release{ReleaseName: releaseName}
	}
	entry.ReleaseName = releaseName
	if entry.Artifacts == nil {
		entry.Artifacts = map[string]Artifact{}
	}
	if entry.Failures == nil {
		entry.Failures = map[string]Failure{}
	}
	entry.Failures[artifact] = value
	s.entries[releaseDir] = entry
	return s.saveLocked()
}

func (s *Store) Hash(releaseDir string) (HashCache, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[releaseDir]
	if !ok || entry.HashCache == nil {
		return HashCache{}, false
	}
	return *entry.HashCache, true
}

func (s *Store) RecordHash(releaseDir, releaseName string, value HashCache) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[releaseDir]
	if !ok {
		entry = Release{ReleaseName: releaseName}
	}
	entry.ReleaseName = releaseName
	if entry.Artifacts == nil {
		entry.Artifacts = map[string]Artifact{}
	}
	if entry.Failures == nil {
		entry.Failures = map[string]Failure{}
	}
	entry.HashCache = &value
	s.entries[releaseDir] = entry
	return s.saveLocked()
}

func (s *Store) Forget(releaseDir string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[releaseDir]; !ok {
		return false, nil
	}
	delete(s.entries, releaseDir)
	return true, s.saveLocked()
}

// Prune removes all releases for which match returns true.
func (s *Store) Prune(match func(releaseDir string, release Release) bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for releaseDir, entry := range s.entries {
		if match(releaseDir, entry) {
			delete(s.entries, releaseDir)
			removed++
		}
	}
	if removed == 0 {
		return 0, nil
	}
	return removed, s.saveLocked()
}

func (s *Store) Entries() map[string]Release {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make(map[string]Release, len(s.entries))
	for key, entry := range s.entries {
		artifacts := make(map[string]Artifact, len(entry.Artifacts))
		for name, value := range entry.Artifacts {
			if value.Source != nil {
				source := *value.Source
				value.Source = &source
			}
			artifacts[name] = value
		}
		failures := make(map[string]Failure, len(entry.Failures))
		for name, value := range entry.Failures {
			failures[name] = value
		}
		release := Release{ReleaseName: entry.ReleaseName, Artifacts: artifacts, Failures: failures}
		if entry.HashCache != nil {
			cache := *entry.HashCache
			release.HashCache = &cache
		}
		copied[key] = release
	}
	return copied
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if dir := filepath.Dir(s.path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("cannot create state directory %s: %w", dir, err)
		}
	}

	temp, err := os.CreateTemp(filepath.Dir(s.path), ".crowdnfo-state-*")
	if err != nil {
		return fmt.Errorf("cannot create temporary state file: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempName)
	}

	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("cannot set state file permissions: %w", err)
	}
	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(fileFormat{Version: currentVersion, Entries: s.entries}); err != nil {
		cleanup()
		return fmt.Errorf("cannot encode state: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("cannot flush state file: %w", err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot close state file: %w", err)
	}
	if err := os.Rename(tempName, s.path); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot replace state file %s: %w", s.path, err)
	}
	return nil
}
