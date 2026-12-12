package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crowdnfo-cli/internal/config"
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/ui"
)

var ErrIncomplete = errors.New("setup incomplete")

type Options struct {
	ConfigPath     string
	In             io.Reader
	Out            io.Writer
	Interactive    bool
	Language       string
	SecretReader   func() (string, error)
	TestConnection func(ctx context.Context, baseURL string) error
	Now            func() time.Time
}

type Result struct {
	ConfigPath string
	Saved      bool
	Canceled   bool
	Complete   bool
	Language   i18n.Language
}

type pendingWrite struct {
	path  string
	value string
	write bool
}

type prompter struct {
	reader *bufio.Reader
	out    io.Writer
	secret func() (string, error)
	ui     *ui.Printer
	tr     *i18n.Translator
}

func Run(options Options) (Result, error) {
	path, err := filepath.Abs(options.ConfigPath)
	if err != nil {
		return Result{}, fmt.Errorf("invalid config path %q: %w", options.ConfigPath, err)
	}
	out := options.Out
	if out == nil {
		out = io.Discard
	}
	testConnection := options.TestConnection
	if testConnection == nil {
		testConnection = TestConnection
	}

	cfg, exists, loadErr := load(path)
	if cfg == nil {
		cfg = defaultsFor(path)
	}
	language, explicit, resolveErr := i18n.Resolve(options.Language, os.Getenv("CROWDNFO_LANG"), configuredLanguage(cfg, exists))
	if resolveErr != nil {
		return Result{}, resolveErr
	}
	p := newPrompter(options.In, out, options.SecretReader, i18n.New(language))
	if options.Interactive && !explicit && !exists {
		language, err = p.askLanguage(language)
		if err != nil {
			return promptFailure(out, path, language, err)
		}
		p.tr = i18n.New(language)
	}
	cfg.Language = language.String()
	if !options.Interactive {
		return runNonInteractive(path, cfg, exists, loadErr, out, p.tr)
	}

	tr := p.tr
	p.ui.Heading(tr.T("setup.title"))
	p.ui.Muted(tr.T("setup.intro"))
	fmt.Fprintf(out, "%s\n", tr.T("setup.config_line", path, existingLabel(exists, tr)))
	if loadErr != nil {
		fmt.Fprintf(out, "%s\n", tr.T("setup.unreadable", loadErr))
		fresh, promptErr := p.askYesNo(tr.T("setup.fresh_prompt"), false)
		if promptErr != nil {
			return promptFailure(out, path, language, promptErr)
		}
		if !fresh {
			return canceled(out, path, language)
		}
		cfg = defaultsFor(path)
		cfg.Language = language.String()
	}

	p.ui.Section(tr.T("setup.section.api"))
	pending, err := setupKey(p, cfg, path, out)
	if err != nil {
		return promptFailure(out, path, language, err)
	}
	cfg.APIBaseURL, err = p.ask(tr.T("setup.api_url"), cfg.APIBaseURL, func(value string) error {
		return validateURLLocalized(value, tr)
	})
	if err != nil {
		return promptFailure(out, path, language, err)
	}

	p.ui.Section(tr.T("setup.section.folders"))
	defaultFolders := strings.Join(cfg.ScanFolders, ", ")
	foldersText, err := p.ask(tr.T("setup.folders"), defaultFolders, func(value string) error {
		return validateFolderListLocalized(value, tr)
	})
	if err != nil {
		return promptFailure(out, path, language, err)
	}
	folders, err := normalizeFolders(foldersText, tr)
	if err != nil {
		return Result{Language: language}, err
	}
	cfg.ScanFolders = folders

	p.ui.Section(tr.T("setup.section.uploads"))
	if err := askUploadTypes(p, cfg); err != nil {
		return promptFailure(out, path, language, err)
	}

	p.ui.Section(tr.T("setup.section.options"))
	cfg.Category, err = p.ask(tr.T("setup.category", strings.Join(config.Categories(), ", ")), cfg.Category, func(value string) error {
		return validateCategoryLocalized(value, tr)
	})
	if err != nil {
		return promptFailure(out, path, language, err)
	}

	if cfg.UploadMediaInfo {
		cfg.MediaInfoPath, err = p.ask(tr.T("setup.mediainfo_path"), cfg.MediaInfoPath, func(value string) error {
			return validateMediaInfoPathLocalized(value, tr)
		})
		if err != nil {
			return promptFailure(out, path, language, err)
		}
		if cfg.MediaInfoPath == "" {
			if found, lookErr := exec.LookPath("mediainfo"); lookErr == nil {
				p.ui.Bullet(tr.T("setup.mediainfo_found", found))
			} else {
				p.ui.Warning(tr.T("setup.mediainfo_missing"))
			}
		}
	}

	cfg.ComputeFileHash, err = p.askYesNo(tr.T("setup.hash_prompt"), cfg.ComputeFileHash)
	if err != nil {
		return promptFailure(out, path, language, err)
	}
	if cfg.ComputeFileHash {
		cfg.MaxHashFileSizeBytes, err = p.askSize(tr.T("setup.hash_limit"), cfg.MaxHashFileSizeBytes)
		if err != nil {
			return promptFailure(out, path, language, err)
		}
	}

	advanced, err := p.askYesNo(tr.T("setup.advanced_prompt"), false)
	if err != nil {
		return promptFailure(out, path, language, err)
	}
	if advanced {
		cfg.WatchIntervalSeconds, err = p.askInt(tr.T("setup.watch_interval"), cfg.WatchIntervalSeconds, 1)
		if err != nil {
			return promptFailure(out, path, language, err)
		}
		cfg.FileStableSeconds, err = p.askInt(tr.T("setup.stable_seconds"), cfg.FileStableSeconds, 0)
		if err != nil {
			return promptFailure(out, path, language, err)
		}
		statusEnabled, err := p.askYesNo(tr.T("setup.status_prompt"), cfg.StatusFile != "")
		if err != nil {
			return promptFailure(out, path, language, err)
		}
		if statusEnabled {
			defaultStatus := cfg.StatusFile
			if defaultStatus == "" {
				defaultStatus = filepath.Join(filepath.Dir(path), "status.json")
			}
			cfg.StatusFile, err = p.ask(tr.T("setup.status_path"), defaultStatus, func(value string) error {
				return validateNonEmptyLocalized(value, tr)
			})
			if err != nil {
				return promptFailure(out, path, language, err)
			}
			cfg.StatusFile = configRelative(path, cfg.StatusFile)
		} else {
			cfg.StatusFile = ""
		}
	}

	cfg.APIKey = ""
	if err := cfg.ValidateLocalized(tr); err != nil {
		return Result{Language: language}, fmt.Errorf(tr.T("setup.validation_failed"), err)
	}
	if err := cfg.ResolvePaths(); err != nil {
		return Result{Language: language}, fmt.Errorf(tr.T("setup.path_failed"), err)
	}
	p.ui.Section(tr.T("setup.section.summary"))
	printSummary(out, cfg, path, pending, tr)

	testNow, err := p.askYesNo(tr.T("setup.test_prompt"), true)
	if err != nil {
		return promptFailure(out, path, language, err)
	}
	if testNow {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		connErr := testConnection(ctx, cfg.APIBaseURL)
		cancel()
		if connErr != nil {
			p.ui.Warning(tr.T("setup.test_failed", connErr))
			p.ui.Muted(tr.T("setup.test_save_anyway"))
		} else {
			p.ui.Success(tr.T("setup.test_ok"))
		}
	}

	overwrite := fileExists(path)
	question := tr.T("setup.save_prompt")
	defaultYes := true
	if overwrite {
		question = tr.T("setup.overwrite_prompt")
		defaultYes = false
	}
	confirmed, err := p.askYesNo(question, defaultYes)
	if err != nil {
		return promptFailure(out, path, language, err)
	}
	if !confirmed {
		return canceled(out, path, language)
	}

	if pending.write {
		if err := writeSecretFile(pending.path, pending.value); err != nil {
			return Result{Language: language}, fmt.Errorf(tr.T("setup.key_write_failed"), err)
		}
	}
	if err := config.Save(path, cfg); err != nil {
		return Result{Language: language}, fmt.Errorf(tr.T("setup.save_failed"), err)
	}

	fmt.Fprintf(out, "\n%s\n", tr.T("setup.saved", path))
	printNextSteps(out, path, tr)
	return Result{ConfigPath: path, Saved: true, Language: language}, nil
}

