package main

import (
	"bufio"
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
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/logging"
	"crowdnfo-cli/internal/runlock"
	"crowdnfo-cli/internal/secret"
	"crowdnfo-cli/internal/setup"
	"crowdnfo-cli/internal/state"
	"crowdnfo-cli/internal/ui"
)

var (
	version   = "1.4.2"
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
	globalLang, rest, err := takeLeadingLanguage(args)
	if err != nil {
		return languageError(stderr, err)
	}
	args = rest
	if globalLang != "" {
		if _, ok := i18n.Parse(globalLang); !ok {
			return languageError(stderr, fmt.Errorf("%s", globalLang))
		}
		if len(args) == 0 {
			return runStart([]string{"--lang", globalLang}, stdout, stderr)
		}
		if args[0] == "-h" || args[0] == "--help" {
			return runHelp([]string{"--lang", globalLang}, stdout, stderr)
		}
		args = append(args, "--lang", globalLang)
	}
	if len(args) == 0 {
		return runStart(nil, stdout, stderr)
	}
	switch args[0] {
	case "start":
		return runStart(args[1:], stdout, stderr)
	case "scan":
		return runScan(args[1:], stdout, stderr)
	case "watch":
		return runWatch(args[1:], stdout, stderr)
	case "setup":
		return runSetup(args[1:], stdout, stderr)
	case "language", "lang":
		return runLanguage(args[1:], stdout, stderr)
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
		return runHelp(args[1:], stdout, stderr)
	default:
		tr, _, _ := translatorFor(globalLang, nil)
		p := ui.Detect(stderr)
		p.Error(tr.T("main.unknown_command", args[0]))
		fmt.Fprintln(stderr)
		usage(stderr, tr)
		return exitUsage
	}
}

func takeLeadingLanguage(args []string) (string, []string, error) {
	if len(args) == 0 {
		return "", args, nil
	}
	switch {
	case args[0] == "--lang":
		if len(args) < 2 || strings.TrimSpace(args[1]) == "" {
			return "", nil, fmt.Errorf("--lang requires a value")
		}
		return args[1], args[2:], nil
	case strings.HasPrefix(args[0], "--lang="):
		value := strings.TrimPrefix(args[0], "--lang=")
		if strings.TrimSpace(value) == "" {
			return "", nil, fmt.Errorf("--lang requires a value")
		}
		return value, args[1:], nil
	}
	return "", args, nil
}

