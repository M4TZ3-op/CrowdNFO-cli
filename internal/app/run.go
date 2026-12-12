package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"crowdnfo-cli/internal/api"
	"crowdnfo-cli/internal/config"
	"crowdnfo-cli/internal/filelist"
	"crowdnfo-cli/internal/hash"
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/mediainfo"
	"crowdnfo-cli/internal/release"
	"crowdnfo-cli/internal/stability"
	"crowdnfo-cli/internal/state"
	"crowdnfo-cli/internal/ui"
	"crowdnfo-cli/internal/webhook"
)

type Status string

const (
	StatusUploaded  Status = "uploaded"
	StatusDuplicate Status = "duplicate"
	StatusRejected  Status = "rejected"
	StatusSkipped   Status = "skipped"
	StatusFailed    Status = "failed"
	StatusPlanned   Status = "planned"
)

const (
	artifactNFO       = "nfo"
	artifactMediaInfo = "mediainfo"
	artifactFileList  = "filelist"
)

type ArtifactResult struct {
	Artifact  string
	Status    Status
	Detail    string
	AuthError bool
}

type ReleaseResult struct {
	Name           string
	Dir            string
	Artifacts      []ArtifactResult
	Notes          []string
	Attempted      bool
	PendingRetry   bool
	PendingRetries int
}

func (r ReleaseResult) failed() bool {
	for _, artifact := range r.Artifacts {
		if artifact.Status == StatusFailed {
			return true
		}
	}
	return false
}

type Summary struct {
	Releases       []ReleaseResult
	FoundNFOs      int
	ValidReleases  int
	Warnings       []string
	SkippedNFOs    []release.Skip
	Uploaded       int
	Duplicates     int
	Rejected       int
	Skipped        int
	Failed         int
	Planned        int
	RootErrors     []string
	AuthFailed     bool
	PendingRetries int
}

func (s *Summary) HasFailures() bool { return s.Failed > 0 }

func (s *Summary) add(result ReleaseResult) {
	s.Releases = append(s.Releases, result)
	s.PendingRetries += result.PendingRetries
	for _, artifact := range result.Artifacts {
		switch artifact.Status {
		case StatusUploaded:
			s.Uploaded++
		case StatusDuplicate:
			s.Duplicates++
		case StatusRejected:
			s.Rejected++
		case StatusSkipped:
			s.Skipped++
		case StatusFailed:
			s.Failed++
		case StatusPlanned:
			s.Planned++
		}
		if artifact.AuthError {
			s.AuthFailed = true
		}
	}
}

type Options struct {
	Config          *config.Config
	Logger          *slog.Logger
	Out             io.Writer
	DryRun          bool
	Force           bool
	JSON            bool
	Now             func() time.Time
	Client          *api.Client
	MediaInfoRunner mediainfo.Runner
	HashFile        func(string, int64) (hash.Result, error)
	Version         string
	Lang            i18n.Language
}

type Runner struct {
	cfg              *config.Config
	log              *slog.Logger
	out              io.Writer
	tr               *i18n.Translator
	dryRun           bool
	force            bool
	jsonOutput       bool
	now              func() time.Time
	store            *state.Store
	client           *api.Client
	mediaInfoRunner  mediainfo.Runner
	hashFile         func(string, int64) (hash.Result, error)
	mediaInfoBinary  string
	mediaInfoErr     error
	mediaInfoChecked bool
	excludedFiles    []string
	notifier         *webhook.Notifier
}

