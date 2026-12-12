package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"crowdnfo-cli/internal/app"
	"crowdnfo-cli/internal/config"
	"crowdnfo-cli/internal/dashboard"
	"crowdnfo-cli/internal/logging"
	"crowdnfo-cli/internal/runlock"
	"crowdnfo-cli/internal/secret"
	"crowdnfo-cli/internal/setup"
	"crowdnfo-cli/internal/state"
)

var (
	version   = "1.2.3"
	commit    = "dev"
	buildTime = "unknown"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
	exitAuth    = 3
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return exitUsage
	}
	switch args[0] {
	case "scan":
		return runScan(args[1:], stdout, stderr)
	case "watch":
		return runWatch(args[1:], stdout, stderr)
	case "setup":
		return runSetup(args[1:], stdout, stderr)
	case "dashboard":
		return runDashboard("dashboard", args[1:], stdout, stderr)
	case "stats":
		return runDashboard("stats", args[1:], stdout, stderr)
	case "state":
		return runState(args[1:], stdout, stderr)
	case "version", "--version", "-version":
		fmt.Fprintln(stdout, versionString())
		return exitOK
	case "help", "-h", "--help":
		usage(stdout)
		return exitOK
	default:
		fmt.Fprintf(stderr, "unbekannter Befehl %q\n\n", args[0])
		usage(stderr)
		return exitUsage
	}
}

type folderList []string

func (f *folderList) String() string { return strings.Join(*f, ", ") }

func (f *folderList) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("folder must not be empty")
	}
	*f = append(*f, value)
	return nil
}

func runScan(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	var folders folderList
	flags.Var(&folders, "folder", "Scan-Ordner (mehrfach angebbar, überschreibt scan_folders)")
	dryRun := flags.Bool("dry-run", false, "nur anzeigen, was hochgeladen würde")
	force := flags.Bool("force", false, "lokalen Status und Fehler-Backoff ignorieren")
	jsonOutput := flags.Bool("json", false, "JSON-Zusammenfassung ausgeben")
	verbose := flags.Bool("verbose", false, "Debug-Logging")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, err := loadConfig(*configPath, folders)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}

	logger, closeLogger, err := newLogger(cfg, *verbose, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	defer closeLogger()
	for _, warning := range cfg.Warnings() {
		logger.Warn(warning)
	}

	ctx, stop := signalContext()
	defer stop()

	var lock *runlock.Lock
	if !*dryRun {
		lock, err = runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
		if err != nil {
			logger.Error("lock konnte nicht erworben werden", "error", err)
			return exitFailure
		}
		defer lock.Release()
	}

	runner, warnings, err := app.New(app.Options{
		Config:  cfg,
		Logger:  logger,
		Out:     stdout,
		DryRun:  *dryRun,
		Force:   *force,
		JSON:    *jsonOutput,
		Version: version,
	})
	for _, warning := range warnings {
		logger.Warn(warning)
	}
	if err != nil {
		logger.Error("Start fehlgeschlagen", "error", err)
		return exitFailure
	}

	summary, err := runner.Scan(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return exitOK
		}
		logger.Error("Scan fehlgeschlagen", "error", err)
		return exitFailure
	}
	if summary.AuthFailed {
		return exitAuth
	}
	if summary.HasFailures() || summary.PendingRetries > 0 || len(summary.RootErrors) > 0 {
		return exitFailure
	}
	return exitOK
}

