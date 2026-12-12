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
	"crowdnfo-cli/internal/ui"
)

var ErrIncomplete = errors.New("setup incomplete")

type Options struct {
	ConfigPath     string
	In             io.Reader
	Out            io.Writer
	Interactive    bool
	SecretReader   func() (string, error)
	TestConnection func(ctx context.Context, baseURL string) error
	Now            func() time.Time
}

type Result struct {
	ConfigPath string
	Saved      bool
	Canceled   bool
	Complete   bool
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
	if !options.Interactive {
		return runNonInteractive(path, cfg, exists, loadErr, out)
	}

	p := newPrompter(options.In, out, options.SecretReader)
	p.ui.Heading("CrowdNFO CLI – Einrichtung")
	p.ui.Muted("In wenigen Schritten ist der Upload bereit. Mit Enter werden die Standardwerte übernommen.")
	fmt.Fprintf(out, "Konfiguration: %s (%s)\n", path, existingLabel(exists))
	if loadErr != nil {
		fmt.Fprintf(out, "Bestehende Konfiguration konnte nicht gelesen werden: %v\n", loadErr)
		fresh, promptErr := p.askYesNo("Mit Standardwerten neu beginnen? (Datei wird erst nach Bestätigung überschrieben)", false)
		if promptErr != nil {
			return promptFailure(out, path, promptErr)
		}
		if !fresh {
			return canceled(out, path)
		}
		cfg = defaultsFor(path)
	}
	if cfg == nil {
		cfg = defaultsFor(path)
	}

	p.ui.Section("1. API-Zugang")
	pending, err := setupKey(p, cfg, path, out)
	if err != nil {
		return promptFailure(out, path, err)
	}
	cfg.APIBaseURL, err = p.ask("CrowdNFO-API-Basis-URL", cfg.APIBaseURL, validateURL)
	if err != nil {
		return promptFailure(out, path, err)
	}

	p.ui.Section("2. Scan-Ordner")
	defaultFolders := strings.Join(cfg.ScanFolders, ", ")
	foldersText, err := p.ask("Scan-Ordner (durch Komma getrennt)", defaultFolders, validateFolderList)
	if err != nil {
		return promptFailure(out, path, err)
	}
	folders, err := normalizeFolders(foldersText)
	if err != nil {
		return Result{}, err
	}
	cfg.ScanFolders = folders

	p.ui.Section("3. Upload-Arten")
	if err := askUploadTypes(p, cfg); err != nil {
		return promptFailure(out, path, err)
	}

	p.ui.Section("4. Optionen")
	cfg.Category, err = p.ask("Kategorie ("+strings.Join(config.Categories(), ", ")+"; leer = weglassen)", cfg.Category, validateCategory)
	if err != nil {
		return promptFailure(out, path, err)
	}

	if cfg.UploadMediaInfo {
		cfg.MediaInfoPath, err = p.ask("MediaInfo-Programm (leer = aus PATH)", cfg.MediaInfoPath, validateMediaInfoPath)
		if err != nil {
			return promptFailure(out, path, err)
		}
		if cfg.MediaInfoPath == "" {
			if found, lookErr := exec.LookPath("mediainfo"); lookErr == nil {
				p.ui.Bullet("Gefunden: " + found)
			} else {
				p.ui.Warning("mediainfo nicht im PATH; MediaInfo-Uploads werden beim Lauf übersprungen.")
			}
		}
	}

	cfg.ComputeFileHash, err = p.askYesNo("FileHash der Hauptdatei berechnen?", cfg.ComputeFileHash)
	if err != nil {
		return promptFailure(out, path, err)
	}
	if cfg.ComputeFileHash {
		cfg.MaxHashFileSizeBytes, err = p.askSize("Maximale Dateigröße für den Hash (z. B. 8GB, 512MB, 0 = unbegrenzt)", cfg.MaxHashFileSizeBytes)
		if err != nil {
			return promptFailure(out, path, err)
		}
	}

	advanced, err := p.askYesNo("Erweiterte Optionen anpassen? (Watch-Intervall, Stabilität, Statusdatei)", false)
	if err != nil {
		return promptFailure(out, path, err)
	}
	if advanced {
		cfg.WatchIntervalSeconds, err = p.askInt("Watch-Intervall in Sekunden", cfg.WatchIntervalSeconds, 1)
		if err != nil {
			return promptFailure(out, path, err)
		}
		cfg.FileStableSeconds, err = p.askInt("Stabilitätszeit in Sekunden", cfg.FileStableSeconds, 0)
		if err != nil {
			return promptFailure(out, path, err)
		}
		statusEnabled, err := p.askYesNo("Statusdatei schreiben?", cfg.StatusFile != "")
		if err != nil {
			return promptFailure(out, path, err)
		}
		if statusEnabled {
			defaultStatus := cfg.StatusFile
			if defaultStatus == "" {
				defaultStatus = filepath.Join(filepath.Dir(path), "status.json")
			}
			cfg.StatusFile, err = p.ask("Pfad der Statusdatei", defaultStatus, validateNonEmpty)
			if err != nil {
				return promptFailure(out, path, err)
			}
			cfg.StatusFile = configRelative(path, cfg.StatusFile)
		} else {
			cfg.StatusFile = ""
		}
	}

	cfg.APIKey = ""
	if err := cfg.Validate(); err != nil {
		return Result{}, fmt.Errorf("config validation failed: %w", err)
	}
	if err := cfg.ResolvePaths(); err != nil {
		return Result{}, fmt.Errorf("config path resolution failed: %w", err)
	}
	p.ui.Section("5. Zusammenfassung:")
	printSummary(out, cfg, path, pending)

	testNow, err := p.askYesNo("API-Verbindung jetzt testen? (öffentlicher /releases-Endpunkt, kein Upload)", true)
	if err != nil {
		return promptFailure(out, path, err)
	}
	if testNow {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		connErr := testConnection(ctx, cfg.APIBaseURL)
		cancel()
		if connErr != nil {
			p.ui.Warning(fmt.Sprintf("Verbindungstest fehlgeschlagen: %v", connErr))
			p.ui.Muted("Die Konfiguration kann trotzdem gespeichert werden.")
		} else {
			p.ui.Success("API erreichbar (der API-Key wurde dabei nicht geprüft).")
		}
	}

	overwrite := fileExists(path)
	question := "Konfiguration speichern?"
	defaultYes := true
	if overwrite {
		question = "Bestehende Konfiguration überschreiben?"
		defaultYes = false
	}
	confirmed, err := p.askYesNo(question, defaultYes)
	if err != nil {
		return promptFailure(out, path, err)
	}
	if !confirmed {
		return canceled(out, path)
	}

	if pending.write {
		if err := writeSecretFile(pending.path, pending.value); err != nil {
			return Result{}, fmt.Errorf("cannot write API key file: %w", err)
		}
	}
	if err := config.Save(path, cfg); err != nil {
		return Result{}, err
	}

	fmt.Fprintf(out, "\nGespeichert: %s\n", path)
	printNextSteps(out, path)
	return Result{ConfigPath: path, Saved: true}, nil
}