func New(options Options) (*Runner, []string, error) {
	cfg := options.Config
	if cfg == nil {
		return nil, nil, fmt.Errorf("config is required")
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	out := options.Out
	if out == nil {
		out = io.Discard
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	hashFile := options.HashFile
	if hashFile == nil {
		hashFile = hash.ForFile
	}

	store, warnings, err := state.Open(cfg.StateFile)
	if err != nil {
		return nil, nil, err
	}
	warnings = append(warnings, toolPathWarningsLocalized(cfg, i18n.New(options.Lang))...)

	runner := &Runner{
		cfg:             cfg,
		log:             logger,
		out:             out,
		tr:              i18n.New(options.Lang),
		dryRun:          options.DryRun,
		force:           options.Force,
		jsonOutput:      options.JSON,
		now:             now,
		store:           store,
		client:          options.Client,
		mediaInfoRunner: options.MediaInfoRunner,
		hashFile:        hashFile,
		excludedFiles:   fileListExclusions(cfg),
		notifier:        webhook.New(cfg.WebhookURL, time.Duration(cfg.WebhookTimeoutSeconds)*time.Second),
	}

	if runner.client == nil && !runner.dryRun {
		key, source, keyErr := cfg.ResolveAPIKey()
		if keyErr != nil {
			return nil, nil, keyErr
		}
		logger.Info(runner.tr.T("app.log.using_key"), "source", source)
		userAgent := "crowdnfo-cli"
		if options.Version != "" {
			userAgent = "crowdnfo-cli/" + options.Version
		}
		runner.client = api.New(api.Options{
			BaseURL:        cfg.APIBaseURL,
			APIKey:         key,
			UserAgent:      userAgent,
			HTTPClient:     &http.Client{Timeout: time.Duration(cfg.RequestTimeoutSeconds) * time.Second},
			MaxAttempts:    cfg.RetryMaxAttempts,
			InitialBackoff: time.Duration(cfg.RetryInitialBackoffMS) * time.Millisecond,
			MaxBackoff:     time.Duration(cfg.RetryMaxBackoffMS) * time.Millisecond,
		})
	}
	return runner, warnings, nil
}

func (r *Runner) Scan(ctx context.Context) (Summary, error) {
	discovered := release.DiscoverLocalized(r.cfg.ScanFolders, r.tr)
	summary := Summary{
		FoundNFOs:     discovered.NFOCount,
		ValidReleases: len(discovered.Candidates),
		Warnings:      discovered.Warnings,
		SkippedNFOs:   discovered.Skips,
		RootErrors:    discovered.RootErrors,
	}
	for _, warning := range discovered.Warnings {
		r.log.Warn(warning)
	}
	for _, rootErr := range discovered.RootErrors {
		r.log.Error(rootErr)
	}
	for _, skip := range discovered.Skips {
		r.log.Info(r.tr.T("app.log.skip_nfo"), "path", skip.Path, "reason", skip.Reason)
	}

	for _, candidate := range discovered.Candidates {
		if err := ctx.Err(); err != nil {
			r.finish(summary, "scan", true)
			return summary, err
		}
		summary.add(r.process(ctx, candidate))
	}
	r.finish(summary, "scan", true)
	return summary, nil
}

// Watch polls the scan folders until the context is cancelled. A release is
// processed once its files have been unchanged for the configured duration.
func (r *Runner) Watch(ctx context.Context, interval time.Duration) (Summary, error) {
	if interval <= 0 {
		interval = time.Duration(r.cfg.WatchIntervalSeconds) * time.Second
	}
	tracker := stability.New(time.Duration(r.cfg.FileStableSeconds) * time.Second)
	processed := map[string]stability.Snapshot{}
	warned := map[string]bool{}
	heartbeat := time.Duration(r.cfg.WatchHeartbeatSeconds) * time.Second
	lastHeartbeat := time.Now()
	var last Summary

	for {
		summary, processedAny := r.watchCycle(ctx, tracker, processed, warned)
		if processedAny {
			last = summary
			r.finish(summary, "watch", true)
		}
		if heartbeat > 0 && time.Since(lastHeartbeat) >= heartbeat {
			r.log.Info(r.tr.T("app.log.heartbeat"), "tracked_releases", len(processed), "interval", interval)
			lastHeartbeat = time.Now()
		}
		select {
		case <-ctx.Done():
			return last, nil
		case <-time.After(interval):
		}
	}
}

func (r *Runner) watchCycle(ctx context.Context, tracker *stability.Tracker, processed map[string]stability.Snapshot, warned map[string]bool) (Summary, bool) {
	discovered := release.DiscoverLocalized(r.cfg.ScanFolders, r.tr)
	summary := Summary{
		FoundNFOs:     discovered.NFOCount,
		ValidReleases: len(discovered.Candidates),
		Warnings:      discovered.Warnings,
		SkippedNFOs:   discovered.Skips,
		RootErrors:    discovered.RootErrors,
	}
	for _, message := range append(append([]string{}, discovered.Warnings...), discovered.RootErrors...) {
		if !warned[message] {
			r.log.Warn(message)
			warned[message] = true
		}
	}

	keys := map[string]bool{}
	processedAny := false
	for _, candidate := range discovered.Candidates {
		if ctx.Err() != nil {
			break
		}
		keys[candidate.ReleaseDir] = true
		snapshot, err := stability.TakeWithOptions(candidate.ReleaseDir, stability.Options{ExcludeAbsolute: r.excludedFiles})
		if err != nil {
			r.log.Warn(r.tr.T("app.log.snapshot_failed"), "release", candidate.ReleaseName, "error", err)
			continue
		}
		if previous, ok := processed[candidate.ReleaseDir]; ok && previous.Equal(snapshot) {
			continue
		}
		if !tracker.Ready(candidate.ReleaseDir, snapshot, r.now()) {
			r.log.Debug(r.tr.T("app.log.waiting"), "release", candidate.ReleaseName)
			continue
		}
		result := r.process(ctx, candidate)
		summary.add(result)
		if result.Attempted {
			processedAny = true
		}
		if result.failed() || result.PendingRetry {
			delete(processed, candidate.ReleaseDir)
		} else {
			processed[candidate.ReleaseDir] = snapshot
		}
	}

	tracker.Keep(keys)
	for key := range processed {
		if !keys[key] {
			delete(processed, key)
		}
	}
	return summary, processedAny
}

type plan struct {
	artifact     string
	key          string
	result       *ArtifactResult
	fingerprint  string
	wouldUpload  bool
	pendingRetry bool
	content      []byte
	entries      []filelist.Entry
	binary       string
	source       *state.Source
	notes        []string
}

func (r *Runner) process(ctx context.Context, candidate release.Candidate) ReleaseResult {
	result := ReleaseResult{Name: candidate.ReleaseName, Dir: candidate.ReleaseDir}
	category := r.category(candidate)
	if category != "" {
		result.Notes = append(result.Notes, r.tr.T("app.note.category", category))
	}

	nfoPlan := r.planNFO(candidate)
	mediaPlan := r.planMediaInfo(candidate)
	listPlan := r.planFileList(candidate)
	plans := []plan{nfoPlan, mediaPlan, listPlan}
	for _, item := range plans {
		result.Notes = append(result.Notes, item.notes...)
		if item.pendingRetry {
			result.PendingRetry = true
			result.PendingRetries++
		}
		if item.result != nil && item.result.Status == StatusFailed {
			result.Attempted = true
		}
	}

	needsHash := nfoPlan.wouldUpload || mediaPlan.wouldUpload || listPlan.wouldUpload
	fileHash, hashNotes := r.fileHash(candidate, needsHash)
	result.Notes = append(result.Notes, hashNotes...)

	result.Artifacts = append(result.Artifacts,
		r.executeNFO(ctx, candidate, category, fileHash, nfoPlan),
		r.executeMediaInfo(ctx, candidate, category, fileHash, mediaPlan),
		r.executeFileList(ctx, candidate, category, fileHash, listPlan),
	)
	for _, artifact := range result.Artifacts {
		if artifact.Status != StatusSkipped {
			result.Attempted = true
		}
		r.logArtifact(result.Name, artifact)
	}
	return result
}

func (r *Runner) planNFO(candidate release.Candidate) plan {
	item := plan{artifact: "NFO", key: artifactNFO}
	if !r.cfg.UploadNFO {
		item.result = skippedResult(item.artifact, r.tr.T("app.skip.disabled_nfo"))
		return item
	}
	content, err := os.ReadFile(candidate.NFOFile)
	if err != nil {
		item.result = r.fail(candidate, item.artifact, item.key, "", fmt.Errorf(r.tr.T("app.nfo_read_failed"), err))
		return item
	}
	item.content = content
	item.fingerprint = hash.SumBytes(content)
	if !r.force {
		if existing, ok := r.store.Lookup(candidate.ReleaseDir, artifactNFO); ok && existing.Fingerprint == item.fingerprint {
			item.result = skippedResult(item.artifact, r.tr.T("app.already_processed", existing.Result, existing.UpdatedAt.Format(time.RFC3339)))
			return item
		}
		if failure, active := r.backoff(candidate.ReleaseDir, artifactNFO, item.fingerprint); active {
			item.result = backoffResult(r.tr, item.artifact, failure)
			item.pendingRetry = true
			return item
		}
	}
	if r.dryRun {
		item.result = plannedResult(item.artifact, r.tr.T("app.would_upload", filepath.Base(candidate.NFOFile)))
		item.wouldUpload = true
		return item
	}
	item.wouldUpload = true
	return item
}

func (r *Runner) planMediaInfo(candidate release.Candidate) plan {
	item := plan{artifact: "MediaInfo", key: artifactMediaInfo}
	if !r.cfg.UploadMediaInfo {
		item.result = skippedResult(item.artifact, r.tr.T("app.skip.disabled_media"))
		return item
	}
	if candidate.MediaFile == "" {
		item.result = skippedResult(item.artifact, r.tr.T("app.skip.no_media"))
		return item
	}
	binary, err := r.resolveMediaInfo()
	if err != nil {
		item.result = skippedResult(item.artifact, r.tr.T("app.skip.no_mediainfo", err.Error()))
		return item
	}
	item.binary = binary
	source, err := fileSource(candidate.MediaFile)
	if err != nil {
		item.result = r.fail(candidate, item.artifact, item.key, "", fmt.Errorf(r.tr.T("app.media_check_failed"), err))
		return item
	}
	item.source = &source
	item.fingerprint = sourceFingerprint(source)
	if !r.force {
		if existing, ok := r.store.Lookup(candidate.ReleaseDir, artifactMediaInfo); ok && existing.Source != nil && sameSource(*existing.Source, source) {
			item.result = skippedResult(item.artifact, r.tr.T("app.already_processed_media", existing.Result, existing.UpdatedAt.Format(time.RFC3339)))
			return item
		}
		if failure, active := r.backoff(candidate.ReleaseDir, artifactMediaInfo, item.fingerprint); active {
			item.result = backoffResult(r.tr, item.artifact, failure)
			item.pendingRetry = true
			return item
		}
	}
	if r.dryRun {
		item.result = plannedResult(item.artifact, r.tr.T("app.would_mediainfo", filepath.Base(candidate.MediaFile)))
		item.wouldUpload = true
		return item
	}
	item.wouldUpload = true
	return item
}

func (r *Runner) planFileList(candidate release.Candidate) plan {
	item := plan{artifact: "FileList", key: artifactFileList}
	if !r.cfg.UploadFileList {
		item.result = skippedResult(item.artifact, r.tr.T("app.skip.disabled_list"))
		return item
	}
	built, err := filelist.BuildWithOptions(candidate.ReleaseDir, filelist.Options{
		Ignore:          r.cfg.FileListIgnore,
		ExcludeAbsolute: r.excludedFiles,
	})
	if err != nil {
		item.result = r.fail(candidate, item.artifact, item.key, "", fmt.Errorf(r.tr.T("app.filelist_failed"), err))
		return item
	}
	if len(built.Ignored) > 0 {
		item.notes = append(item.notes, r.tr.T("app.filelist_ignored", len(built.Ignored)))
		for _, ignored := range built.Ignored {
			r.log.Debug(r.tr.T("app.log.ignored"), "path", ignored.FilePath, "reason", ignored.Reason)
		}
	}
	item.entries = built.Entries
	if len(item.entries) == 0 {
		item.result = skippedResult(item.artifact, r.tr.T("app.skip.no_files"))
		return item
	}
	if err := filelist.Validate(item.entries); err != nil {
		item.result = r.fail(candidate, item.artifact, item.key, "", fmt.Errorf(r.tr.T("app.filelist_failed"), err))
		return item
	}
	item.fingerprint = filelist.Fingerprint(item.entries)
	if !r.force {
		if existing, ok := r.store.Lookup(candidate.ReleaseDir, artifactFileList); ok && existing.Fingerprint == item.fingerprint {
			item.result = skippedResult(item.artifact, r.tr.T("app.already_processed", existing.Result, existing.UpdatedAt.Format(time.RFC3339)))
			return item
		}
		if failure, active := r.backoff(candidate.ReleaseDir, artifactFileList, item.fingerprint); active {
			item.result = backoffResult(r.tr, item.artifact, failure)
			item.pendingRetry = true
			return item
		}
	}
	if r.dryRun {
		item.result = plannedResult(item.artifact, r.tr.T("app.would_filelist", r.entryCountLabel(len(item.entries)), filelist.TotalSize(item.entries)))
		item.wouldUpload = true
		return item
	}
	item.wouldUpload = true
	return item
}

func (r *Runner) executeNFO(ctx context.Context, candidate release.Candidate, category, fileHash string, item plan) ArtifactResult {
	if item.result != nil {
		return *item.result
	}
	if r.client == nil {
		return ArtifactResult{Artifact: item.artifact, Status: StatusFailed, Detail: r.tr.T("app.api_client_missing")}
	}
	response, err := r.client.UploadFile(ctx, api.FileUpload{
		ReleaseName:      candidate.ReleaseName,
		FileType:         api.TypeNFO,
		OriginalFileName: filepath.Base(candidate.NFOFile),
		Category:         category,
		FileHash:         fileHash,
		Content:          item.content,
	})
	if err != nil {
		return *r.fail(candidate, item.artifact, item.key, item.fingerprint, err)
	}
	artifact := artifactFromResponse(item.artifact, response)
	if recordErr := r.record(candidate, item.key, item.fingerprint, artifact, response, nil); recordErr != nil {
		return ArtifactResult{Artifact: item.artifact, Status: StatusFailed, Detail: r.tr.T("app.record_failed", recordErr)}
	}
	return artifact
}

func (r *Runner) executeMediaInfo(ctx context.Context, candidate release.Candidate, category, fileHash string, item plan) ArtifactResult {
	if item.result != nil {
		return *item.result
	}
	if r.client == nil {
		return ArtifactResult{Artifact: item.artifact, Status: StatusFailed, Detail: r.tr.T("app.api_client_missing")}
	}
	generator := mediainfo.Generator{
		Binary:  item.binary,
		Timeout: time.Duration(r.cfg.MediaInfoTimeoutSeconds) * time.Second,
		Run:     r.mediaInfoRunner,
	}
	document, err := generator.Generate(ctx, candidate.MediaFile)
	if err != nil {
		return *r.fail(candidate, item.artifact, item.key, item.fingerprint, fmt.Errorf(r.tr.T("app.mediainfo_failed"), err))
	}
	fingerprint := hash.SumBytes(document)
	if !r.force {
		if existing, ok := r.store.Lookup(candidate.ReleaseDir, artifactMediaInfo); ok && existing.Fingerprint == fingerprint {
			if item.source != nil {
				if recordErr := r.store.Record(candidate.ReleaseDir, candidate.ReleaseName, artifactMediaInfo, state.Artifact{
					Fingerprint: existing.Fingerprint,
					Result:      existing.Result,
					UpdatedAt:   existing.UpdatedAt,
					Detail:      existing.Detail,
					Source:      item.source,
				}); recordErr != nil {
					r.log.Warn("cannot update MediaInfo source cache", "error", recordErr)
				}
			}
			return ArtifactResult{Artifact: item.artifact, Status: StatusSkipped, Detail: r.tr.T("app.already_processed", existing.Result, existing.UpdatedAt.Format(time.RFC3339))}
		}
	}

	response, err := r.client.UploadFile(ctx, api.FileUpload{
		ReleaseName: candidate.ReleaseName,
		FileType:    api.TypeMediaInfo,
		Category:    category,
		FileHash:    fileHash,
		Content:     document,
	})
	if err != nil {
		return *r.fail(candidate, item.artifact, item.key, item.fingerprint, err)
	}
	artifact := artifactFromResponse(item.artifact, response)
	if recordErr := r.record(candidate, item.key, fingerprint, artifact, response, item.source); recordErr != nil {
		return ArtifactResult{Artifact: item.artifact, Status: StatusFailed, Detail: r.tr.T("app.record_failed", recordErr)}
	}
	return artifact
}

func (r *Runner) executeFileList(ctx context.Context, candidate release.Candidate, category, fileHash string, item plan) ArtifactResult {
	if item.result != nil {
		return *item.result
	}
	if r.client == nil {
		return ArtifactResult{Artifact: item.artifact, Status: StatusFailed, Detail: r.tr.T("app.api_client_missing")}
	}
	response, err := r.client.UploadFileList(ctx, api.FileListRequest{
		ReleaseName: candidate.ReleaseName,
		Category:    category,
		FileHash:    fileHash,
		Entries:     item.entries,
	})
	if err != nil {
		return *r.fail(candidate, item.artifact, item.key, item.fingerprint, err)
	}
	artifact := artifactFromResponse(item.artifact, response)
	if recordErr := r.record(candidate, item.key, item.fingerprint, artifact, response, nil); recordErr != nil {
		return ArtifactResult{Artifact: item.artifact, Status: StatusFailed, Detail: r.tr.T("app.record_failed", recordErr)}
	}
	return artifact
}

func (r *Runner) fail(candidate release.Candidate, artifactName, key, fingerprint string, cause error) *ArtifactResult {
	detail := cause.Error()
	if !r.dryRun && !errors.Is(cause, context.Canceled) {
		now := r.now().UTC()
		attempts := 1
		if existing, ok := r.store.Failure(candidate.ReleaseDir, key); ok {
			if fingerprint == "" || existing.Fingerprint == "" || existing.Fingerprint == fingerprint {
				attempts = existing.Attempts + 1
			}
		}
		nextAttempt := now.Add(r.failureBackoff(attempts))
		if recordErr := r.store.RecordFailure(candidate.ReleaseDir, candidate.ReleaseName, key, state.Failure{
			Attempts:      attempts,
			NextAttemptAt: nextAttempt,
			LastError:     detail,
			Fingerprint:   fingerprint,
			UpdatedAt:     now,
		}); recordErr != nil {
			detail += r.tr.T("app.record_error_suffix", recordErr.Error())
		}
	}
	return &ArtifactResult{Artifact: artifactName, Status: StatusFailed, Detail: detail, AuthError: isAuthError(cause)}
}

func (r *Runner) backoff(releaseDir, key, fingerprint string) (state.Failure, bool) {
	if r.force {
		return state.Failure{}, false
	}
	failure, ok := r.store.Failure(releaseDir, key)
	if !ok {
		return state.Failure{}, false
	}
	if fingerprint != "" && failure.Fingerprint != "" && failure.Fingerprint != fingerprint {
		return state.Failure{}, false
	}
	if r.now().Before(failure.NextAttemptAt) {
		return failure, true
	}
	return state.Failure{}, false
}

func (r *Runner) failureBackoff(attempts int) time.Duration {
	initial := time.Duration(r.cfg.FailureBackoffInitialMinutes) * time.Minute
	maxDelay := time.Duration(r.cfg.FailureBackoffMaxMinutes) * time.Minute
	if initial <= 0 {
		return 0
	}
	if maxDelay < initial {
		maxDelay = initial
	}
	delay := initial
	for i := 1; i < attempts && delay < maxDelay; i++ {
		delay *= 2
	}
	if delay > maxDelay {
		delay = maxDelay
	}
	return delay
}

func (r *Runner) fileHash(candidate release.Candidate, needed bool) (string, []string) {
	if !r.cfg.ComputeFileHash || !needed {
		return "", nil
	}
	if candidate.MainFile == "" {
		return "", []string{r.tr.T("app.hash_no_main")}
	}
	if r.dryRun {
		return "", []string{r.tr.T("app.hash_dry", filepath.Base(candidate.MainFile))}
	}
	source, err := fileSource(candidate.MainFile)
	if err != nil {
		return "", []string{r.tr.T("app.hash_skipped", err.Error())}
	}
	if !r.force {
		if cached, ok := r.store.Hash(candidate.ReleaseDir); ok && sameSource(cached.Source, source) && len(cached.Hash) == 64 {
			return cached.Hash, nil
		}
	}
	value, err := r.hashFile(candidate.MainFile, r.cfg.MaxHashFileSizeBytes)
	if err != nil {
		return "", []string{r.tr.T("app.hash_skipped", err.Error())}
	}
	if value.Skipped {
		return "", []string{r.tr.T("app.hash_skipped", value.Reason)}
	}
	if recordErr := r.store.RecordHash(candidate.ReleaseDir, candidate.ReleaseName, state.HashCache{
		Source:    source,
		Hash:      value.Hash,
		UpdatedAt: r.now().UTC(),
	}); recordErr != nil {
		return value.Hash, []string{r.tr.T("app.hash_cache_failed", recordErr.Error())}
	}
	return value.Hash, nil
}

func (r *Runner) record(candidate release.Candidate, key, fingerprint string, artifact ArtifactResult, response api.Result, source *state.Source) error {
	return r.store.Record(candidate.ReleaseDir, candidate.ReleaseName, key, state.Artifact{
		Fingerprint: fingerprint,
		Result:      string(artifact.Status),
		UpdatedAt:   r.now().UTC(),
		Detail:      response.Detail,
		Source:      source,
	})
}

func (r *Runner) resolveMediaInfo() (string, error) {
	if !r.mediaInfoChecked {
		r.mediaInfoChecked = true
		r.mediaInfoBinary, r.mediaInfoErr = mediainfo.FindBinary(r.cfg.MediaInfoPath)
	}
	return r.mediaInfoBinary, r.mediaInfoErr
}

func (r *Runner) category(candidate release.Candidate) string {
	relative, err := filepath.Rel(candidate.ScanRoot, candidate.ReleaseDir)
	if err != nil {
		relative = candidate.ReleaseName
	}
	return r.cfg.ResolveCategory(relative, candidate.ReleaseName)
}

func (r *Runner) logArtifact(releaseName string, artifact ArtifactResult) {
	switch artifact.Status {
	case StatusFailed:
		if artifact.AuthError {
			r.log.Error(r.tr.T("app.log.artifact_auth"), "release", releaseName, "artifact", artifact.Artifact, "detail", artifact.Detail)
			return
		}
		r.log.Error(r.tr.T("app.log.artifact_failed"), "release", releaseName, "artifact", artifact.Artifact, "detail", artifact.Detail)
	case StatusRejected:
		r.log.Warn(r.tr.T("app.log.artifact_rejected"), "release", releaseName, "artifact", artifact.Artifact, "detail", artifact.Detail)
	case StatusDuplicate:
		r.log.Info(r.tr.T("app.log.artifact_duplicate"), "release", releaseName, "artifact", artifact.Artifact, "detail", artifact.Detail)
	case StatusUploaded:
		r.log.Info(r.tr.T("app.log.artifact_uploaded"), "release", releaseName, "artifact", artifact.Artifact, "detail", artifact.Detail)
	default:
		r.log.Debug(r.tr.T("app.log.artifact_skipped"), "release", releaseName, "artifact", artifact.Artifact, "detail", artifact.Detail)
	}
}

func artifactFromResponse(name string, response api.Result) ArtifactResult {
	status := StatusUploaded
	if response.Outcome == api.OutcomeDuplicate {
		status = StatusDuplicate
	} else if strings.EqualFold(response.Status, "Rejected") {
		status = StatusRejected
	}
	return ArtifactResult{Artifact: name, Status: status, Detail: response.Detail}
}

func skippedResult(name, detail string) *ArtifactResult {
	return &ArtifactResult{Artifact: name, Status: StatusSkipped, Detail: detail}
}

func plannedResult(name, detail string) *ArtifactResult {
	return &ArtifactResult{Artifact: name, Status: StatusPlanned, Detail: detail}
}

func backoffResult(tr *i18n.Translator, name string, failure state.Failure) *ArtifactResult {
	detail := tr.T("app.retry_deferred", failure.NextAttemptAt.Local().Format("2006-01-02 15:04:05"), failure.Attempts)
	if failure.LastError != "" {
		detail += ": " + truncateDetail(failure.LastError, 180)
	}
	detail += ")"
	return &ArtifactResult{Artifact: name, Status: StatusSkipped, Detail: detail}
}

func fileSource(path string) (state.Source, error) {
	info, err := os.Stat(path)
	if err != nil {
		return state.Source{}, err
	}
	return state.Source{Path: path, Size: info.Size(), ModTimeNS: info.ModTime().UnixNano()}, nil
}

func sourceFingerprint(source state.Source) string {
	return fmt.Sprintf("%s|%d|%d", source.Path, source.Size, source.ModTimeNS)
}

func sameSource(a, b state.Source) bool {
	return a.Path == b.Path && a.Size == b.Size && a.ModTimeNS == b.ModTimeNS
}

func isAuthError(err error) bool {
	var apiErr *api.APIError
	return errors.As(err, &apiErr) && apiErr.Kind == api.KindAuth
}

func fileListExclusions(cfg *config.Config) []string {
	paths := []string{cfg.StateFile, cfg.StateFile + ".lock"}
	if cfg.StatusFile != "" {
		paths = append(paths, cfg.StatusFile)
	}
	if cfg.LogFile != "" {
		paths = append(paths, cfg.LogFile)
		for index := 1; index <= cfg.LogMaxBackups; index++ {
			paths = append(paths, fmt.Sprintf("%s.%d", cfg.LogFile, index))
		}
	}
	if cfg.Path() != "" {
		paths = append(paths, cfg.Path())
	}
	if cfg.APIKeyFile != "" {
		paths = append(paths, cfg.APIKeyFile)
	}
	return paths
}

func toolPathWarnings(cfg *config.Config) []string {
	return toolPathWarningsLocalized(cfg, i18n.New(i18n.English))
}

func toolPathWarningsLocalized(cfg *config.Config, tr *i18n.Translator) []string {
	var warnings []string
	seen := map[string]bool{}
	type toolPath struct {
		name string
		path string
	}
	toolPaths := []toolPath{
		{"state_file", cfg.StateFile},
		{"status_file", cfg.StatusFile},
		{"log_file", cfg.LogFile},
		{"config_file", cfg.Path()},
		{"api_key_file", cfg.APIKeyFile},
	}
	for _, folder := range cfg.ScanFolders {
		root, err := filepath.Abs(folder)
		if err != nil {
			continue
		}
		for _, item := range toolPaths {
			if strings.TrimSpace(item.path) == "" {
				continue
			}
			abs, err := filepath.Abs(item.path)
			if err != nil || !isWithin(root, abs) {
				continue
			}
			warning := tr.T("app.tool_file_warning", item.name, item.path, folder)
			if !seen[warning] {
				seen[warning] = true
				warnings = append(warnings, warning)
			}
		}
	}
	return warnings
}

func isWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))
}