func runWatch(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("watch", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	var folders folderList
	flags.Var(&folders, "folder", "Scan-Ordner (mehrfach angebbar, überschreibt scan_folders)")
	interval := flags.Duration("interval", 0, "Polling-Intervall (z. B. 60s)")
	jsonOutput := flags.Bool("json", false, "JSON-Zusammenfassung pro Aktivität (JSON Lines)")
	verbose := flags.Bool("verbose", false, "Debug-Logging")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, err := loadConfig(*configPath, folders)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	if *interval > 0 {
		cfg.WatchIntervalSeconds = int(interval.Seconds())
	}
	if cfg.WatchIntervalSeconds < 1 {
		fmt.Fprintln(stderr, "Fehler: das Watch-Intervall muss mindestens 1 Sekunde betragen")
		return exitUsage
	}

	logger, closeLogger, err := newLogger(cfg, *verbose, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	defer closeLogger()
	for _, warning := range cfg.Warnings() {
		logger.Warn(warning)
	}

	ctx, stop := signalContext()
	defer stop()

	lock, err := runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
	if err != nil {
		logger.Error("lock konnte nicht erworben werden", "error", err)
		return exitFailure
	}
	heartbeatDone := make(chan struct{})
	heartbeatStopped := make(chan struct{})
	go heartbeat(lock, logger, heartbeatDone, heartbeatStopped)
	defer func() {
		close(heartbeatDone)
		<-heartbeatStopped
		if releaseErr := lock.Release(); releaseErr != nil {
			logger.Warn("lock konnte nicht freigegeben werden", "error", releaseErr)
		}
	}()

	runner, warnings, err := app.New(app.Options{
		Config:  cfg,
		Logger:  logger,
		Out:     stdout,
		JSON:    *jsonOutput,
		Version: version,
	})
	for _, warning := range warnings {
		logger.Warn(warning)
	}
	if err != nil {
		logger.Error("Start fehlgeschlagen", "error", err)
		return exitFailure
	}

	logger.Info("watch mode started", "interval", time.Duration(cfg.WatchIntervalSeconds)*time.Second, "folders", cfg.ScanFolders)
	summary, err := runner.Watch(ctx, time.Duration(cfg.WatchIntervalSeconds)*time.Second)
	if err != nil {
		logger.Error("Watch-Modus beendet", "error", err)
		return exitFailure
	}
	logger.Info("watch mode stopped")
	if summary.AuthFailed {
		return exitAuth
	}
	if summary.HasFailures() || summary.PendingRetries > 0 {
		return exitFailure
	}
	return exitOK
}

func runSetup(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	nonInteractive := flags.Bool("non-interactive", false, "keine Eingaben lesen; nur die vorhandene Konfiguration prüfen")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	interactive := !*nonInteractive && stdinIsTerminal()
	_, err := setup.Run(setup.Options{
		ConfigPath:  *configPath,
		In:          os.Stdin,
		Out:         stdout,
		Interactive: interactive,
		SecretReader: func() (string, error) {
			return secret.ReadPassword(os.Stdin)
		},
	})
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	return exitOK
}

func runDashboard(name string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	jsonOutput := flags.Bool("json", false, "Statistiken als JSON ausgeben")
	limit := flags.Int("limit", 5, "maximale Anzahl Releases und Wiederholungen in der Übersicht")
	noInteractive := flags.Bool("no-interactive", false, "kein Textmenü anzeigen, nur die Übersicht ausgeben")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if *limit < 1 {
		fmt.Fprintln(stderr, "Fehler: --limit muss mindestens 1 sein")
		return exitUsage
	}

	cfg, err := openStateConfig(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	interactive := !*jsonOutput && !*noInteractive && stdinIsTerminal()
	err = dashboard.Run(dashboard.CommandOptions{
		Options: dashboard.Options{
			StatePath:   cfg.StateFile,
			StatusPath:  cfg.StatusFile,
			LockPath:    cfg.StateFile + ".lock",
			Limit:       *limit,
			RedactPaths: dashboardRedactPaths(cfg, *configPath),
		},
		Out:         stdout,
		In:          os.Stdin,
		JSON:        *jsonOutput,
		Interactive: interactive,
	})
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitFailure
	}
	return exitOK
}

func dashboardRedactPaths(cfg *config.Config, configPath string) []string {
	paths := append([]string(nil), cfg.ScanFolders...)
	for _, path := range []string{cfg.StateFile, cfg.LogFile, cfg.StatusFile, cfg.APIKeyFile, configPath, cfg.Path()} {
		if strings.TrimSpace(path) != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func runState(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Verwendung: crowdnfo-cli state <list|forget|prune> [Optionen]")
		return exitUsage
	}
	switch args[0] {
	case "list":
		return runStateList(args[1:], stdout, stderr)
	case "forget":
		return runStateForget(args[1:], stdout, stderr)
	case "prune":
		return runStatePrune(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, "Verwendung: crowdnfo-cli state <list|forget|prune> [Optionen]\n\n  list    Status anzeigen (--json für JSON)\n  forget  Einen Release-Ordner aus dem Status entfernen\n  prune   Fehlende/alte Einträge entfernen (--missing, --older-than, --dry-run)")
		return exitOK
	default:
		fmt.Fprintf(stderr, "unbekannter state-Befehl %q\n", args[0])
		return exitUsage
	}
}

func runStateList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("state list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	jsonOutput := flags.Bool("json", false, "Status als JSON ausgeben")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, err := openStateConfig(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	store, warnings, err := state.Open(cfg.StateFile)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "Warnung:", warning)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitFailure
	}

	entries := store.Entries()
	if *jsonOutput {
		payload := struct {
			StateFile string                   `json:"state_file"`
			Entries   map[string]state.Release `json:"entries"`
		}{StateFile: cfg.StateFile, Entries: entries}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, "Fehler:", err)
			return exitFailure
		}
		fmt.Fprintln(stdout, string(data))
		return exitOK
	}
	if len(entries) == 0 {
		fmt.Fprintln(stdout, "Kein Verarbeitungsstatus gespeichert.")
		return exitOK
	}
	directories := make([]string, 0, len(entries))
	for dir := range entries {
		directories = append(directories, dir)
	}
	sort.Strings(directories)
	for _, dir := range directories {
		entry := entries[dir]
		fmt.Fprintf(stdout, "%s (%s)\n", dir, entry.ReleaseName)
		names := make([]string, 0, len(entry.Artifacts))
		for name := range entry.Artifacts {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			artifact := entry.Artifacts[name]
			fingerprint := artifact.Fingerprint
			if len(fingerprint) > 12 {
				fingerprint = fingerprint[:12]
			}
			fmt.Fprintf(stdout, "  %-9s %-9s %s  %s\n", name, artifact.Result, artifact.UpdatedAt.Format(time.RFC3339), fingerprint)
		}
		failures := make([]string, 0, len(entry.Failures))
		for name := range entry.Failures {
			failures = append(failures, name)
		}
		sort.Strings(failures)
		for _, name := range failures {
			failure := entry.Failures[name]
			fmt.Fprintf(stdout, "  ! %-9s Versuch %d, nächster Versuch %s: %s\n",
				name, failure.Attempts, failure.NextAttemptAt.Local().Format("2006-01-02 15:04:05"), failure.LastError)
		}
		if entry.HashCache != nil {
			hashValue := entry.HashCache.Hash
			if len(hashValue) > 12 {
				hashValue = hashValue[:12] + "…"
			}
			fmt.Fprintf(stdout, "  Hash      %s  %s\n", hashValue, entry.HashCache.UpdatedAt.Format(time.RFC3339))
		}
	}
	return exitOK
}