func runNonInteractive(path string, cfg *config.Config, exists bool, loadErr error, out io.Writer, tr *i18n.Translator) (Result, error) {
	var problems []string
	if loadErr != nil {
		problems = append(problems, tr.T("setup.noninteractive.unreadable", loadErr))
	} else if !exists {
		problems = append(problems, tr.T("setup.noninteractive.missing", path))
	} else {
		if err := cfg.ResolvePaths(); err != nil {
			problems = append(problems, err.Error())
		}
		if err := cfg.ValidateLocalized(tr); err != nil {
			problems = append(problems, err.Error())
		} else {
			for _, folder := range cfg.ScanFolders {
				if err := checkFolderLocalized(folder, tr); err != nil {
					problems = append(problems, tr.T("setup.noninteractive.folder", folder, err))
				}
			}
			if cfg.UploadMediaInfo && strings.TrimSpace(cfg.MediaInfoPath) != "" {
				if err := validateMediaInfoPathLocalized(cfg.MediaInfoPath, tr); err != nil {
					problems = append(problems, tr.T("setup.noninteractive.mediainfo", cfg.MediaInfoPath, err))
				}
			}
		}
		if _, _, err := cfg.ResolveAPIKey(); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) == 0 {
		fmt.Fprintf(out, "%s\n", tr.T("setup.complete", path))
		if strings.TrimSpace(cfg.APIKey) != "" {
			ui.Detect(out).Warning(tr.T("setup.inline_warning"))
		}
		return Result{ConfigPath: path, Complete: true, Language: tr.Language()}, nil
	}
	return Result{Language: tr.Language()}, fmt.Errorf("%w\n%s", ErrIncomplete, tr.T("setup.incomplete", strings.Join(problems, "\n- ")))
}