func (r *Runner) entryCountLabel(count int) string {
	if count == 1 {
		return r.tr.T("app.entry_one")
	}
	return r.tr.T("app.entry_many", count)
}

func truncateDetail(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}

func (r *Runner) finish(summary Summary, mode string, notify bool) {
	r.print(summary, mode)
	if r.dryRun {
		return
	}
	report := summary.Report(mode, r.dryRun, r.now())
	if r.cfg.StatusFile != "" {
		if err := writeJSONAtomic(r.cfg.StatusFile, report); err != nil {
			r.log.Warn(r.tr.T("app.log.status_write"), "path", r.cfg.StatusFile, "error", err)
		}
	}
	if notify && r.notifier != nil {
		if err := r.notifier.Send(report); err != nil {
			r.log.Warn(r.tr.T("app.log.webhook"), "error", err)
		}
	}
}

func (r *Runner) print(summary Summary, mode string) {
	if r.jsonOutput {
		data, err := json.Marshal(summary.Report(mode, r.dryRun, r.now()))
		if err != nil {
			r.log.Error(r.tr.T("app.log.json_encode"), "error", err)
			return
		}
		fmt.Fprintln(r.out, string(data))
		return
	}
	p := ui.Detect(r.out)
	if len(summary.RootErrors) > 0 {
		p.Section(r.tr.T("app.root_errors"))
		for _, rootErr := range summary.RootErrors {
			p.Bullet(rootErr)
		}
	}
	if len(summary.SkippedNFOs) > 0 {
		p.Section(r.tr.T("app.skipped_nfos"))
		skips := append([]release.Skip(nil), summary.SkippedNFOs...)
		sort.Slice(skips, func(i, j int) bool { return skips[i].Path < skips[j].Path })
		for _, skip := range skips {
			p.Bullet(skip.Path + ": " + skip.Reason)
		}
	}
	for _, result := range summary.Releases {
		p.Section(r.tr.T("app.release", result.Name))
		rows := make([][]string, 0, len(result.Artifacts))
		for _, artifact := range result.Artifacts {
			rows = append(rows, []string{artifact.Artifact, r.statusText(artifact.Status), strings.TrimSpace(artifact.Detail)})
		}
		p.Table([]string{r.tr.T("app.table.upload"), r.tr.T("app.table.status"), r.tr.T("app.table.detail")}, rows, []bool{false, false, false})
		for _, note := range result.Notes {
			p.Bullet(note)
		}
	}
	p.Section(r.tr.T("app.summary"))
	p.Label(r.tr.T("app.found"), r.tr.T("app.found_value", summary.FoundNFOs, summary.ValidReleases))
	p.Label(r.tr.T("app.result"), r.tr.T("app.result_counts",
		summary.Uploaded, summary.Duplicates, summary.Rejected, summary.Skipped, summary.Failed))
	if r.dryRun {
		p.Label(r.tr.T("app.planned"), fmt.Sprintf("%d", summary.Planned))
	}
	if summary.PendingRetries > 0 {
		p.Label(r.tr.T("app.pending"), r.tr.T("app.pending_value", summary.PendingRetries))
	}
	switch {
	case summary.Failed > 0 || len(summary.RootErrors) > 0:
		p.Error(r.tr.T("app.result_failed"))
	case r.dryRun:
		p.Info(r.tr.T("app.result_dryrun"))
	case summary.PendingRetries > 0:
		p.Warning(r.tr.T("app.result_pending"))
	case summary.Rejected > 0:
		p.Warning(r.tr.T("app.result_rejected", summary.Rejected))
	default:
		p.Success(r.tr.T("app.result_ok"))
	}
}

func (r *Runner) statusText(status Status) string {
	switch status {
	case StatusUploaded:
		return r.tr.T("status.uploaded")
	case StatusDuplicate:
		return r.tr.T("status.duplicate")
	case StatusRejected:
		return r.tr.T("status.rejected")
	case StatusSkipped:
		return r.tr.T("status.skipped")
	case StatusFailed:
		return r.tr.T("status.failed")
	case StatusPlanned:
		return r.tr.T("status.planned")
	default:
		return string(status)
	}
}