func runStateForget(args []string, stdout, stderr io.Writer) int {
	configPath := defaultConfigPath()
	var positional []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprintln(stderr, "Verwendung: crowdnfo-cli state forget <release-ordner> [--config PFAD]")
			return exitOK
		case arg == "--config" || arg == "-config":
			if index+1 >= len(args) {
				fmt.Fprintln(stderr, "Fehler: --config benötigt einen Pfad")
				return exitUsage
			}
			configPath = args[index+1]
			index++
		case strings.HasPrefix(arg, "--config="):
			configPath = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-config="):
			configPath = strings.TrimPrefix(arg, "-config=")
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "unbekannte Option %q\n", arg)
			return exitUsage
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "Verwendung: crowdnfo-cli state forget <release-ordner> [--config PFAD]")
		return exitUsage
	}
	target := positional[0]

	cfg, err := openStateConfig(configPath)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}
	lock, err := runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitFailure
	}
	defer lock.Release()

	store, warnings, err := state.Open(cfg.StateFile)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "Warnung:", warning)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitFailure
	}

	for _, key := range []string{canonicalKey(target), target} {
		removed, err := store.Forget(key)
		if err != nil {
			fmt.Fprintln(stderr, "Fehler:", err)
			return exitFailure
		}
		if removed {
			fmt.Fprintf(stdout, "Status entfernt: %s\n", key)
			return exitOK
		}
	}
	fmt.Fprintf(stderr, "Kein Status-Eintrag für %s gefunden.\n", target)
	return exitFailure
}

