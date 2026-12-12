package release

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"crowdnfo-cli/internal/i18n"
)

var videoExtensions = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".mov": true, ".wmv": true,
	".flv": true, ".mpeg": true, ".mpg": true, ".webm": true, ".m4v": true,
	".divx": true, ".xvid": true, ".ts": true, ".m2ts": true, ".mts": true, ".vob": true,
}

var audioExtensions = map[string]bool{
	".mp3": true, ".aac": true, ".flac": true, ".wav": true, ".ogg": true,
	".opus": true, ".m4a": true, ".mka": true, ".wma": true, ".alac": true,
	".dts": true, ".dtshd": true, ".ac3": true, ".eac3": true, ".ec3": true, ".m4b": true,
}

// hashOnlyExtensions can be hashed but are not readable by MediaInfo.
var hashOnlyExtensions = map[string]bool{
	".iso": true, ".img": true,
}

type Skip struct {
	Path   string
	Reason string
}

type Candidate struct {
	ReleaseName string
	ReleaseDir  string
	NFOFile     string
	MediaFile   string
	MainFile    string
	ScanRoot    string
}

type SelectedFiles struct {
	// Media is used for MediaInfo generation (video/audio only).
	Media string
	// Main is the largest file used for the optional SHA-256 hash and may be
	// an ISO/IMG image for game or software releases.
	Main string
}

type Result struct {
	Candidates []Candidate
	Skips      []Skip
	Warnings   []string
	RootErrors []string
	NFOCount   int
}

// Discover finds release NFOs below the given roots. A release folder is only
// accepted when <folder>/<folder>.nfo exists; no name is derived from other paths.
func Discover(roots []string) Result {
	return DiscoverLocalized(roots, i18n.New(i18n.English))
}

// DiscoverLocalized is Discover with human-readable reasons in the selected language.
func DiscoverLocalized(roots []string, tr *i18n.Translator) Result {
	if tr == nil {
		tr = i18n.New(i18n.Default)
	}
	res := Result{}
	var canonicalRoots []string
	nfoByDir := map[string][]string{}
	seenNFO := map[string]bool{}

	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		canonical := canonicalPath(root)
		info, err := os.Stat(canonical)
		if err != nil {
			res.RootErrors = append(res.RootErrors, tr.T("release.root.inaccessible", root, err))
			continue
		}
		if !info.IsDir() {
			res.RootErrors = append(res.RootErrors, tr.T("release.root.not_dir", root))
			continue
		}
		if !containsString(canonicalRoots, canonical) {
			canonicalRoots = append(canonicalRoots, canonical)
		}

		walkErr := filepath.WalkDir(canonical, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				res.Warnings = append(res.Warnings, tr.T("release.warning.read", path, err))
				return nil
			}
			if d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".nfo") {
				return nil
			}
			canon := canonicalPath(path)
			if seenNFO[canon] {
				return nil
			}
			seenNFO[canon] = true
			res.NFOCount++
			dir := canonicalPath(filepath.Dir(path))
			nfoByDir[dir] = append(nfoByDir[dir], canon)
			return nil
		})
		if walkErr != nil {
			res.Warnings = append(res.Warnings, tr.T("release.warning.scan", canonical, walkErr))
		}
	}

	dirs := make([]string, 0, len(nfoByDir))
	for dir := range nfoByDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	for _, dir := range dirs {
		folder := filepath.Base(dir)
		if isIgnoredMediaDir(folder) {
			for _, nfo := range nfoByDir[dir] {
				res.Skips = append(res.Skips, Skip{
					Path:   nfo,
					Reason: tr.T("release.skip.sample_dir"),
				})
			}
			continue
		}
		var matches []string
		for _, nfo := range nfoByDir[dir] {
			stem := strings.TrimSuffix(filepath.Base(nfo), filepath.Ext(nfo))
			if reason, forbidden := forbiddenNFOReasonLocalized(stem, tr); forbidden {
				res.Skips = append(res.Skips, Skip{Path: nfo, Reason: reason})
				continue
			}
			if !strings.EqualFold(stem, folder) {
				res.Skips = append(res.Skips, Skip{
					Path:   nfo,
					Reason: tr.T("release.skip.name_mismatch", stem, folder, folder),
				})
				continue
			}
			matches = append(matches, nfo)
		}

		switch len(matches) {
		case 0:
			continue
		case 1:
			if err := ValidateNameLocalized(folder, tr); err != nil {
				res.Skips = append(res.Skips, Skip{Path: matches[0], Reason: err.Error()})
				continue
			}
			info, statErr := os.Stat(matches[0])
			if statErr != nil {
				res.Skips = append(res.Skips, Skip{Path: matches[0], Reason: tr.T("release.skip.read_nfo", statErr)})
				continue
			}
			if info.Size() == 0 {
				res.Skips = append(res.Skips, Skip{Path: matches[0], Reason: tr.T("release.skip.empty_nfo")})
				continue
			}
			if info.Size() <= 4096 {
				content, readErr := os.ReadFile(matches[0])
				if readErr != nil {
					res.Skips = append(res.Skips, Skip{Path: matches[0], Reason: tr.T("release.skip.read_nfo", readErr)})
					continue
				}
				if len(bytes.TrimSpace(content)) == 0 {
					res.Skips = append(res.Skips, Skip{Path: matches[0], Reason: tr.T("release.skip.whitespace_nfo")})
					continue
				}
			}
			media, warning := selectFilesLocalized(dir, tr)
			if warning != "" {
				res.Warnings = append(res.Warnings, warning)
			}
			res.Candidates = append(res.Candidates, Candidate{
				ReleaseName: folder,
				ReleaseDir:  dir,
				NFOFile:     matches[0],
				MediaFile:   media.Media,
				MainFile:    media.Main,
				ScanRoot:    longestRoot(canonicalRoots, dir),
			})
		default:
			for _, match := range matches {
				res.Skips = append(res.Skips, Skip{
					Path:   match,
					Reason: tr.T("release.skip.ambiguous"),
				})
			}
		}
	}

	sort.Slice(res.Candidates, func(i, j int) bool {
		return res.Candidates[i].ReleaseDir < res.Candidates[j].ReleaseDir
	})
	sort.Slice(res.Skips, func(i, j int) bool {
		return res.Skips[i].Path < res.Skips[j].Path
	})
	return res
}

