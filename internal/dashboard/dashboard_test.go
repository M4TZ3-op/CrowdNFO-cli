package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crowdnfo-cli/internal/app"
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/runlock"
	"crowdnfo-cli/internal/state"
)

func testStore(t *testing.T, path string) *state.Store {
	t.Helper()
	store, _, err := state.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestBuildSeparatesArtifactTypes(t *testing.T) {
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	statePath := filepath.Join(t.TempDir(), "state.json")
	store := testStore(t, statePath)
	record := func(dir, name, artifact, result string) {
		t.Helper()
		if err := store.Record(dir, name, artifact, state.Artifact{
			Fingerprint: result + "-fingerprint",
			Result:      result,
			UpdatedAt:   now.Add(-2 * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	record("/releases/Release.A", "Release.A", "nfo", "uploaded")
	record("/releases/Release.A", "Release.A", "mediainfo", "duplicate")
	record("/releases/Release.A", "Release.A", "filelist", "rejected")
	record("/releases/Release.B", "Release.B", "nfo", "duplicate")
	if err := store.RecordFailure("/releases/Release.B", "Release.B", "filelist", state.Failure{
		Attempts:      3,
		NextAttemptAt: now.Add(10 * time.Minute),
		LastError:     "open C:\\Downloads\\Release.B\\file.mkv failed",
		UpdatedAt:     now.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordFailure("/releases/Release.C", "Release.C", "nfo", state.Failure{
		Attempts:      1,
		NextAttemptAt: now.Add(5 * time.Minute),
		UpdatedAt:     now.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	overview, err := Build(Options{
		StatePath:   statePath,
		Limit:       2,
		RedactPaths: []string{"C:\\Downloads"},
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	if overview.TotalReleases != 3 {
		t.Errorf("TotalReleases = %d, want 3", overview.TotalReleases)
	}
	if overview.LastActivity == nil || !overview.LastActivity.Equal(now.Add(-time.Minute)) {
		t.Errorf("LastActivity = %v, want last update instead of next retry", overview.LastActivity)
	}
	nfo := overview.Artifacts[0]
	if nfo.Name != artifactNFO || nfo.Uploaded != 1 || nfo.Duplicates != 1 || nfo.Failed != 1 || nfo.Attempts != 1 {
		t.Errorf("NFO stats = %+v", nfo)
	}
	media := overview.Artifacts[1]
	if media.Duplicates != 1 || media.Uploaded != 0 || media.Failed != 0 {
		t.Errorf("MediaInfo stats = %+v", media)
	}
	list := overview.Artifacts[2]
	if list.Rejected != 1 || list.Failed != 1 || list.Attempts != 3 {
		t.Errorf("FileList stats = %+v", list)
	}
	if overview.Totals.Uploaded != 1 || overview.Totals.Duplicates != 2 || overview.Totals.Rejected != 1 ||
		overview.Totals.Failed != 2 || overview.Totals.Attempts != 4 {
		t.Errorf("Totals = %+v", overview.Totals)
	}
	if overview.OpenRetryCount != 2 || overview.NextRetry == nil || !overview.NextRetry.Equal(now.Add(5*time.Minute)) {
		t.Errorf("retry summary = count %d next %v", overview.OpenRetryCount, overview.NextRetry)
	}
	if len(overview.Recent) != 2 {
		t.Fatalf("Recent length = %d, want 2 (limit)", len(overview.Recent))
	}
	if overview.Recent[0].Name != "Release.B" {
		t.Errorf("Recent[0] = %q, want Release.B", overview.Recent[0].Name)
	}
	if overview.Recent[0].Artifacts[1].Result != "retry" || overview.Recent[0].Artifacts[1].Attempts != 3 {
		t.Errorf("Recent[0] artifacts = %+v", overview.Recent[0].Artifacts)
	}
	if len(overview.OpenRetries) != 2 {
		t.Fatalf("OpenRetries = %+v", overview.OpenRetries)
	}
	var releaseB *Retry
	for index := range overview.OpenRetries {
		if overview.OpenRetries[index].Release == "Release.B" {
			releaseB = &overview.OpenRetries[index]
		}
	}
	if releaseB == nil {
		t.Fatalf("Release.B retry not found: %+v", overview.OpenRetries)
	}
	if strings.Contains(releaseB.LastError, "C:\\Downloads") {
		t.Errorf("LastError was not redacted: %q", releaseB.LastError)
	}
	if !strings.Contains(releaseB.LastError, "<Pfad>") {
		t.Errorf("LastError = %q, want redaction marker", releaseB.LastError)
	}
}

func TestBuildReadsLastRunAndSkippedArtifacts(t *testing.T) {
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	statePath := filepath.Join(t.TempDir(), "state.json")
	store := testStore(t, statePath)
	if err := store.Record("/releases/Release.A", "Release.A", "nfo", state.Artifact{
		Fingerprint: "f",
		Result:      "uploaded",
		UpdatedAt:   now.Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(t.TempDir(), "status.json")
	report := app.Report{
		GeneratedAt:    now.Add(-30 * time.Minute),
		Mode:           "scan",
		Result:         "ok",
		FoundNFOs:      3,
		ValidReleases:  2,
		Uploaded:       1,
		Skipped:        2,
		PendingRetries: 1,
		SkippedNFOs:    []app.SkipReport{{Path: "/x", Reason: "y"}},
		Releases: []app.ReleaseReport{
			{
				Name: "Release.A",
				Artifacts: []app.ArtifactReport{
					{Name: "NFO", Status: "uploaded"},
					{Name: "MediaInfo", Status: "skipped", Detail: "keine Mediendatei"},
					{Name: "FileList", Status: "skipped"},
				},
			},
		},
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statusPath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	overview, err := Build(Options{
		StatePath:  statePath,
		StatusPath: statusPath,
		Now:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	if overview.LastRun == nil {
		t.Fatal("LastRun is nil")
	}
	if overview.LastRun.Mode != "scan" || overview.LastRun.FoundNFOs != 3 || overview.LastRun.Skipped != 2 || overview.LastRun.SkippedNFOs != 1 {
		t.Errorf("LastRun = %+v", overview.LastRun)
	}
	if overview.Artifacts[0].Skipped == nil || *overview.Artifacts[0].Skipped != 0 {
		t.Errorf("NFO skipped = %v", overview.Artifacts[0].Skipped)
	}
	if overview.Artifacts[1].Skipped == nil || *overview.Artifacts[1].Skipped != 1 {
		t.Errorf("MediaInfo skipped = %v", overview.Artifacts[1].Skipped)
	}
	if overview.Artifacts[2].Skipped == nil || *overview.Artifacts[2].Skipped != 1 {
		t.Errorf("FileList skipped = %v", overview.Artifacts[2].Skipped)
	}
	if overview.Totals.Skipped == nil || *overview.Totals.Skipped != 2 {
		t.Errorf("Totals skipped = %v", overview.Totals.Skipped)
	}

	var output bytes.Buffer
	WriteText(&output, overview)
	text := output.String()
	for _, want := range []string{"Letzter Lauf:", "Übersprungene NFO-Dateien", "Release.A"} {
		if !strings.Contains(text, want) {
			t.Errorf("text does not contain %q:\n%s", want, text)
		}
	}
}

func TestBuildEmptyState(t *testing.T) {
	overview, err := Build(Options{
		StatePath:  filepath.Join(t.TempDir(), "missing-state.json"),
		StatusPath: filepath.Join(t.TempDir(), "missing-status.json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if overview.TotalReleases != 0 || len(overview.Artifacts) != 3 {
		t.Errorf("overview = %+v", overview)
	}
	if overview.LastRun != nil {
		t.Error("LastRun should be nil without a status report")
	}
	if overview.Recent == nil || overview.OpenRetries == nil {
		t.Error("empty slices must not be nil for stable JSON")
	}
	if len(overview.Warnings) == 0 {
		t.Error("missing status report was not reported as a warning")
	}
	var output bytes.Buffer
	WriteText(&output, overview)
	text := output.String()
	for _, want := range []string{"State: 0 Releases", "keine Einträge", "Offene Wiederholungen: 0", "k. A.", "kein aktiver Watcher"} {
		if !strings.Contains(text, want) {
			t.Errorf("text does not contain %q:\n%s", want, text)
		}
	}
}

func TestWriteJSONHasNoLocalPaths(t *testing.T) {
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	root := filepath.Join(t.TempDir(), "downloads")
	statePath := filepath.Join(t.TempDir(), "state.json")
	store := testStore(t, statePath)
	if err := store.RecordFailure(filepath.Join(root, "Release.A"), "Release.A", "nfo", state.Failure{
		Attempts:      2,
		NextAttemptAt: now.Add(time.Hour),
		LastError:     "cannot read " + filepath.Join(root, "Release.A", "Release.A.nfo"),
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}
	overview, err := Build(Options{
		StatePath:   statePath,
		Limit:       5,
		RedactPaths: []string{root, statePath},
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := WriteJSON(&output, overview); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if strings.Contains(text, root) || strings.Contains(text, statePath) {
		t.Errorf("JSON contains a local path:\n%s", text)
	}
	var decoded map[string]any
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatalf("JSON is invalid: %v\n%s", err, text)
	}
	retries, ok := decoded["open_retries"].([]any)
	if !ok || len(retries) != 1 {
		t.Fatalf("open_retries = %#v", decoded["open_retries"])
	}
	lastError, _ := retries[0].(map[string]any)["last_error"].(string)
	if !strings.Contains(lastError, "<Pfad>") {
		t.Errorf("last_error = %q, want redaction marker", lastError)
	}
	if _, ok := decoded["last_run"]; ok {
		t.Error("last_run should be omitted without a status report")
	}
}

func TestRunTextAndJSONModes(t *testing.T) {
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	statePath := filepath.Join(t.TempDir(), "state.json")
	store := testStore(t, statePath)
	if err := store.Record("/releases/Release.A", "Release.A", "nfo", state.Artifact{
		Fingerprint: "f",
		Result:      "uploaded",
		UpdatedAt:   now,
	}); err != nil {
		t.Fatal(err)
	}
	opts := Options{StatePath: statePath, Now: func() time.Time { return now }}

	var text bytes.Buffer
	if err := Run(CommandOptions{Options: opts, Out: &text}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "CrowdNFO Dashboard") || !strings.Contains(text.String(), "Release.A") {
		t.Errorf("text output = %s", text.String())
	}

	var jsonOutput bytes.Buffer
	if err := Run(CommandOptions{Options: opts, Out: &jsonOutput, JSON: true}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(jsonOutput.String(), "Menü:") {
		t.Error("JSON mode printed the menu")
	}
	var decoded Overview
	if err := json.Unmarshal(jsonOutput.Bytes(), &decoded); err != nil {
		t.Fatalf("JSON is invalid: %v", err)
	}
	if decoded.TotalReleases != 1 || decoded.Artifacts[0].Uploaded != 1 {
		t.Errorf("decoded = %+v", decoded)
	}
}

func TestWriteTextLocalizedEnglish(t *testing.T) {
	directory := t.TempDir()
	overview, err := Build(Options{
		StatePath:  filepath.Join(directory, "missing.json"),
		StatusPath: filepath.Join(directory, "missing-status.json"),
		Limit:      5,
		Language:   i18n.English,
	})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	WriteTextLocalized(&output, overview, false, i18n.New(i18n.English))
	text := output.String()
	for _, want := range []string{"CrowdNFO Dashboard", "Uploads", "Recently processed releases:", "Open retries", "no entries", "Status report does not exist yet"} {
		if !strings.Contains(text, want) {
			t.Errorf("English output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Zuletzt") || strings.Contains(text, "Offene") || strings.Contains(text, "Statusbericht") {
		t.Errorf("German text in English dashboard:\n%s", text)
	}
}

func TestRunInteractiveMenu(t *testing.T) {
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	statePath := filepath.Join(t.TempDir(), "state.json")
	store := testStore(t, statePath)
	if err := store.Record("/releases/Release.A", "Release.A", "nfo", state.Artifact{
		Fingerprint: "f",
		Result:      "uploaded",
		UpdatedAt:   now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordFailure("/releases/Release.A", "Release.A", "filelist", state.Failure{
		Attempts:      2,
		NextAttemptAt: now.Add(time.Minute),
		LastError:     "HTTP 500",
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	err := Run(CommandOptions{
		Options:     Options{StatePath: statePath, Now: func() time.Time { return now }},
		Out:         &output,
		In:          strings.NewReader("9\n2\n3\n4\n5\n"),
		Interactive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"Menü:", "Ungültige Auswahl.", "Zuletzt verarbeitete Releases:", "Offene Wiederholungen: 1", "HTTP 500", "Release.A"} {
		if !strings.Contains(text, want) {
			t.Errorf("menu output does not contain %q:\n%s", want, text)
		}
	}
}

func TestRunInteractiveMenuEnglish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	var output bytes.Buffer
	err := Run(CommandOptions{
		Options:     Options{StatePath: path, Limit: 5},
		Out:         &output,
		In:          strings.NewReader("5\n"),
		Interactive: true,
		Translator:  i18n.New(i18n.English),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Menu: [1] Overview") || strings.Contains(output.String(), "Menü") {
		t.Errorf("English menu output = %q", output.String())
	}
}

func TestRunInteractiveMenuEOF(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	var output bytes.Buffer
	err := Run(CommandOptions{
		Options:     Options{StatePath: statePath},
		Out:         &output,
		In:          strings.NewReader(""),
		Interactive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "CrowdNFO Dashboard") {
		t.Errorf("output = %s", output.String())
	}
}

func TestBuildReadsWatcherLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "state.lock")
	lock, err := runlock.Acquire(lockPath, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	overview, err := Build(Options{LockPath: lockPath})
	if err != nil {
		t.Fatal(err)
	}
	if overview.Watcher == nil {
		t.Fatal("Watcher is nil")
	}
	if !overview.Watcher.Active || overview.Watcher.PID != os.Getpid() {
		t.Errorf("Watcher = %+v", overview.Watcher)
	}

	stale := runlock.Info{PID: 9999, StartedAt: time.Now().Add(-2 * time.Hour), Heartbeat: time.Now().Add(-time.Hour)}
	data, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	overview, err = Build(Options{LockPath: lockPath})
	if err != nil {
		t.Fatal(err)
	}
	if overview.Watcher == nil || overview.Watcher.Active {
		t.Errorf("stale watcher = %+v", overview.Watcher)
	}
	var output bytes.Buffer
	WriteText(&output, overview)
	if !strings.Contains(output.String(), "Heartbeat veraltet") {
		t.Errorf("text does not mark the stale heartbeat:\n%s", output.String())
	}
}

func TestBuildCorruptStatusReport(t *testing.T) {
	statusPath := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(statusPath, []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	overview, err := Build(Options{StatusPath: statusPath})
	if err != nil {
		t.Fatal(err)
	}
	if overview.LastRun != nil {
		t.Error("LastRun should be nil for an invalid report")
	}
	if len(overview.Warnings) == 0 || !strings.Contains(overview.Warnings[0], "Statusbericht") {
		t.Errorf("warnings = %v", overview.Warnings)
	}
	english, err := Build(Options{StatusPath: statusPath, Language: i18n.English})
	if err != nil {
		t.Fatal(err)
	}
	if len(english.Warnings) == 0 || !strings.Contains(english.Warnings[0], "Could not read the status report") {
		t.Errorf("English warnings = %v", english.Warnings)
	}
}

func TestBuildEmptyStatusReport(t *testing.T) {
	statusPath := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(statusPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	overview, err := Build(Options{StatusPath: statusPath})
	if err != nil {
		t.Fatal(err)
	}
	if overview.LastRun != nil {
		t.Error("LastRun should be nil for a report without run data")
	}
	if len(overview.Warnings) == 0 || !strings.Contains(overview.Warnings[0], "keine Laufdaten") {
		t.Errorf("warnings = %v", overview.Warnings)
	}
	english, err := Build(Options{StatusPath: statusPath, Language: i18n.English})
	if err != nil {
		t.Fatal(err)
	}
	if len(english.Warnings) == 0 || !strings.Contains(english.Warnings[0], "contains no run data") {
		t.Errorf("English warnings = %v", english.Warnings)
	}
}

func TestBuildLimitedRetriesKeepsCount(t *testing.T) {
	now := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	statePath := filepath.Join(t.TempDir(), "state.json")
	store := testStore(t, statePath)
	for index := 0; index < 4; index++ {
		name := "Release." + string(rune('A'+index))
		if err := store.RecordFailure("/releases/"+name, name, "nfo", state.Failure{
			Attempts:      1,
			NextAttemptAt: now.Add(time.Duration(index+1) * time.Minute),
			UpdatedAt:     now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	overview, err := Build(Options{StatePath: statePath, Limit: 2, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if overview.OpenRetryCount != 4 || len(overview.OpenRetries) != 2 {
		t.Errorf("retries = count %d shown %d", overview.OpenRetryCount, len(overview.OpenRetries))
	}
	if overview.NextRetry == nil || !overview.NextRetry.Equal(now.Add(time.Minute)) {
		t.Errorf("NextRetry = %v", overview.NextRetry)
	}
	var output bytes.Buffer
	WriteText(&output, overview)
	if !strings.Contains(output.String(), "zeige 2 von 4") {
		t.Errorf("text does not report the truncation:\n%s", output.String())
	}
}