// runStart is the friendly entry point when no command was given.
func runStart(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("start", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, loadErr := config.Load(*configPath)
	if loadErr != nil && !os.IsNotExist(loadErr) {
		tr, _, resolveErr := translatorFor(*languageFlag, nil)
		if resolveErr != nil {
			return languageError(stderr, resolveErr)
		}
		printConfigProblem(stderr, *configPath, loadErr, tr)
		return exitFailure
	}

	tr, explicit, err := translatorFor(*languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}
	language := tr.Language()
	if os.IsNotExist(loadErr) {
		if !explicit && stdinIsTerminal() {
			language, err = chooseLanguage(os.Stdin, stdout, language)
			if err != nil {
				return exitOK
			}
			tr = i18n.New(language)
		}
		return startWithoutConfig(*configPath, tr, language, stdout, stderr)
	}

	if err := cfg.ResolvePaths(); err != nil {
		printConfigProblem(stderr, *configPath, err, tr)
		return exitFailure
	}
	if err := cfg.ValidateLocalized(tr); err != nil {
		printConfigProblem(stderr, *configPath, err, tr)
		return exitFailure
	}

	if stdinIsTerminal() && !explicit && strings.TrimSpace(cfg.Language) == "" {
		language, err = chooseLanguage(os.Stdin, stdout, language)
		if err != nil {
			return exitOK
		}
		tr = i18n.New(language)
		cfg.Language = language.String()
		if saveErr := config.Save(*configPath, cfg); saveErr != nil {
			ui.Detect(stderr).Warning(tr.T("language.save_failed", saveErr.Error()))
		}
	}

	printStartOverview(stdout, cfg, *configPath, tr)
	return exitOK
}

func startWithoutConfig(configPath string, tr *i18n.Translator, language i18n.Language, stdout, stderr io.Writer) int {
	p := ui.Detect(stdout)
	p.Heading("CrowdNFO CLI")
	p.Info(tr.T("start.welcome"))
	p.Section(tr.T("start.first_steps"))
	p.Bullet(tr.T("start.no_config"))
	p.Bullet(tr.T("start.setup_desc"))
	if !stdinIsTerminal() {
		p.Section(tr.T("start.setup_section"))
		p.Info(tr.T("start.setup_command"))
		p.Muted(tr.T("start.terminal"))
		return exitOK
	}
	fmt.Fprintln(stdout)
	yes, err := askConfirmation(os.Stdin, stdout, tr, tr.T("start.setup_prompt"), true)
	if err != nil {
		p.Section(tr.T("start.setup_section"))
		p.Info(tr.T("start.setup_command"))
		p.Muted(tr.T("start.terminal"))
		return exitOK
	}
	if !yes {
		p.Section(tr.T("start.later"))
		p.Info(tr.T("start.setup_command"))
		return exitOK
	}
	return runSetup([]string{"--config", configPath, "--lang", language.String()}, stdout, stderr)
}

func printStartOverview(stdout io.Writer, cfg *config.Config, configPath string, tr *i18n.Translator) {
	p := ui.Detect(stdout)
	overview, err := dashboard.Build(dashboard.Options{
		StatePath:   cfg.StateFile,
		StatusPath:  cfg.StatusFile,
		LockPath:    cfg.StateFile + ".lock",
		Limit:       5,
		RedactPaths: dashboardRedactPaths(cfg, configPath),
		Language:    tr.Language(),
	})
	if err != nil {
		p.Error(tr.T("start.overview_failed", err.Error()))
		p.Info(tr.T("config.check.setup", configPath))
		return
	}
	dashboard.WriteTextLocalized(stdout, overview, ui.ColorSupported(stdout), tr)

	p.Section(tr.T("start.system"))
	p.Label(tr.T("start.config_label"), tr.T("start.config_found"))
	p.Label(tr.T("start.api"), cfg.APIBaseURL)
	p.Label(tr.T("start.connection"), tr.T("start.unchecked"))
	if _, _, err := cfg.ResolveAPIKey(); err != nil {
		p.Warning(tr.T("start.key_missing"))
	} else {
		p.Success(tr.T("start.key_present"))
	}
	p.Muted(tr.T("start.key_note"))
	for _, warning := range cfg.WarningsLocalized(tr) {
		p.Warning(warning)
	}

	suffix := configSuffix(configPath)
	p.Section(tr.T("start.commands"))
	p.Table(
		[]string{tr.T("start.table.command"), tr.T("start.table.purpose")},
		[][]string{
			{"scan --dry-run" + suffix, tr.T("start.action.dryrun")},
			{"scan" + suffix, tr.T("start.action.scan")},
			{"watch" + suffix, tr.T("start.action.watch")},
			{"dashboard" + suffix, tr.T("start.action.dash")},
			{"setup --config \"" + configPath + "\"", tr.T("start.action.setup")},
			{"language --config \"" + configPath + "\"", tr.T("language.action")},
		},
		[]bool{false, false},
	)
}

func configSuffix(configPath string) string {
	if filepath.Clean(configPath) == filepath.Clean(defaultConfigPath()) {
		return ""
	}
	return " --config \"" + configPath + "\""
}

func translatorFor(languageFlag string, cfg *config.Config) (*i18n.Translator, bool, error) {
	configured := ""
	if cfg != nil {
		configured = cfg.Language
	}
	language, explicit, err := i18n.Resolve(languageFlag, os.Getenv("CROWDNFO_LANG"), configured)
	if err != nil {
		return i18n.New(i18n.Default), true, err
	}
	return i18n.New(language), explicit, nil
}

func languageError(writer io.Writer, err error) int {
	ui.Detect(writer).Error(i18n.New(i18n.Default).T("language.invalid_value", err.Error()))
	return exitUsage
}

func runHelp(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("help", flag.ContinueOnError)
	flags.SetOutput(stderr)
	languageFlag := flags.String("lang", "", "Sprache: de oder en")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	tr, _, err := translatorFor(*languageFlag, nil)
	if err != nil {
		return languageError(stderr, err)
	}
	usage(stdout, tr)
	return exitOK
}

func chooseLanguage(in io.Reader, out io.Writer, current i18n.Language) (i18n.Language, error) {
	reader := bufio.NewReader(in)
	defaultNumber := 1
	if current == i18n.English {
		defaultNumber = 2
	}
	for {
		fmt.Fprintf(out, "%s [%d]: ", i18n.New(i18n.German).T("language.prompt"), defaultNumber)
		line, err := reader.ReadString('\n')
		value := strings.ToLower(strings.TrimSpace(line))
		if err != nil && value == "" {
			return current, err
		}
		switch value {
		case "":
			return current, nil
		case "1", "de", "deutsch", "german":
			return i18n.German, nil
		case "2", "en", "english", "englisch":
			return i18n.English, nil
		default:
			fmt.Fprintln(out, i18n.New(i18n.German).T("language.invalid"))
		}
	}
}

func askConfirmation(in io.Reader, out io.Writer, tr *i18n.Translator, question string, defaultYes bool) (bool, error) {
	suffix := tr.T("common.choice.yes_no")
	if !defaultYes {
		suffix = tr.T("common.choice.yes_no_default_no")
	}
	reader := bufio.NewReader(in)
	for {
		fmt.Fprintf(out, "%s %s: ", question, suffix)
		line, err := reader.ReadString('\n')
		value := strings.ToLower(strings.TrimSpace(line))
		if err != nil && value == "" {
			return false, err
		}
		switch value {
		case "":
			return defaultYes, nil
		case "j", "ja", "y", "yes":
			return true, nil
		case "n", "nein", "no":
			return false, nil
		default:
			fmt.Fprintln(out, "  "+tr.T("common.choice.invalid"))
		}
	}
}

func printConfigProblem(writer io.Writer, configPath string, err error, tr *i18n.Translator) {
	p := ui.Detect(writer)
	if os.IsNotExist(err) {
		p.Heading(tr.T("config.missing.heading"))
		p.Info(tr.T("config.missing.info", configPath))
		p.Bullet(tr.T("config.missing.start"))
		p.Bullet(tr.T("config.missing.other"))
		return
	}
	p.Heading(tr.T("config.check.heading"))
	p.Error(err.Error())
	p.Bullet(tr.T("config.check.setup", configPath))
	p.Bullet(tr.T("config.check.hint"))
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
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, err := loadConfig(*configPath, folders)
	if err != nil {
		tr, _, _ := translatorFor(*languageFlag, nil)
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}
	tr, _, err := translatorFor(*languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}
	if err := cfg.ValidateLocalized(tr); err != nil {
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}

	logger, closeLogger, err := newLogger(cfg, *verbose, stderr)
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitUsage
	}
	defer closeLogger()
	for _, warning := range cfg.WarningsLocalized(tr) {
		logger.Warn(warning)
	}

	ctx, stop := signalContext()
	defer stop()

	var lock *runlock.Lock
	if !*dryRun {
		lock, err = runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
		if err != nil {
			logger.Error(tr.T("main.lock_failed"), "error", err)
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
		Lang:    tr.Language(),
	})
	for _, warning := range warnings {
		logger.Warn(warning)
	}
	if err != nil {
		logger.Error(tr.T("main.start_failed"), "error", err)
		return exitFailure
	}

	summary, err := runner.Scan(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return exitOK
		}
		logger.Error(tr.T("main.scan_failed"), "error", err)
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
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, err := loadConfig(*configPath, folders)
	if err != nil {
		tr, _, _ := translatorFor(*languageFlag, nil)
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}
	tr, _, err := translatorFor(*languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}
	if err := cfg.ValidateLocalized(tr); err != nil {
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}
	if *interval > 0 {
		cfg.WatchIntervalSeconds = int(interval.Seconds())
	}
	if cfg.WatchIntervalSeconds < 1 {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+": "+tr.T("main.interval_invalid"))
		return exitUsage
	}

	logger, closeLogger, err := newLogger(cfg, *verbose, stderr)
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitUsage
	}
	defer closeLogger()
	for _, warning := range cfg.WarningsLocalized(tr) {
		logger.Warn(warning)
	}

	ctx, stop := signalContext()
	defer stop()

	lock, err := runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
	if err != nil {
		logger.Error(tr.T("main.lock_failed"), "error", err)
		return exitFailure
	}
	heartbeatDone := make(chan struct{})
	heartbeatStopped := make(chan struct{})
	go heartbeat(lock, logger, tr, heartbeatDone, heartbeatStopped)
	defer func() {
		close(heartbeatDone)
		<-heartbeatStopped
		if releaseErr := lock.Release(); releaseErr != nil {
			logger.Warn(tr.T("main.lock_release_failed"), "error", releaseErr)
		}
	}()

	runner, warnings, err := app.New(app.Options{
		Config:  cfg,
		Logger:  logger,
		Out:     stdout,
		JSON:    *jsonOutput,
		Version: version,
		Lang:    tr.Language(),
	})
	for _, warning := range warnings {
		logger.Warn(warning)
	}
	if err != nil {
		logger.Error(tr.T("main.start_failed"), "error", err)
		return exitFailure
	}

	logger.Info(tr.T("main.watch_started"), "interval", time.Duration(cfg.WatchIntervalSeconds)*time.Second, "folders", cfg.ScanFolders)
	summary, err := runner.Watch(ctx, time.Duration(cfg.WatchIntervalSeconds)*time.Second)
	if err != nil {
		logger.Error(tr.T("main.watch_failed"), "error", err)
		return exitFailure
	}
	logger.Info(tr.T("main.watch_stopped"))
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
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	interactive := !*nonInteractive && stdinIsTerminal()
	result, err := setup.Run(setup.Options{
		ConfigPath:  *configPath,
		In:          os.Stdin,
		Out:         stdout,
		Interactive: interactive,
		Language:    *languageFlag,
		SecretReader: func() (string, error) {
			return secret.ReadPassword(os.Stdin)
		},
	})
	if err != nil {
		tr, _, resolveErr := translatorFor(*languageFlag, nil)
		if resolveErr != nil {
			return languageError(stderr, resolveErr)
		}
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitUsage
	}
	tr := i18n.New(result.Language)
	if result.Language == "" {
		tr, _, _ = translatorFor(*languageFlag, nil)
	}
	if interactive && result.Saved {
		return offerDryRun(*configPath, tr, stdout, stderr)
	}
	return exitOK
}