func runNonInteractive(path string, cfg *config.Config, exists bool, loadErr error, out io.Writer) (Result, error) {
	var problems []string
	if loadErr != nil {
		problems = append(problems, fmt.Sprintf("Konfigurationsdatei nicht lesbar: %v", loadErr))
	} else if !exists {
		problems = append(problems, "Konfigurationsdatei fehlt: "+path)
	} else {
		if err := cfg.ResolvePaths(); err != nil {
			problems = append(problems, err.Error())
		}
		if err := cfg.Validate(); err != nil {
			problems = append(problems, err.Error())
		} else {
			for _, folder := range cfg.ScanFolders {
				if err := checkFolder(folder); err != nil {
					problems = append(problems, fmt.Sprintf("Scan-Ordner %s: %v", folder, err))
				}
			}
			if cfg.UploadMediaInfo && strings.TrimSpace(cfg.MediaInfoPath) != "" {
				if err := validateMediaInfoPath(cfg.MediaInfoPath); err != nil {
					problems = append(problems, fmt.Sprintf("MediaInfo-Programm %s: %v", cfg.MediaInfoPath, err))
				}
			}
		}
		if _, _, err := cfg.ResolveAPIKey(); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) == 0 {
		fmt.Fprintf(out, "Konfiguration ist vollständig: %s\n", path)
		if strings.TrimSpace(cfg.APIKey) != "" {
			fmt.Fprintln(out, "Warnung: api_key ist inline in der Konfiguration gespeichert; setup --non-interactive ändert nichts. Nutze den interaktiven Assistenten oder api_key_file.")
		}
		return Result{ConfigPath: path, Complete: true}, nil
	}
	return Result{}, fmt.Errorf("%w\nSetup benötigt eine interaktive Eingabe. Fehlende oder ungültige Pflichtangaben:\n- %s\nLege die Konfiguration manuell an oder starte setup in einem Terminal.", ErrIncomplete, strings.Join(problems, "\n- "))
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

func newPrompter(in io.Reader, out io.Writer, secret func() (string, error)) *prompter {
	if in == nil {
		in = strings.NewReader("")
	}
	if out == nil {
		out = io.Discard
	}
	return &prompter{reader: bufio.NewReader(in), out: out, secret: secret, ui: ui.Detect(out)}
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
				fmt.Fprintf(p.out, "  Ungültig: %v\n", validateErr)
				continue
			}
		}
		return value, nil
	}
}

