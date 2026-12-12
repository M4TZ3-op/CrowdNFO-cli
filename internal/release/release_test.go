package release

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateNameAcceptsSceneNames(t *testing.T) {
	names := []string{
		"Movie.Name.2024.1080p.BluRay.x264-GROUP",
		"Show.S01E01.720p.WEB-DL",
		"Album_2024-FLAC",
		"Release-1",
		"a",
	}
	for _, name := range names {
		if err := ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", name, err)
		}
	}
}

func TestValidateNameRejectsInvalidNames(t *testing.T) {
	tests := []struct {
		name   string
		reason string
	}{
		{"", "empty"},
		{"With Space", "whitespace"},
		{"Tab\tName", "whitespace"},
		{"Bad/Name", "characters"},
		{"Bad?Name", "characters"},
		{"Bad:Name", "characters"},
		{"Umlaut.Ärger", "characters"},
		{".hidden", "dot"},
		{"Trailing.", "dot"},
		{"Double..Dot", "consecutive dots"},
		{"___", "alphanumeric"},
		{"...", "dot"},
		{strings.Repeat("a", MaxNameLength+1), "longer"},
	}
	for _, test := range tests {
		err := ValidateName(test.name)
		if err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", test.name)
			continue
		}
		if !strings.Contains(err.Error(), test.reason) {
			t.Errorf("ValidateName(%q) error = %q, want it to mention %q", test.name, err, test.reason)
		}
	}
}

func TestForbiddenNFONames(t *testing.T) {
	for _, name := range []string{"mkv", "MKV", "readme", "Proof", "sample"} {
		if _, ok := forbiddenNFOReason(name); !ok {
			t.Errorf("forbiddenNFOReason(%q) = false, want true", name)
		}
	}
	if _, ok := forbiddenNFOReason("Release.Name"); ok {
		t.Error("forbiddenNFOReason(Release.Name) = true, want false")
	}
}

func TestDiscoverValidRelease(t *testing.T) {
	root := t.TempDir()
	releaseDir := writeDir(t, root, "Movie.Name.2024.1080p")
	nfo := writeFile(t, releaseDir, "Movie.Name.2024.1080p.nfo", 120)
	media := writeFile(t, releaseDir, "Movie.Name.2024.1080p.mkv", 5000)

	result := Discover([]string{root})
	if result.NFOCount != 1 {
		t.Fatalf("NFOCount = %d, want 1", result.NFOCount)
	}
	if len(result.Candidates) != 1 {
		t.Fatalf("candidates = %d, want 1 (skips: %+v)", len(result.Candidates), result.Skips)
	}
	candidate := result.Candidates[0]
	if candidate.ReleaseName != "Movie.Name.2024.1080p" {
		t.Errorf("ReleaseName = %q", candidate.ReleaseName)
	}
	if candidate.NFOFile != canonicalPath(nfo) {
		t.Errorf("NFOFile = %q, want %q", candidate.NFOFile, canonicalPath(nfo))
	}
	if candidate.MediaFile != canonicalPath(media) {
		t.Errorf("MediaFile = %q, want %q", candidate.MediaFile, canonicalPath(media))
	}
	if candidate.MainFile != canonicalPath(media) {
		t.Errorf("MainFile = %q, want %q", candidate.MainFile, canonicalPath(media))
	}
	if len(result.Skips) != 0 {
		t.Errorf("skips = %+v, want none", result.Skips)
	}
}

func TestDiscoverRejectsNonReleaseNFOs(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Some.Release.2024")
	for _, name := range []string{"mkv.nfo", "readme.nfo", "PROOF.NFO", "Sample.nfo"} {
		writeFile(t, dir, name, 10)
	}

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 4 {
		t.Fatalf("skips = %d, want 4 (%+v)", len(result.Skips), result.Skips)
	}
	for _, skip := range result.Skips {
		if !strings.Contains(skip.Reason, "not a release NFO") {
			t.Errorf("skip reason for %s = %q", skip.Path, skip.Reason)
		}
	}
}

func TestDiscoverRejectsMismatchedNFO(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Wrong.Folder.2024")
	writeFile(t, dir, "Other.Release.2024.nfo", 10)

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 1 || !strings.Contains(result.Skips[0].Reason, "does not match release folder") {
		t.Fatalf("skips = %+v", result.Skips)
	}
}

func TestDiscoverRejectsReleaseNameWithSpaces(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Release With Spaces")
	writeFile(t, dir, "Release With Spaces.nfo", 10)

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 1 || !strings.Contains(result.Skips[0].Reason, "whitespace") {
		t.Fatalf("skips = %+v", result.Skips)
	}
}

func TestDiscoverScanRootItselfCanBeRelease(t *testing.T) {
	parent := t.TempDir()
	root := writeDir(t, parent, "Direct.Release.2024")
	writeFile(t, root, "Direct.Release.2024.nfo", 10)

	result := Discover([]string{root})
	if len(result.Candidates) != 1 {
		t.Fatalf("candidates = %d, want 1 (root errors: %+v)", len(result.Candidates), result.RootErrors)
	}
	if result.Candidates[0].ScanRoot != canonicalPath(root) {
		t.Errorf("ScanRoot = %q, want %q", result.Candidates[0].ScanRoot, canonicalPath(root))
	}
}

func TestDiscoverDeduplicatesOverlappingRoots(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Overlapping.Release")
	writeFile(t, dir, "Overlapping.Release.nfo", 10)

	result := Discover([]string{root, dir})
	if len(result.Candidates) != 1 {
		t.Fatalf("candidates = %d, want 1", len(result.Candidates))
	}
	if result.NFOCount != 1 {
		t.Errorf("NFOCount = %d, want 1", result.NFOCount)
	}
}