func offerDryRun(configPath string, tr *i18n.Translator, stdout, stderr io.Writer) int {
	p := ui.Detect(stdout)
	fmt.Fprintln(stdout)
	yes, err := askConfirmation(os.Stdin, stdout, tr, tr.T("setup.dryrun_prompt"), true)
	if err != nil {
		p.Warning(tr.T("setup.dryrun_skipped", err.Error()))
		return exitOK
	}
	if !yes {
		p.Info(tr.T("setup.dryrun_later", configPath))
		return exitOK
	}
	return runScan([]string{"--config", configPath, "--dry-run", "--lang", tr.Language().String()}, stdout, stderr)
}

func runLanguage(args []string, stdout, stderr io.Writer) int {
	configPath := defaultConfigPath()
	languageFlag := ""
	var positional []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help":
			tr, _, _ := translatorFor(languageFlag, nil)
			fmt.Fprintln(stderr, tr.T("language.usage"))
			return exitOK
		case arg == "--config" || arg == "-config":
			if index+1 >= len(args) {
				tr, _, _ := translatorFor(languageFlag, nil)
				fmt.Fprintln(stderr, tr.T("common.error_prefix")+": "+tr.T("cli.config_needs_path"))
				return exitUsage
			}
			configPath = args[index+1]
			index++
		case arg == "--lang":
			if index+1 >= len(args) {
				return languageError(stderr, fmt.Errorf("--lang requires a value"))
			}
			languageFlag = args[index+1]
			index++
		case strings.HasPrefix(arg, "--config="):
			configPath = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-config="):
			configPath = strings.TrimPrefix(arg, "-config=")
		case strings.HasPrefix(arg, "--lang="):
			languageFlag = strings.TrimPrefix(arg, "--lang=")
		case strings.HasPrefix(arg, "-"):
			tr, _, _ := translatorFor(languageFlag, nil)
			fmt.Fprintf(stderr, "%s %q\n", tr.T("cli.unknown_option"), arg)
			return exitUsage
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) > 1 {
		tr, _, _ := translatorFor(languageFlag, nil)
		fmt.Fprintln(stderr, tr.T("language.usage"))
		return exitUsage
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		tr, _, _ := translatorFor(languageFlag, nil)
		printConfigProblem(stderr, configPath, err, tr)
		return exitUsage
	}
	if err := cfg.ResolvePaths(); err != nil {
		tr, _, _ := translatorFor(languageFlag, cfg)
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitFailure
	}
	tr, _, err := translatorFor(languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}

	language := tr.Language()
	if len(positional) == 0 && stdinIsTerminal() {
		selected, chooseErr := chooseLanguage(os.Stdin, stdout, language)
		if chooseErr != nil {
			fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", chooseErr)
			return exitFailure
		}
		language = selected
	} else if len(positional) == 1 {
		selected, ok := i18n.Parse(positional[0])
		if !ok {
			return languageError(stderr, fmt.Errorf("%s", positional[0]))
		}
		language = selected
	}

	cfg.Language = language.String()
	if err := config.Save(configPath, cfg); err != nil {
		fmt.Fprintln(stderr, tr.T("language.save_failed", err.Error()))
		return exitFailure
	}
	tr = i18n.New(language)
	fmt.Fprintln(stdout, tr.T("language.saved", language.DisplayName()))
	return exitOK
}