func load(path string) (*config.Config, bool, error) {
	cfg, err := config.Load(path)
	if err == nil {
		return cfg, true, nil
	}
	if os.IsNotExist(err) {
		return defaultsFor(path), false, nil
	}
	return nil, fileExists(path), err
}

func defaultsFor(path string) *config.Config {
	cfg := config.Defaults()
	_ = cfg.SetBaseDir(filepath.Dir(path))
	return cfg
}

func configuredLanguage(cfg *config.Config, exists bool) string {
	if cfg == nil || !exists {
		return ""
	}
	return cfg.Language
}

func newPrompter(in io.Reader, out io.Writer, secret func() (string, error), tr *i18n.Translator) *prompter {
	if in == nil {
		in = strings.NewReader("")
	}
	if out == nil {
		out = io.Discard
	}
	if tr == nil {
		tr = i18n.New(i18n.Default)
	}
	return &prompter{reader: bufio.NewReader(in), out: out, secret: secret, ui: ui.Detect(out), tr: tr}
}

func (p *prompter) askLanguage(current i18n.Language) (i18n.Language, error) {
	defaultNumber := 1
	if current == i18n.English {
		defaultNumber = 2
	}
	for {
		fmt.Fprintf(p.out, "%s [%d]: ", i18n.New(i18n.German).T("language.prompt"), defaultNumber)
		line, err := p.reader.ReadString('\n')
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
			p.ui.Warning(i18n.New(i18n.German).T("language.invalid"))
		}
	}
}

func (p *prompter) ask(label, defaultValue string, validate func(string) error) (string, error) {
	label = p.ui.Cyan(label)
	for {
		if defaultValue != "" {
			fmt.Fprintf(p.out, "%s [%s]: ", label, p.ui.Muted(defaultValue))
		} else {
			fmt.Fprintf(p.out, "%s: ", label)
		}
		line, err := p.reader.ReadString('\n')
		value := strings.TrimSpace(line)
		if err != nil && value == "" {
			return "", err
		}
		if value == "" {
			value = defaultValue
		}
		if validate != nil {
			if validateErr := validate(value); validateErr != nil {
				fmt.Fprintf(p.out, "  %s\n", p.tr.T("setup.invalid", validateErr))
				continue
			}
		}
		return value, nil
	}
}

func (p *prompter) askYesNo(label string, defaultYes bool) (bool, error) {
	suffix := p.tr.T("common.choice.yes_no")
	if !defaultYes {
		suffix = p.tr.T("common.choice.yes_no_default_no")
	}
	for {
		fmt.Fprintf(p.out, "%s %s: ", p.ui.Cyan(label), p.ui.Muted(suffix))
		line, err := p.reader.ReadString('\n')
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
			fmt.Fprintln(p.out, "  "+p.tr.T("setup.invalid_yes_no"))
		}
	}
}