func runStatePrune(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("state prune", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	missing := flags.Bool("missing", false, "Einträge entfernen, deren Release-Ordner fehlt")
	olderThan := flags.String("older-than", "", "Einträge entfernen, die älter sind (z. B. 90d, 12w, 720h)")
	dryRun := flags.Bool("dry-run", false, "nur anzeigen, was entfernt würde")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if !*missing && strings.TrimSpace(*olderThan) == "" {
		fmt.Fprintln(stderr, "Fehler: mindestens --missing oder --older-than angeben")
		return exitUsage
	}
	age, err := parseAge(*olderThan)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}

	cfg, err := openStateConfig(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitUsage
	}

	var lock *runlock.Lock
	if !*dryRun {
		lock, err = runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
		if err != nil {
			fmt.Fprintln(stderr, "Fehler:", err)
			return exitFailure
		}
		defer lock.Release()
	}

	store, warnings, err := state.Open(cfg.StateFile)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "Warnung:", warning)
	}
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitFailure
	}

	now := time.Now()
	match := func(dir string, release state.Release) bool {
		if *missing {
			info, statErr := os.Stat(dir)
			if statErr != nil || !info.IsDir() {
				return true
			}
		}
		if age > 0 {
			last := release.LastActivity()
			if last.IsZero() || last.Before(now.Add(-age)) {
				return true
			}
		}
		return false
	}

	if *dryRun {
		directories := make([]string, 0)
		for dir, release := range store.Entries() {
			if match(dir, release) {
				directories = append(directories, dir)
			}
		}
		sort.Strings(directories)
		for _, dir := range directories {
			fmt.Fprintf(stdout, "würde entfernen: %s\n", dir)
		}
		fmt.Fprintf(stdout, "Entfernbare Einträge: %d\n", len(directories))
		return exitOK
	}

	removed, err := store.Prune(match)
	if err != nil {
		fmt.Fprintln(stderr, "Fehler:", err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "Entfernt: %d Einträge\n", removed)
	return exitOK
}