func runDashboard(name string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	jsonOutput := flags.Bool("json", false, "Statistiken als JSON ausgeben")
	limit := flags.Int("limit", 5, "maximale Anzahl Releases und Wiederholungen in der Übersicht")
	noInteractive := flags.Bool("no-interactive", false, "kein Textmenü anzeigen, nur die Übersicht ausgeben")
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if *limit < 1 {
		tr, _, _ := translatorFor(*languageFlag, nil)
		fmt.Fprintln(stderr, tr.T("dashboard.limit_invalid"))
		return exitUsage
	}

	cfg, err := openStateConfig(*configPath)
	if err != nil {
		tr, _, _ := translatorFor(*languageFlag, nil)
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}
	tr, _, err := translatorFor(*languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}
	interactive := !*jsonOutput && !*noInteractive && stdinIsTerminal()
	err = dashboard.Run(dashboard.CommandOptions{
		Options: dashboard.Options{
			StatePath:   cfg.StateFile,
			StatusPath:  cfg.StatusFile,
			LockPath:    cfg.StateFile + ".lock",
			Limit:       *limit,
			RedactPaths: dashboardRedactPaths(cfg, *configPath),
			Language:    tr.Language(),
		},
		Out:         stdout,
		In:          os.Stdin,
		JSON:        *jsonOutput,
		Interactive: interactive,
		Color:       ui.ColorSupported(stdout),
		Translator:  tr,
	})
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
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
	tr, _, _ := translatorFor("", nil)
	if len(args) == 0 {
		fmt.Fprintln(stderr, tr.T("state.usage"))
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
		fmt.Fprintln(stdout, tr.T("state.help"))
		return exitOK
	default:
		fmt.Fprintf(stderr, "%s %q\n", tr.T("state.unknown"), args[0])
		return exitUsage
	}
}