func (p *prompter) askInt(label string, defaultValue, min int) (int, error) {
	for {
		value, err := p.ask(label, strconv.Itoa(defaultValue), nil)
		if err != nil {
			return 0, err
		}
		number, parseErr := strconv.Atoi(value)
		if parseErr != nil || number < min {
			fmt.Fprintf(p.out, "  %s\n", p.tr.T("setup.invalid_number", min))
			continue
		}
		return number, nil
	}
}

func (p *prompter) askSize(label string, defaultBytes int64) (int64, error) {
	defaultValue := formatSize(defaultBytes)
	for {
		value, err := p.ask(label, defaultValue, nil)
		if err != nil {
			return 0, err
		}
		size, parseErr := parseSizeLocalized(value, p.tr)
		if parseErr != nil {
			fmt.Fprintf(p.out, "  %s\n", p.tr.T("setup.invalid", parseErr))
			continue
		}
		return size, nil
	}
}

func (p *prompter) askSecretOptional(label string, hasExisting bool) (string, error) {
	for {
		if hasExisting {
			fmt.Fprintf(p.out, "%s (%s): ", p.ui.Cyan(label), p.tr.T("setup.key_keep"))
		} else {
			fmt.Fprintf(p.out, "%s (%s): ", p.ui.Cyan(label), p.tr.T("setup.key_hidden"))
		}
		var value string
		var err error
		if p.secret != nil {
			value, err = p.secret()
			fmt.Fprintln(p.out)
		} else {
			line, readErr := p.reader.ReadString('\n')
			value = strings.TrimRight(line, "\r\n")
			err = readErr
			if err != nil && value == "" {
				return "", err
			}
		}
		if err != nil {
			return "", err
		}
		value = strings.TrimSpace(value)
		if value == "" && hasExisting {
			return "", nil
		}
		if value == "" {
			p.ui.Warning(p.tr.T("setup.key_empty"))
			continue
		}
		return value, nil
	}
}

func askUploadTypes(p *prompter, cfg *config.Config) error {
	for {
		nfo, err := p.askYesNo(p.tr.T("setup.upload_nfo"), cfg.UploadNFO)
		if err != nil {
			return err
		}
		mediaInfo, err := p.askYesNo(p.tr.T("setup.upload_mediainfo"), cfg.UploadMediaInfo)
		if err != nil {
			return err
		}
		fileList, err := p.askYesNo(p.tr.T("setup.upload_filelist"), cfg.UploadFileList)
		if err != nil {
			return err
		}
		if !nfo && !mediaInfo && !fileList {
			p.ui.Warning(p.tr.T("setup.upload_required"))
			continue
		}
		cfg.UploadNFO = nfo
		cfg.UploadMediaInfo = mediaInfo
		cfg.UploadFileList = fileList
		return nil
	}
}

func setupKey(p *prompter, cfg *config.Config, configPath string, out io.Writer) (pendingWrite, error) {
	inline := strings.TrimSpace(cfg.APIKey)
	envName := strings.TrimSpace(cfg.APIKeyEnv)
	if envName == "" {
		envName = "CROWDNFO_API_KEY"
	}
	cfg.APIKeyEnv = envName
	envValue := strings.TrimSpace(os.Getenv(envName))

	keyPath := strings.TrimSpace(cfg.APIKeyFile)
	if keyPath == "" {
		keyPath = filepath.Join(filepath.Dir(configPath), "api-key.txt")
	}
	keyPath = configRelative(configPath, keyPath)
	if filepath.Clean(keyPath) == filepath.Clean(configPath) {
		keyPath = filepath.Join(filepath.Dir(configPath), "api-key.txt")
	}
	hasFile := fileExists(keyPath)
	existingValue := inline
	if existingValue == "" {
		existingValue = envValue
	}
	hasExisting := hasFile || existingValue != ""

	fmt.Fprintf(out, "  %s\n", p.tr.T("setup.key_path", keyPath))
	if hasExisting {
		p.ui.Muted(p.tr.T("setup.key_existing"))
	}
	value, err := p.askSecretOptional(p.tr.T("setup.key_label"), hasExisting)
	if err != nil {
		return pendingWrite{}, err
	}

	cfg.APIKey = ""
	cfg.APIKeyFile = keyPath
	if value == "" {
		if hasFile {
			return pendingWrite{}, nil
		}
		if existingValue != "" {
			value = existingValue
		}
	}
	return pendingWrite{path: keyPath, value: value, write: true}, nil
}