func TestDiscoverAmbiguousNFOs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("case-sensitive file names are required")
	}
	root := t.TempDir()
	dir := writeDir(t, root, "Ambiguous.Release")
	writeFile(t, dir, "Ambiguous.Release.nfo", 10)
	writeFile(t, dir, "ambiguous.release.nfo", 10)

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 2 || !strings.Contains(result.Skips[0].Reason, "ambiguous") {
		t.Fatalf("skips = %+v", result.Skips)
	}
}

func TestDiscoverRejectsNFOInsideSampleFolder(t *testing.T) {
	root := t.TempDir()
	sampleDir := writeDir(t, writeDir(t, root, "Real.Release-GRP"), "Sample")
	writeFile(t, sampleDir, "Sample.nfo", 10)

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 1 || !strings.Contains(result.Skips[0].Reason, "sample/proof") {
		t.Fatalf("skips = %+v", result.Skips)
	}
}

func TestDiscoverReportsMissingRoot(t *testing.T) {
	result := Discover([]string{filepath.Join(t.TempDir(), "does-not-exist")})
	if len(result.RootErrors) != 1 || !strings.Contains(result.RootErrors[0], "not accessible") {
		t.Fatalf("RootErrors = %+v", result.RootErrors)
	}
}

func TestDiscoverRejectsEmptyNFO(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Empty.Release-GRP")
	writeFile(t, dir, "Empty.Release-GRP.nfo", 0)

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 1 || !strings.Contains(result.Skips[0].Reason, "empty") {
		t.Fatalf("skips = %+v", result.Skips)
	}
}

func TestDiscoverRejectsWhitespaceOnlyNFO(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Whitespace.Release-GRP")
	path := filepath.Join(dir, "Whitespace.Release-GRP.nfo")
	if err := os.WriteFile(path, []byte(" \r\n\t"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := Discover([]string{root})
	if len(result.Candidates) != 0 {
		t.Fatalf("candidates = %d, want 0", len(result.Candidates))
	}
	if len(result.Skips) != 1 || !strings.Contains(result.Skips[0].Reason, "whitespace") {
		t.Fatalf("skips = %+v", result.Skips)
	}
}

func TestSelectFilesUsesISOForHashOnly(t *testing.T) {
	dir := t.TempDir()
	iso := writeFile(t, dir, "game.iso", 1000)
	writeFile(t, dir, "game.nfo", 10)

	selected, warning := SelectFiles(dir)
	if warning != "" {
		t.Fatalf("warning = %q", warning)
	}
	if selected.Media != "" {
		t.Errorf("Media = %q, want empty for an ISO-only release", selected.Media)
	}
	if selected.Main != iso {
		t.Errorf("Main = %q, want %q", selected.Main, iso)
	}
}

func TestSelectFilesUsesLargestFileAsMain(t *testing.T) {
	dir := t.TempDir()
	mkv := writeFile(t, dir, "movie.mkv", 100)
	iso := writeFile(t, dir, "movie.iso", 500)

	selected, _ := SelectFiles(dir)
	if selected.Media != mkv {
		t.Errorf("Media = %q, want %q", selected.Media, mkv)
	}
	if selected.Main != iso {
		t.Errorf("Main = %q, want %q", selected.Main, iso)
	}
}

func TestDiscoverSetsMainFileForISORelease(t *testing.T) {
	root := t.TempDir()
	dir := writeDir(t, root, "Game.Release-GRP")
	writeFile(t, dir, "Game.Release-GRP.nfo", 10)
	iso := writeFile(t, dir, "game.iso", 1000)

	result := Discover([]string{root})
	if len(result.Candidates) != 1 {
		t.Fatalf("candidates = %d, want 1", len(result.Candidates))
	}
	candidate := result.Candidates[0]
	if candidate.MediaFile != "" {
		t.Errorf("MediaFile = %q, want empty", candidate.MediaFile)
	}
	if candidate.MainFile != canonicalPath(iso) {
		t.Errorf("MainFile = %q, want %q", candidate.MainFile, canonicalPath(iso))
	}
}

func TestSelectMediaFilePrefersLargestNonSampleVideo(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "release.mkv", 400)
	writeFile(t, dir, "release.extra.mp4", 200)
	writeFile(t, dir, "release-sample.mkv", 5000)
	sampleDir := writeDir(t, dir, "Sample")
	writeFile(t, sampleDir, "sample.mkv", 9000)
	writeFile(t, dir, "notes.txt", 10)

	got, warning := SelectMediaFile(dir)
	if warning != "" {
		t.Fatalf("warning = %q", warning)
	}
	if filepath.Base(got) != "release.mkv" {
		t.Errorf("SelectMediaFile = %q, want release.mkv", got)
	}
}

func TestSelectMediaFileFallsBackToAudio(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "track01.flac", 100)

	got, _ := SelectMediaFile(dir)
	if filepath.Base(got) != "track01.flac" {
		t.Errorf("SelectMediaFile = %q, want track01.flac", got)
	}
}

func TestSelectMediaFileReturnsEmptyWithoutMedia(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "release.nfo", 10)
	writeFile(t, dir, "release.sfv", 10)

	got, _ := SelectMediaFile(dir)
	if got != "" {
		t.Errorf("SelectMediaFile = %q, want empty", got)
	}
}

func TestSelectMediaFileBreaksTiesDeterministically(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "b.mkv", 100)
	writeFile(t, dir, "a.mkv", 100)

	got, _ := SelectMediaFile(dir)
	if filepath.Base(got) != "a.mkv" {
		t.Errorf("SelectMediaFile = %q, want a.mkv", got)
	}
}