func runStateList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("state list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	jsonOutput := flags.Bool("json", false, "Status als JSON ausgeben")
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	cfg, err := openStateConfig(*configPath)
	if err != nil {
		tr, _, _ := translatorFor(*languageFlag, nil)
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}
	tr, _, err := translatorFor(*languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}
	store, warnings, err := state.Open(cfg.StateFile)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, tr.T("common.warning")+":", warning)
	}
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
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
			fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
			return exitFailure
		}
		fmt.Fprintln(stdout, string(data))
		return exitOK
	}
	if len(entries) == 0 {
		fmt.Fprintln(stdout, tr.T("state.list_empty"))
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
			fmt.Fprintf(stdout, "  %s\n", tr.T("state.failure", name, failure.Attempts, failure.NextAttemptAt.Local().Format("2006-01-02 15:04:05"), failure.LastError))
		}
		if entry.HashCache != nil {
			hashValue := entry.HashCache.Hash
			if len(hashValue) > 12 {
				hashValue = hashValue[:12] + "…"
			}
			fmt.Fprintf(stdout, "  %s\n", tr.T("state.hash", hashValue, entry.HashCache.UpdatedAt.Format(time.RFC3339)))
		}
	}
	return exitOK
}

func runStateForget(args []string, stdout, stderr io.Writer) int {
	configPath := defaultConfigPath()
	languageFlag := ""
	var positional []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help":
			tr, _, _ := translatorFor(languageFlag, nil)
			fmt.Fprintln(stderr, tr.T("state.usage_forget"))
			return exitOK
		case arg == "--config" || arg == "-config":
			if index+1 >= len(args) {
				tr, _, _ := translatorFor(languageFlag, nil)
				fmt.Fprintln(stderr, tr.T("common.error_prefix")+": "+tr.T("cli.config_needs_path"))
				return exitUsage
			}
			configPath = args[index+1]
			index++
		case arg == "--lang":
			if index+1 >= len(args) {
				return languageError(stderr, fmt.Errorf("--lang requires a value"))
			}
			languageFlag = args[index+1]
			index++
		case strings.HasPrefix(arg, "--config="):
			configPath = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-config="):
			configPath = strings.TrimPrefix(arg, "-config=")
		case strings.HasPrefix(arg, "--lang="):
			languageFlag = strings.TrimPrefix(arg, "--lang=")
		case strings.HasPrefix(arg, "-"):
			tr, _, _ := translatorFor(languageFlag, nil)
			fmt.Fprintf(stderr, "%s %q\n", tr.T("cli.unknown_option"), arg)
			return exitUsage
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 {
		tr, _, _ := translatorFor(languageFlag, nil)
		fmt.Fprintln(stderr, tr.T("state.usage_forget"))
		return exitUsage
	}
	target := positional[0]

	cfg, err := openStateConfig(configPath)
	if err != nil {
		tr, _, _ := translatorFor(languageFlag, nil)
		printConfigProblem(stderr, configPath, err, tr)
		return exitUsage
	}
	tr, _, err := translatorFor(languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}
	lock, err := runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitFailure
	}
	defer lock.Release()

	store, warnings, err := state.Open(cfg.StateFile)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, tr.T("common.warning")+":", warning)
	}
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitFailure
	}

	for _, key := range []string{canonicalKey(target), target} {
		removed, err := store.Forget(key)
		if err != nil {
			fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
			return exitFailure
		}
		if removed {
			fmt.Fprintf(stdout, "%s: %s\n", tr.T("state.removed"), key)
			return exitOK
		}
	}
	fmt.Fprintf(stderr, "%s: %s\n", tr.T("state.not_found"), target)
	return exitFailure
}