func writeSecretFile(path, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("API key is empty")
	}
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create key directory %s: %w", dir, err)
	}
	temp, err := os.CreateTemp(dir, ".crowdnfo-key-*")
	if err != nil {
		return fmt.Errorf("cannot create temporary key file: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempName)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("cannot set key file permissions: %w", err)
	}
	if _, err := temp.WriteString(value); err != nil {
		cleanup()
		return fmt.Errorf("cannot write key file: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("cannot flush key file: %w", err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot close key file: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot replace key file %s: %w", path, err)
	}
	return nil
}

func printSummary(out io.Writer, cfg *config.Config, path string, pending pendingWrite, tr *i18n.Translator) {
	p := ui.Detect(out)
	p.Label(tr.T("setup.summary.config"), path)
	p.Label(tr.T("setup.summary.api_url"), cfg.APIBaseURL)
	p.Label(tr.T("setup.summary.folders"), strings.Join(cfg.ScanFolders, ", "))
	p.Label(tr.T("setup.summary.category"), displayEmpty(cfg.Category, tr.T("setup.summary.omit")))
	p.Label(tr.T("setup.summary.uploads"), fmt.Sprintf("NFO=%s, MediaInfo=%s, FileList=%s", onOff(cfg.UploadNFO, tr), onOff(cfg.UploadMediaInfo, tr), onOff(cfg.UploadFileList, tr)))
	p.Label(tr.T("setup.summary.mediainfo"), displayEmpty(cfg.MediaInfoPath, "PATH"))
	hash := onOff(cfg.ComputeFileHash, tr)
	if cfg.ComputeFileHash {
		hash += fmt.Sprintf(" (%s: %s)", tr.T("setup.summary.limit"), formatSize(cfg.MaxHashFileSizeBytes))
	}
	p.Label(tr.T("setup.summary.hash"), hash)
	p.Label(tr.T("setup.summary.watch"), tr.T("setup.summary.watch_value", cfg.WatchIntervalSeconds, cfg.FileStableSeconds, displayEmpty(cfg.StatusFile, tr.T("common.off"))))
	if pending.write {
		p.Label(tr.T("setup.summary.key"), tr.T("setup.summary.key_file", pending.path))
		return
	}
	if _, source, err := cfg.ResolveAPIKey(); err == nil {
		p.Label(tr.T("setup.summary.key"), source)
	} else {
		p.Label(tr.T("setup.summary.key"), tr.T("setup.summary.key_unavailable", err))
	}
}

func printNextSteps(out io.Writer, path string, tr *i18n.Translator) {
	p := ui.Detect(out)
	p.Section(tr.T("setup.next_steps"))
	p.Bullet(tr.T("setup.next_dryrun", path))
	p.Bullet(tr.T("setup.next_upload", path))
	p.Bullet(tr.T("setup.next_watch", path))
	p.Bullet(tr.T("setup.next_dashboard", path))
}

func promptFailure(out io.Writer, path string, language i18n.Language, err error) (Result, error) {
	if errors.Is(err, io.EOF) {
		return canceled(out, path, language)
	}
	return Result{Language: language}, err
}

func canceled(out io.Writer, path string, language i18n.Language) (Result, error) {
	tr := i18n.New(language)
	fmt.Fprintln(out, tr.T("setup.canceled", path))
	return Result{ConfigPath: path, Canceled: true, Language: language}, nil
}

func validateURL(value string) error {
	return validateURLLocalized(value, i18n.New(i18n.Default))
}

func validateURLLocalized(value string, tr *i18n.Translator) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New(tr.T("setup.url_scheme"))
	}
	if parsed.Host == "" {
		return errors.New(tr.T("setup.url_host"))
	}
	return nil
}

func validateFolderList(value string) error {
	return validateFolderListLocalized(value, i18n.New(i18n.Default))
}

func validateFolderListLocalized(value string, tr *i18n.Translator) error {
	folders := splitFolders(value)
	if len(folders) == 0 {
		return errors.New(tr.T("setup.folders_required"))
	}
	for _, folder := range folders {
		if err := checkFolderLocalized(folder, tr); err != nil {
			return fmt.Errorf("%s: %w", folder, err)
		}
	}
	return nil
}