func openStateConfig(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	if err := cfg.ResolvePaths(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func canonicalKey(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

func parseAge(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	if strings.HasSuffix(value, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(value, "d"))
		if err != nil || days < 0 {
			return 0, fmt.Errorf("invalid age %q", value)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	if strings.HasSuffix(value, "w") {
		weeks, err := strconv.Atoi(strings.TrimSuffix(value, "w"))
		if err != nil || weeks < 0 {
			return 0, fmt.Errorf("invalid age %q", value)
		}
		return time.Duration(weeks) * 7 * 24 * time.Hour, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid age %q: %w", value, err)
	}
	if duration < 0 {
		return 0, fmt.Errorf("invalid age %q", value)
	}
	return duration, nil
}

func loadConfig(path string, folders folderList) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		if os.IsNotExist(err) && len(folders) > 0 {
			cfg = config.Defaults()
			if wd, wdErr := os.Getwd(); wdErr == nil {
				_ = cfg.SetBaseDir(wd)
			}
		} else {
			return nil, err
		}
	}
	if len(folders) > 0 {
		cfg.ScanFolders = append([]string(nil), folders...)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func newLogger(cfg *config.Config, verbose bool, console io.Writer) (*slog.Logger, func(), error) {
	writers := []io.Writer{console}
	closer := func() {}
	if cfg.LogFile != "" {
		rotating, err := logging.NewRotatingWriter(cfg.LogFile, cfg.LogMaxSizeBytes, cfg.LogMaxBackups)
		if err != nil {
			return nil, nil, err
		}
		writers = append(writers, rotating)
		closer = func() { _ = rotating.Close() }
	}
	logger := logging.NewLogger(io.MultiWriter(writers...), verbose)
	return logger, closer, nil
}

func heartbeat(lock *runlock.Lock, logger *slog.Logger, done <-chan struct{}, stopped chan<- struct{}) {
	defer close(stopped)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := lock.Refresh(); err != nil {
				logger.Warn("lock heartbeat failed", "error", err)
			}
		}
	}
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func defaultConfigPath() string {
	if value := strings.TrimSpace(os.Getenv("CROWDNFO_CLI_CONFIG")); value != "" {
		return value
	}
	return "crowdnfo-cli.json"
}

func versionString() string {
	line := "crowdnfo-cli " + version
	var details []string
	if strings.TrimSpace(commit) != "" && commit != "dev" {
		details = append(details, "commit "+commit)
	}
	if strings.TrimSpace(buildTime) != "" && buildTime != "unknown" {
		details = append(details, "built "+buildTime)
	}
	if len(details) > 0 {
		line += " (" + strings.Join(details, ", ") + ")"
	}
	return line
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func usage(writer io.Writer) {
	fmt.Fprintln(writer, `crowdnfo-cli <Befehl> [Optionen]

Befehle:
  scan       Einmaliger Scan der konfigurierten Ordner und Upload zu CrowdNFO
  watch      Dauerhafter Überwachungsmodus für unbeaufsichtigten Betrieb
  setup      Interaktive Ersteinrichtung (Konfiguration und API-Key)
  dashboard  Upload-Statistiken, letzte Releases und offene Wiederholungen
  stats      Alias für dashboard
  state      Verarbeitungsstatus (list, forget, prune)
  version    Version anzeigen

Beispiele:
  crowdnfo-cli setup
  crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json
  crowdnfo-cli scan --dry-run
  crowdnfo-cli scan --config /etc/crowdnfo-cli/config.json
  crowdnfo-cli scan --json
  crowdnfo-cli watch --interval 60s
  crowdnfo-cli dashboard
  crowdnfo-cli dashboard --json
  crowdnfo-cli stats --limit 10
  crowdnfo-cli state list --config /etc/crowdnfo-cli/config.json
  crowdnfo-cli state forget /data/downloads/Release.Name
  crowdnfo-cli state prune --missing --dry-run

Optionen:
  --config PFAD       Konfigurationsdatei (Standard: ./crowdnfo-cli.json oder $CROWDNFO_CLI_CONFIG)
  --folder PFAD       Scan-Ordner, mehrfach angebbar
  --verbose           Debug-Logging
  --dry-run           Nur scannen, keine Uploads (nur bei scan)
  --force             Lokalen Status/Backoff ignorieren (nur bei scan)
  --json              Maschinenlesbare JSON-Zusammenfassung (scan, watch, state list, dashboard)
  --interval          Polling-Intervall im Watch-Modus
  --limit N           Anzahl Releases/Retries in dashboard/stats (Standard: 5)
  --non-interactive   Keine Eingaben lesen, nur vorhandene Konfiguration prüfen (nur bei setup)
  --no-interactive    Kein Textmenü anzeigen (nur bei dashboard/stats)`)
}
