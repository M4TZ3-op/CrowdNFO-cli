package filelist

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
)

const MaxPathLength = 500

const (
	stateTempPrefix  = ".crowdnfo-state-"
	statusTempPrefix = ".crowdnfo-status-"
)

type Entry struct {
	FilePath      string `json:"filePath"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
}

type Ignored struct {
	FilePath string
	Reason   string
}

type Options struct {
	// Ignore contains case-insensitive glob patterns. Patterns without a slash
	// match file or directory names at any depth, patterns with a slash match
	// the relative path, and a trailing slash restricts the pattern to
	// directories.
	Ignore []string
	// ExcludeAbsolute lists absolute paths that must never appear in a file
	// list (for example the tool's own state and log files).
	ExcludeAbsolute []string
}

type Result struct {
	Entries []Entry
	Ignored []Ignored
}

// Build collects all regular files below the release folder as relative,
// slash separated paths with their size in bytes.
func Build(releaseDir string) ([]Entry, error) {
	result, err := BuildWithOptions(releaseDir, Options{})
	return result.Entries, err
}

func BuildWithOptions(releaseDir string, options Options) (Result, error) {
	var result Result
	excluded := make(map[string]bool, len(options.ExcludeAbsolute))
	for _, path := range options.ExcludeAbsolute {
		if strings.TrimSpace(path) == "" {
			continue
		}
		excluded[absolutePath(path)] = true
	}

	err := filepath.WalkDir(releaseDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(releaseDir, path)
		if err != nil {
			return fmt.Errorf("cannot determine relative path for %q: %w", path, err)
		}
		if rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == ".." || strings.HasPrefix(relSlash, "../") {
			return fmt.Errorf("file %q is outside the release folder", path)
		}

		if d.IsDir() {
			if pattern, ok := matchIgnore(options.Ignore, relSlash, d.Name(), true); ok {
				result.Ignored = append(result.Ignored, Ignored{
					FilePath: relSlash + "/",
					Reason:   fmt.Sprintf("matches ignore rule %q", pattern),
				})
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if strings.HasPrefix(d.Name(), stateTempPrefix) || strings.HasPrefix(d.Name(), statusTempPrefix) {
			result.Ignored = append(result.Ignored, Ignored{FilePath: relSlash, Reason: "internal temporary file"})
			return nil
		}
		if excluded[absolutePath(path)] {
			result.Ignored = append(result.Ignored, Ignored{FilePath: relSlash, Reason: "tool file"})
			return nil
		}
		if pattern, ok := matchIgnore(options.Ignore, relSlash, d.Name(), false); ok {
			result.Ignored = append(result.Ignored, Ignored{
				FilePath: relSlash,
				Reason:   fmt.Sprintf("matches ignore rule %q", pattern),
			})
			return nil
		}

		if len(relSlash) > MaxPathLength {
			return fmt.Errorf("file path %q exceeds the API limit of %d characters", relSlash, MaxPathLength)
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("cannot read file size of %q: %w", path, err)
		}
		result.Entries = append(result.Entries, Entry{FilePath: relSlash, FileSizeBytes: info.Size()})
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	sort.Slice(result.Entries, func(i, j int) bool {
		return result.Entries[i].FilePath < result.Entries[j].FilePath
	})
	sort.Slice(result.Ignored, func(i, j int) bool {
		return result.Ignored[i].FilePath < result.Ignored[j].FilePath
	})
	return result, nil
}

func matchIgnore(patterns []string, relativePath, name string, isDir bool) (string, bool) {
	for _, raw := range patterns {
		if patternMatches(raw, relativePath, name, isDir) {
			return raw, true
		}
	}
	return "", false
}

func patternMatches(raw, relativePath, name string, isDir bool) bool {
	pattern := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
	if pattern == "" {
		return false
	}
	dirOnly := strings.HasSuffix(pattern, "/")
	if dirOnly {
		if !isDir {
			return false
		}
		pattern = strings.TrimSuffix(pattern, "/")
	}
	if strings.Contains(pattern, "/") {
		return globMatch(pattern, strings.ToLower(relativePath))
	}
	return globMatch(pattern, strings.ToLower(name))
}

func globMatch(pattern, value string) bool {
	ok, err := pathpkg.Match(pattern, value)
	return err == nil && ok
}

func absolutePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// Validate mirrors the API constraints for file list entries.
func Validate(entries []Entry) error {
	for _, entry := range entries {
		if entry.FilePath == "" {
			return fmt.Errorf("file list entry has an empty path")
		}
		if strings.Contains(entry.FilePath, "\\") {
			return fmt.Errorf("file list path %q must use forward slashes", entry.FilePath)
		}
		if strings.HasPrefix(entry.FilePath, "/") || filepath.IsAbs(entry.FilePath) {
			return fmt.Errorf("file list path %q must be relative", entry.FilePath)
		}
		if entry.FilePath == ".." || strings.HasPrefix(entry.FilePath, "../") || strings.Contains(entry.FilePath, "/../") || strings.HasSuffix(entry.FilePath, "/..") {
			return fmt.Errorf("file list path %q must not contain parent segments", entry.FilePath)
		}
		if len(entry.FilePath) > MaxPathLength {
			return fmt.Errorf("file list path %q exceeds the API limit of %d characters", entry.FilePath, MaxPathLength)
		}
		if entry.FileSizeBytes < 0 {
			return fmt.Errorf("file list entry %q has a negative size", entry.FilePath)
		}
	}
	return nil
}

// Fingerprint hashes the canonical entry list to detect unchanged content.
func Fingerprint(entries []Entry) string {
	data, err := json.Marshal(entries)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TotalSize(entries []Entry) int64 {
	var total int64
	for _, entry := range entries {
		total += entry.FileSizeBytes
	}
	return total
}