func checkFolder(path string) error {
	return checkFolderLocalized(path, i18n.New(i18n.Default))
}

func checkFolderLocalized(path string, tr *i18n.Translator) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New(tr.T("setup.not_a_directory"))
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := dir.Readdirnames(1); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func normalizeFolders(value string, tr *i18n.Translator) ([]string, error) {
	folders := splitFolders(value)
	result := make([]string, 0, len(folders))
	seen := map[string]bool{}
	for _, folder := range folders {
		abs, err := filepath.Abs(folder)
		if err != nil {
			return nil, err
		}
		abs = filepath.Clean(abs)
		if seen[abs] {
			continue
		}
		seen[abs] = true
		result = append(result, abs)
	}
	if len(result) == 0 {
		return nil, errors.New(tr.T("setup.folders_required"))
	}
	return result, nil
}

func splitFolders(value string) []string {
	var result []string
	for _, part := range strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func validateCategory(value string) error {
	return validateCategoryLocalized(value, i18n.New(i18n.Default))
}

func validateCategoryLocalized(value string, tr *i18n.Translator) error {
	if !config.IsValidCategory(value) {
		return fmt.Errorf(tr.T("setup.category_allowed"), strings.Join(config.Categories(), ", "))
	}
	return nil
}

func validateMediaInfoPath(value string) error {
	return validateMediaInfoPathLocalized(value, i18n.New(i18n.Default))
}

func validateMediaInfoPathLocalized(value string, tr *i18n.Translator) error {
	if value == "" {
		return nil
	}
	info, err := os.Stat(value)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New(tr.T("setup.not_regular_file"))
	}
	return nil
}

func validateNonEmpty(value string) error {
	return validateNonEmptyLocalized(value, i18n.New(i18n.Default))
}

func validateNonEmptyLocalized(value string, tr *i18n.Translator) error {
	if strings.TrimSpace(value) == "" {
		return errors.New(tr.T("setup.must_not_be_empty"))
	}
	return nil
}

func formatSize(bytes int64) string {
	if bytes <= 0 {
		return "0"
	}
	units := []struct {
		name string
		size int64
	}{
		{"TiB", 1 << 40},
		{"GiB", 1 << 30},
		{"MiB", 1 << 20},
		{"KiB", 1 << 10},
	}
	for _, unit := range units {
		if bytes%unit.size == 0 {
			return fmt.Sprintf("%d%s", bytes/unit.size, unit.name)
		}
	}
	return strconv.FormatInt(bytes, 10)
}

func parseSize(value string) (int64, error) {
	return parseSizeLocalized(value, i18n.New(i18n.Default))
}

func parseSizeLocalized(value string, tr *i18n.Translator) (int64, error) {
	text := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(value), " ", ""))
	if text == "" {
		return 0, errors.New(tr.T("setup.size_empty"))
	}
	factor := float64(1)
	units := []struct {
		suffix string
		factor float64
	}{
		{"TIB", 1 << 40}, {"TB", 1 << 40},
		{"GIB", 1 << 30}, {"GB", 1 << 30},
		{"MIB", 1 << 20}, {"MB", 1 << 20},
		{"KIB", 1 << 10}, {"KB", 1 << 10},
		{"B", 1},
	}
	for _, unit := range units {
		if strings.HasSuffix(text, unit.suffix) {
			factor = unit.factor
			text = strings.TrimSuffix(text, unit.suffix)
			break
		}
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf(tr.T("setup.size_invalid"), value)
	}
	if number < 0 {
		return 0, errors.New(tr.T("setup.size_negative"))
	}
	bytes := number * factor
	if bytes > float64(math.MaxInt64) {
		return 0, errors.New(tr.T("setup.size_too_large"))
	}
	return int64(bytes), nil
}

func configRelative(configPath, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || filepath.IsAbs(value) {
		return value
	}
	return filepath.Join(filepath.Dir(configPath), value)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func existingLabel(exists bool, tr *i18n.Translator) string {
	if exists {
		return tr.T("setup.existing")
	}
	return tr.T("setup.new")
}

func displayEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func onOff(value bool, tr *i18n.Translator) string {
	if value {
		return tr.T("common.on")
	}
	return tr.T("common.off")
}