// SelectFiles returns the largest media file (for MediaInfo) and the largest
// main file (for hashing, including ISO/IMG images). Files in sample/proof
// folders and files carrying "sample" in their name are ignored.
func SelectFiles(dir string) (SelectedFiles, string) {
	return selectFilesLocalized(dir, i18n.New(i18n.English))
}

func selectFilesLocalized(dir string, tr *i18n.Translator) (SelectedFiles, string) {
	var selected SelectedFiles
	mediaSize := int64(-1)
	mainSize := int64(-1)
	warning := ""

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			warning = tr.T("release.warning.inspect", path, err)
			return nil
		}
		if d.IsDir() {
			if path != dir && isIgnoredMediaDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		isMedia := videoExtensions[ext] || audioExtensions[ext]
		if !isMedia && !hashOnlyExtensions[ext] {
			return nil
		}
		if strings.Contains(strings.ToLower(d.Name()), "sample") {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			warning = tr.T("release.warning.inspect", path, infoErr)
			return nil
		}
		size := info.Size()
		if isMedia && (size > mediaSize || (size == mediaSize && (selected.Media == "" || path < selected.Media))) {
			selected.Media = path
			mediaSize = size
		}
		if size > mainSize || (size == mainSize && (selected.Main == "" || path < selected.Main)) {
			selected.Main = path
			mainSize = size
		}
		return nil
	})
	return selected, warning
}

// SelectMediaFile returns only the MediaInfo candidate.
func SelectMediaFile(dir string) (string, string) {
	selected, warning := selectFilesLocalized(dir, i18n.New(i18n.English))
	return selected.Media, warning
}

func isIgnoredMediaDir(name string) bool {
	switch strings.ToLower(name) {
	case "sample", "samples", "proof":
		return true
	}
	return false
}

func longestRoot(roots []string, dir string) string {
	best := ""
	for _, root := range roots {
		if dir == root || strings.HasPrefix(dir, root+string(os.PathSeparator)) {
			if len(root) > len(best) {
				best = root
			}
		}
	}
	if best == "" && len(roots) > 0 {
		return roots[0]
	}
	return best
}

func canonicalPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

func containsString(values []string, value string) bool {
	for _, existing := range values {
		if existing == value {
			return true
		}
	}
	return false
}