func runStatePrune(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("state prune", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfigPath(), "Pfad zur Konfigurationsdatei")
	missing := flags.Bool("missing", false, "Einträge entfernen, deren Release-Ordner fehlt")
	olderThan := flags.String("older-than", "", "Einträge entfernen, die älter sind (z. B. 90d, 12w, 720h)")
	dryRun := flags.Bool("dry-run", false, "nur anzeigen, was entfernt würde")
	languageFlag := flags.String("lang", "", "Sprache: de oder en (auch CROWDNFO_LANG)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	tr, _, resolveErr := translatorFor(*languageFlag, nil)
	if resolveErr != nil {
		return languageError(stderr, resolveErr)
	}
	if !*missing && strings.TrimSpace(*olderThan) == "" {
		fmt.Fprintln(stderr, tr.T("state.prune_requires_filter"))
		return exitUsage
	}
	age, err := parseAge(*olderThan)
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitUsage
	}

	cfg, err := openStateConfig(*configPath)
	if err != nil {
		printConfigProblem(stderr, *configPath, err, tr)
		return exitUsage
	}
	tr, _, err = translatorFor(*languageFlag, cfg)
	if err != nil {
		return languageError(stderr, err)
	}

	var lock *runlock.Lock
	if !*dryRun {
		lock, err = runlock.Acquire(cfg.StateFile+".lock", 5*time.Minute)
		if err != nil {
			fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
			return exitFailure
		}
		defer lock.Release()
	}

	store, warnings, err := state.Open(cfg.StateFile)
	for _, warning := range warnings {
		fmt.Fprintln(stderr, tr.T("common.warning")+":", warning)
	}
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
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
			fmt.Fprintf(stdout, "%s\n", tr.T("state.prune_would_remove", dir))
		}
		fmt.Fprintf(stdout, "%s\n", tr.T("state.prune_removable", len(directories)))
		return exitOK
	}

	removed, err := store.Prune(match)
	if err != nil {
		fmt.Fprintln(stderr, tr.T("common.error_prefix")+":", err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "%s\n", tr.T("state.prune_removed", removed))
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
	if err := cfg.ResolvePaths(); err != nil {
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

func heartbeat(lock *runlock.Lock, logger *slog.Logger, tr *i18n.Translator, done <-chan struct{}, stopped chan<- struct{}) {
	defer close(stopped)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := lock.Refresh(); err != nil {
				logger.Warn(tr.T("main.lock_refresh_failed"), "error", err)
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
	if value := strings.TrimSpace(os.Getenv("CROWDNFO_NO_INTERACTIVE")); value != "" && value != "0" {
		return false
	}
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func usage(writer io.Writer, tr *i18n.Translator) {
	fmt.Fprintln(writer, tr.T("help.usage"))
}