func (p *prompter) askYesNo(label string, defaultYes bool) (bool, error) {
	suffix := "[J/n]"
	if !defaultYes {
		suffix = "[j/N]"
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
			fmt.Fprintln(p.out, "  Bitte j oder n eingeben.")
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
			fmt.Fprintf(p.out, "  Bitte eine Zahl >= %d eingeben.\n", min)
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
		size, parseErr := parseSize(value)
		if parseErr != nil {
			fmt.Fprintf(p.out, "  Ungültig: %v\n", parseErr)
			continue
		}
		return size, nil
	}
}

func (p *prompter) askSecretOptional(label string, hasExisting bool) (string, error) {
	for {
		if hasExisting {
			fmt.Fprintf(p.out, "%s (verdeckt, leer = bisherigen Key behalten): ", p.ui.Cyan(label))
		} else {
			fmt.Fprintf(p.out, "%s (verdeckt): ", p.ui.Cyan(label))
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
			p.ui.Warning("Bitte einen API-Key eingeben.")
			continue
		}
		return value, nil
	}
}

func askUploadTypes(p *prompter, cfg *config.Config) error {
	for {
		nfo, err := p.askYesNo("NFO hochladen?", cfg.UploadNFO)
		if err != nil {
			return err
		}
		mediaInfo, err := p.askYesNo("MediaInfo hochladen?", cfg.UploadMediaInfo)
		if err != nil {
			return err
		}
		fileList, err := p.askYesNo("FileList hochladen?", cfg.UploadFileList)
		if err != nil {
			return err
		}
		if !nfo && !mediaInfo && !fileList {
			p.ui.Warning("Mindestens eine Upload-Art muss aktiv sein.")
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

	fmt.Fprintf(out, "  API-Key wird getrennt von der Konfiguration gespeichert: %s\n", keyPath)
	if hasExisting {
		p.ui.Muted("Ein vorhandener API-Key wurde erkannt. Er wird nicht angezeigt.")
	}
	value, err := p.askSecretOptional("API-Key", hasExisting)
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

func printSummary(out io.Writer, cfg *config.Config, path string, pending pendingWrite) {
	p := ui.Detect(out)
	p.Label("Konfiguration:", path)
	p.Label("API-Basis-URL:", cfg.APIBaseURL)
	p.Label("Scan-Ordner:", strings.Join(cfg.ScanFolders, ", "))
	p.Label("Kategorie:", displayEmpty(cfg.Category, "(weglassen)"))
	p.Label("Uploads:", fmt.Sprintf("NFO=%s, MediaInfo=%s, FileList=%s", onOff(cfg.UploadNFO), onOff(cfg.UploadMediaInfo), onOff(cfg.UploadFileList)))
	p.Label("MediaInfo-Programm:", displayEmpty(cfg.MediaInfoPath, "PATH"))
	hash := onOff(cfg.ComputeFileHash)
	if cfg.ComputeFileHash {
		hash += fmt.Sprintf(" (Limit: %s)", formatSize(cfg.MaxHashFileSizeBytes))
	}
	p.Label("FileHash:", hash)
	p.Label("Watch:", fmt.Sprintf("%ds, Stabilität: %ds, Statusdatei: %s", cfg.WatchIntervalSeconds, cfg.FileStableSeconds, displayEmpty(cfg.StatusFile, "aus")))
	if pending.write {
		p.Label("API-Key:", "Key-Datei "+pending.path+" (wird beim Speichern angelegt)")
		return
	}
	if _, source, err := cfg.ResolveAPIKey(); err == nil {
		p.Label("API-Key:", source)
	} else {
		p.Label("API-Key:", fmt.Sprintf("nicht verfügbar (%v)", err))
	}
}

func printNextSteps(out io.Writer, path string) {
	p := ui.Detect(out)
	p.Section("Nächste Schritte:")
	p.Bullet("Prüfen: crowdnfo-cli scan --config \"" + path + "\" --dry-run")
	p.Bullet("Hochladen: crowdnfo-cli scan --config \"" + path + "\"")
	p.Bullet("Überwachen: crowdnfo-cli watch --config \"" + path + "\"")
	p.Bullet("Übersicht: crowdnfo-cli dashboard --config \"" + path + "\"")
}

func promptFailure(out io.Writer, path string, err error) (Result, error) {
	if errors.Is(err, io.EOF) {
		return canceled(out, path)
	}
	return Result{}, err
}

func canceled(out io.Writer, path string) (Result, error) {
	fmt.Fprintf(out, "\nAbgebrochen. Es wurden keine Änderungen an %s gespeichert.\n", path)
	return Result{ConfigPath: path, Canceled: true}, nil
}

func validateURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("die URL muss mit http:// oder https:// beginnen")
	}
	if parsed.Host == "" {
		return errors.New("die URL enthält keinen Host")
	}
	return nil
}

func validateFolderList(value string) error {
	folders := splitFolders(value)
	if len(folders) == 0 {
		return errors.New("mindestens ein Scan-Ordner ist erforderlich")
	}
	for _, folder := range folders {
		if err := checkFolder(folder); err != nil {
			return fmt.Errorf("%s: %w", folder, err)
		}
	}
	return nil
}

func checkFolder(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("kein Verzeichnis")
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

func normalizeFolders(value string) ([]string, error) {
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
		return nil, errors.New("mindestens ein Scan-Ordner ist erforderlich")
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
	if !config.IsValidCategory(value) {
		return fmt.Errorf("erlaubt sind: %s (oder leer)", strings.Join(config.Categories(), ", "))
	}
	return nil
}

func validateMediaInfoPath(value string) error {
	if value == "" {
		return nil
	}
	info, err := os.Stat(value)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("keine reguläre Datei")
	}
	return nil
}

func validateNonEmpty(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("darf nicht leer sein")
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
	text := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(value), " ", ""))
	if text == "" {
		return 0, errors.New("Größe ist leer")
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
		return 0, fmt.Errorf("ungültige Größe %q", value)
	}
	if number < 0 {
		return 0, errors.New("die Größe darf nicht negativ sein")
	}
	bytes := number * factor
	if bytes > float64(math.MaxInt64) {
		return 0, errors.New("die Größe ist zu groß")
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

func existingLabel(exists bool) string {
	if exists {
		return "existiert"
	}
	return "neu"
}

func displayEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func onOff(value bool) string {
	if value {
		return "an"
	}
	return "aus"
}

func yesNo(value bool, yes, no string) string {
	if value {
		return yes
	}
	return no
}
