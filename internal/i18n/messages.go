package i18n

func init() {
	for key, entry := range map[string]map[Language]string{
		"help.usage": {German: `crowdnfo-cli [Befehl] [Optionen]

Ohne Befehl startet eine Übersicht; ohne Einrichtung wird die Einrichtung angeboten.

Befehle:
  start      Startseite mit Status und verfügbaren Befehlen
  scan       Einmaliger Scan der konfigurierten Ordner und Upload zu CrowdNFO
  watch      Dauerhafter Überwachungsmodus für unbeaufsichtigten Betrieb
  setup      Interaktive Ersteinrichtung (Konfiguration und API-Key)
  language   Sprache anzeigen oder ändern (de/en)
  dashboard  Upload-Statistiken, letzte Releases und offene Wiederholungen
  stats      Alias für dashboard
  state      Verarbeitungsstatus (list, forget, prune)
  version    Version anzeigen

Beispiele:
  crowdnfo-cli
  crowdnfo-cli language en
  crowdnfo-cli setup
  crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json
  crowdnfo-cli scan --dry-run
  crowdnfo-cli scan --config /etc/crowdnfo-cli/config.json --lang en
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
  --lang de|en        Sprache für diesen Aufruf (auch $CROWDNFO_LANG)
  --folder PFAD       Scan-Ordner, mehrfach angebbar
  --verbose           Debug-Logging
  --dry-run           Nur scannen, keine Uploads (nur bei scan)
  --force             Lokalen Status/Backoff ignorieren (nur bei scan)
  --json              Maschinenlesbare JSON-Zusammenfassung (scan, watch, state list, dashboard)
  --interval          Polling-Intervall im Watch-Modus
  --limit N           Anzahl Releases/Retries in dashboard/stats (Standard: 5)
  --non-interactive   Keine Eingaben lesen, nur vorhandene Konfiguration prüfen (nur bei setup)
  --no-interactive    Kein Textmenü anzeigen (nur bei dashboard/stats)`, English: `crowdnfo-cli [command] [options]

Without a command, an overview is shown; if setup is missing, it is offered.

Commands:
  start      Start page with status and available commands
  scan       One-time scan of configured folders and upload to CrowdNFO
  watch      Continuous watch mode for unattended operation
  setup      Interactive initial setup (configuration and API key)
  language   Show or change the language (de/en)
  dashboard  Upload statistics, recent releases and open retries
  stats      Alias for dashboard
  state      Processing state (list, forget, prune)
  version    Show version

Examples:
  crowdnfo-cli
  crowdnfo-cli language en
  crowdnfo-cli setup
  crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json
  crowdnfo-cli scan --dry-run
  crowdnfo-cli scan --config /etc/crowdnfo-cli/config.json --lang en
  crowdnfo-cli scan --json
  crowdnfo-cli watch --interval 60s
  crowdnfo-cli dashboard
  crowdnfo-cli dashboard --json
  crowdnfo-cli stats --limit 10
  crowdnfo-cli state list --config /etc/crowdnfo-cli/config.json
  crowdnfo-cli state forget /data/downloads/Release.Name
  crowdnfo-cli state prune --missing --dry-run

Options:
  --config PATH       Configuration file (default: ./crowdnfo-cli.json or $CROWDNFO_CLI_CONFIG)
  --lang de|en        Language for this invocation (also $CROWDNFO_LANG)
  --folder PATH       Scan folder, may be repeated
  --verbose           Debug logging
  --dry-run           Scan only, no uploads (scan only)
  --force             Ignore local state/backoff (scan only)
  --json              Machine-readable JSON summary (scan, watch, state list, dashboard)
  --interval          Polling interval in watch mode
  --limit N           Number of releases/retries in dashboard/stats (default: 5)
  --non-interactive   Read no input, only check the existing configuration (setup only)
  --no-interactive    Do not show the text menu (dashboard/stats only)`},

		"main.unknown_command": {German: "Unbekannter Befehl %q.", English: "Unknown command %q."},

		"config.missing.heading": {German: "Einrichtung fehlt", English: "Setup missing"},
		"config.missing.info":    {German: "Noch keine Konfiguration gefunden: %s", English: "No configuration found yet: %s"},
		"config.missing.start":   {German: "Starte die Einrichtung mit: crowdnfo-cli setup", English: "Start setup with: crowdnfo-cli setup"},
		"config.missing.other":   {German: "Oder gib einen anderen Pfad an: crowdnfo-cli setup --config PFAD", English: "Or use another path: crowdnfo-cli setup --config PATH"},
		"config.check.heading":   {German: "Konfiguration prüfen", English: "Check configuration"},
		"config.check.setup":     {German: "Starte die Einrichtung mit: crowdnfo-cli setup --config %q", English: "Start setup with: crowdnfo-cli setup --config %q"},
		"config.check.hint":      {German: "Prüfe Pfad, Leserechte und JSON-Format der Konfiguration.", English: "Check the path, read permissions and JSON format of the configuration."},

		"start.welcome":       {German: "Willkommen! Mit diesem Werkzeug werden NFO-, MediaInfo- und FileList-Daten zu CrowdNFO hochgeladen.", English: "Welcome! This tool uploads NFO, MediaInfo and FileList data to CrowdNFO."},
		"start.first_steps":   {German: "Erste Schritte", English: "First steps"},
		"start.no_config":     {German: "Noch keine Konfiguration gefunden.", English: "No configuration found yet."},
		"start.setup_desc":    {German: "Die Einrichtung fragt API-Key, Scan-Ordner und Upload-Arten ab.", English: "Setup asks for the API key, scan folders and upload types."},
		"start.setup_section": {German: "Einrichtung starten", English: "Start setup"},
		"start.setup_command": {German: "crowdnfo-cli setup", English: "crowdnfo-cli setup"},
		"start.terminal":      {German: "Für die interaktive Einrichtung wird ein Terminal benötigt.", English: "An interactive terminal is required for setup."},
		"start.setup_prompt":  {German: "Einrichtung jetzt starten?", English: "Start setup now?"},
		"start.later":         {German: "Später einrichten", English: "Set up later"},
		"start.system":        {German: "System", English: "System"},
		"start.config_found":  {German: "gefunden", English: "found"},
		"start.api":           {German: "API", English: "API"},
		"start.connection":    {German: "Verbindung", English: "Connection"},
		"start.unchecked":     {German: "nicht gespeichert; wird beim nächsten Lauf geprüft", English: "not stored; checked on the next run"},
		"start.key_missing":   {German: "API-Key fehlt. Starte die Einrichtung mit: crowdnfo-cli setup", English: "API key is missing. Start setup with: crowdnfo-cli setup"},
		"start.key_present":   {German: "API-Key ist hinterlegt.", English: "API key is configured."},
		"start.key_note":      {German: "Der API-Key wird aus einer geschützten Datei oder Umgebungsvariable gelesen und nie angezeigt.", English: "The API key is read from a protected file or environment variable and never displayed."},
		"start.commands":      {German: "Verfügbare Befehle", English: "Available commands"},
		"start.table.command": {German: "Befehl", English: "Command"},
		"start.table.purpose": {German: "Zweck", English: "Purpose"},
		"start.action.dryrun": {German: "Gefundene Dateien prüfen, ohne etwas hochzuladen", English: "Check found files without uploading anything"},
		"start.action.scan":   {German: "Einmalig scannen und hochladen", English: "Scan and upload once"},
		"start.action.watch":  {German: "Dauerhaft im Hintergrund überwachen", English: "Watch continuously in the background"},
		"start.action.dash":   {German: "Diese Übersicht und Upload-Historie anzeigen", English: "Show this overview and upload history"},
		"start.action.setup":  {German: "Einstellungen ändern", English: "Change settings"},

		"common.error_prefix":             {German: "Fehler", English: "Error"},
		"common.warning":                  {German: "Warnung", English: "Warning"},
		"common.usage":                    {German: "Verwendung", English: "Usage"},
		"common.choice.yes_no":            {German: "[J/n]", English: "[Y/n]"},
		"common.choice.yes_no_default_no": {German: "[j/N]", English: "[y/N]"},
		"common.choice.invalid":           {German: "Bitte j oder n eingeben.", English: "Please enter y or n."},
		"start.config_label":              {German: "Konfiguration:", English: "Configuration:"},
		"start.overview_failed":           {German: "Übersicht konnte nicht geladen werden: %s", English: "Could not load the overview: %s"},

		"setup.title":                     {German: "CrowdNFO CLI – Einrichtung", English: "CrowdNFO CLI – Setup"},
		"setup.intro":                     {German: "In wenigen Schritten ist der Upload bereit. Mit Enter werden die Standardwerte übernommen.", English: "The upload is ready in a few steps. Press Enter to accept the defaults."},
		"setup.config_line":               {German: "Konfiguration: %s (%s)", English: "Configuration: %s (%s)"},
		"setup.existing":                  {German: "existiert", English: "existing"},
		"setup.new":                       {German: "neu", English: "new"},
		"setup.unreadable":                {German: "Bestehende Konfiguration konnte nicht gelesen werden: %v", English: "The existing configuration could not be read: %v"},
		"setup.fresh_prompt":              {German: "Mit Standardwerten neu beginnen? (Datei wird erst nach Bestätigung überschrieben)", English: "Start over with defaults? (The file is only overwritten after confirmation)"},
		"setup.section.api":               {German: "1. API-Zugang", English: "1. API access"},
		"setup.section.folders":           {German: "2. Scan-Ordner", English: "2. Scan folders"},
		"setup.section.uploads":           {German: "3. Upload-Arten", English: "3. Upload types"},
		"setup.section.options":           {German: "4. Optionen", English: "4. Options"},
		"setup.section.summary":           {German: "5. Zusammenfassung:", English: "5. Summary:"},
		"setup.api_url":                   {German: "CrowdNFO-API-Basis-URL", English: "CrowdNFO API base URL"},
		"setup.folders":                   {German: "Scan-Ordner (durch Komma getrennt)", English: "Scan folders (comma-separated)"},
		"setup.category":                  {German: "Kategorie (%s; leer = weglassen)", English: "Category (%s; empty = omit)"},
		"setup.mediainfo_path":            {German: "MediaInfo-Programm (leer = aus PATH)", English: "MediaInfo program (empty = from PATH)"},
		"setup.mediainfo_found":           {German: "Gefunden: %s", English: "Found: %s"},
		"setup.mediainfo_missing":         {German: "mediainfo nicht im PATH; MediaInfo-Uploads werden beim Lauf übersprungen.", English: "mediainfo is not in PATH; MediaInfo uploads are skipped during the run."},
		"setup.hash_prompt":               {German: "FileHash der Hauptdatei berechnen?", English: "Compute the FileHash of the main file?"},
		"setup.hash_limit":                {German: "Maximale Dateigröße für den Hash (z. B. 8GB, 512MB, 0 = unbegrenzt)", English: "Maximum file size for the hash (e.g. 8GB, 512MB, 0 = unlimited)"},
		"setup.advanced_prompt":           {German: "Erweiterte Optionen anpassen? (Watch-Intervall, Stabilität, Statusdatei)", English: "Adjust advanced options? (watch interval, stability, status file)"},
		"setup.watch_interval":            {German: "Watch-Intervall in Sekunden", English: "Watch interval in seconds"},
		"setup.stable_seconds":            {German: "Stabilitätszeit in Sekunden", English: "Stability time in seconds"},
		"setup.status_prompt":             {German: "Statusdatei schreiben?", English: "Write a status file?"},
		"setup.status_path":               {German: "Pfad der Statusdatei", English: "Status file path"},
		"setup.upload_nfo":                {German: "NFO hochladen?", English: "Upload NFO?"},
		"setup.upload_mediainfo":          {German: "MediaInfo hochladen?", English: "Upload MediaInfo?"},
		"setup.upload_filelist":           {German: "FileList hochladen?", English: "Upload FileList?"},
		"setup.upload_required":           {German: "Mindestens eine Upload-Art muss aktiv sein.", English: "At least one upload type must be enabled."},
		"setup.key_path":                  {German: "API-Key wird getrennt von der Konfiguration gespeichert: %s", English: "The API key is stored separately from the configuration: %s"},
		"setup.key_existing":              {German: "Ein vorhandener API-Key wurde erkannt. Er wird nicht angezeigt.", English: "An existing API key was detected. It is not displayed."},
		"setup.key_label":                 {German: "API-Key", English: "API key"},
		"setup.key_keep":                  {German: "verdeckt, leer = bisherigen Key behalten", English: "hidden, empty = keep the existing key"},
		"setup.key_hidden":                {German: "verdeckt", English: "hidden"},
		"setup.key_empty":                 {German: "Bitte einen API-Key eingeben.", English: "Please enter an API key."},
		"setup.test_prompt":               {German: "API-Verbindung jetzt testen? (öffentlicher /releases-Endpunkt, kein Upload)", English: "Test the API connection now? (public /releases endpoint, no upload)"},
		"setup.test_failed":               {German: "Verbindungstest fehlgeschlagen: %v", English: "Connection test failed: %v"},
		"setup.test_save_anyway":          {German: "Die Konfiguration kann trotzdem gespeichert werden.", English: "The configuration can still be saved."},
		"setup.test_ok":                   {German: "API erreichbar (der API-Key wurde dabei nicht geprüft).", English: "API reachable (the API key was not checked)."},
		"setup.save_prompt":               {German: "Konfiguration speichern?", English: "Save the configuration?"},
		"setup.overwrite_prompt":          {German: "Bestehende Konfiguration überschreiben?", English: "Overwrite the existing configuration?"},
		"setup.saved":                     {German: "Gespeichert: %s", English: "Saved: %s"},
		"setup.canceled":                  {German: "Abgebrochen. Es wurden keine Änderungen an %s gespeichert.", English: "Cancelled. No changes were written to %s."},
		"setup.next_steps":                {German: "Nächste Schritte:", English: "Next steps:"},
		"setup.next_dryrun":               {German: "Prüfen: crowdnfo-cli scan --config %q --dry-run", English: "Check: crowdnfo-cli scan --config %q --dry-run"},
		"setup.next_upload":               {German: "Hochladen: crowdnfo-cli scan --config %q", English: "Upload: crowdnfo-cli scan --config %q"},
		"setup.next_watch":                {German: "Überwachen: crowdnfo-cli watch --config %q", English: "Watch: crowdnfo-cli watch --config %q"},
		"setup.next_dashboard":            {German: "Übersicht: crowdnfo-cli dashboard --config %q", English: "Overview: crowdnfo-cli dashboard --config %q"},
		"setup.dryrun_prompt":             {German: "Jetzt einen Dry-Run ausführen? (zeigt nur, was hochgeladen würde)", English: "Run a dry-run now? (only shows what would be uploaded)"},
		"setup.dryrun_skipped":            {German: "Dry-Run übersprungen: %s", English: "Dry-run skipped: %s"},
		"setup.dryrun_later":              {German: "Später starten mit: crowdnfo-cli scan --config %q --dry-run", English: "Run later with: crowdnfo-cli scan --config %q --dry-run"},
		"setup.complete":                  {German: "Konfiguration ist vollständig: %s", English: "Configuration is complete: %s"},
		"setup.inline_warning":            {German: "Warnung: api_key ist inline in der Konfiguration gespeichert; setup --non-interactive ändert nichts. Nutze den interaktiven Assistenten oder api_key_file.", English: "Warning: api_key is stored inline in the configuration; setup --non-interactive changes nothing. Use the interactive assistant or api_key_file."},
		"setup.incomplete":                {German: "Setup benötigt eine interaktive Eingabe. Fehlende oder ungültige Pflichtangaben:\n- %s\nLege die Konfiguration manuell an oder starte setup in einem Terminal.", English: "Setup requires interactive input. Missing or invalid required values:\n- %s\nCreate the configuration manually or run setup in a terminal."},
		"setup.validation_failed":         {German: "Konfigurationsprüfung fehlgeschlagen: %w", English: "Configuration validation failed: %w"},
		"setup.path_failed":               {German: "Auflösen der Konfigurationspfade fehlgeschlagen: %w", English: "Could not resolve configuration paths: %w"},
		"setup.key_write_failed":          {German: "API-Key-Datei kann nicht geschrieben werden: %w", English: "Cannot write the API key file: %w"},
		"setup.save_failed":               {German: "Konfiguration kann nicht gespeichert werden: %w", English: "Cannot save the configuration: %w"},
		"setup.invalid":                   {German: "Ungültig: %v", English: "Invalid: %v"},
		"setup.invalid_yes_no":            {German: "Bitte j oder n eingeben.", English: "Please enter y or n."},
		"setup.invalid_number":            {German: "Bitte eine Zahl >= %d eingeben.", English: "Please enter a number >= %d."},
		"setup.url_scheme":                {German: "die URL muss mit http:// oder https:// beginnen", English: "the URL must start with http:// or https://"},
		"setup.url_host":                  {German: "die URL enthält keinen Host", English: "the URL has no host"},
		"setup.folders_required":          {German: "mindestens ein Scan-Ordner ist erforderlich", English: "at least one scan folder is required"},
		"setup.not_a_directory":           {German: "kein Verzeichnis", English: "not a directory"},
		"setup.category_allowed":          {German: "erlaubt sind: %s (oder leer)", English: "allowed values: %s (or empty)"},
		"setup.not_regular_file":          {German: "keine reguläre Datei", English: "not a regular file"},
		"setup.must_not_be_empty":         {German: "darf nicht leer sein", English: "must not be empty"},
		"setup.size_empty":                {German: "Größe ist leer", English: "size is empty"},
		"setup.size_invalid":              {German: "ungültige Größe %q", English: "invalid size %q"},
		"setup.size_negative":             {German: "die Größe darf nicht negativ sein", English: "the size must not be negative"},
		"setup.size_too_large":            {German: "die Größe ist zu groß", English: "the size is too large"},
		"setup.summary.config":            {German: "Konfiguration:", English: "Configuration:"},
		"setup.summary.api_url":           {German: "API-Basis-URL:", English: "API base URL:"},
		"setup.summary.folders":           {German: "Scan-Ordner:", English: "Scan folders:"},
		"setup.summary.category":          {German: "Kategorie:", English: "Category:"},
		"setup.summary.uploads":           {German: "Uploads:", English: "Uploads:"},
		"setup.summary.mediainfo":         {German: "MediaInfo-Programm:", English: "MediaInfo program:"},
		"setup.summary.hash":              {German: "FileHash:", English: "FileHash:"},
		"setup.summary.watch":             {German: "Watch:", English: "Watch:"},
		"setup.summary.watch_value":       {German: "%ds, Stabilität: %ds, Statusdatei: %s", English: "%ds, stability: %ds, status file: %s"},
		"setup.summary.key":               {German: "API-Key:", English: "API key:"},
		"setup.summary.key_file":          {German: "Key-Datei %s (wird beim Speichern angelegt)", English: "key file %s (created when saving)"},
		"setup.summary.key_unavailable":   {German: "nicht verfügbar (%v)", English: "unavailable (%v)"},
		"setup.summary.omit":              {German: "(weglassen)", English: "(omit)"},
		"setup.summary.limit":             {German: "Limit", English: "limit"},
		"setup.noninteractive.unreadable": {German: "Konfigurationsdatei nicht lesbar: %v", English: "Configuration file unreadable: %v"},
		"setup.noninteractive.missing":    {German: "Konfigurationsdatei fehlt: %s", English: "Configuration file missing: %s"},
		"setup.noninteractive.folder":     {German: "Scan-Ordner %s: %v", English: "Scan folder %s: %v"},
		"setup.noninteractive.mediainfo":  {German: "MediaInfo-Programm %s: %v", English: "MediaInfo program %s: %v"},

		"dashboard.title":                  {German: "CrowdNFO Dashboard", English: "CrowdNFO Dashboard"},
		"dashboard.generated":              {German: "Stand: %s", English: "As of: %s"},
		"dashboard.uploads":                {German: "Uploads", English: "Uploads"},
		"dashboard.recent":                 {German: "Zuletzt verarbeitete Releases:", English: "Recently processed releases:"},
		"dashboard.retries":                {German: "Offene Wiederholungen", English: "Open retries"},
		"dashboard.watcher":                {German: "Watcher", English: "Watcher"},
		"dashboard.hints":                  {German: "Hinweise", English: "Notes"},
		"dashboard.no_state":               {German: "Kein State konfiguriert; Upload-Statistiken sind nicht verfügbar.", English: "No state configured; upload statistics are unavailable."},
		"dashboard.state":                  {German: "State:", English: "State:"},
		"dashboard.state_line":             {German: "%d Releases · letzte Aktivität: %s (%s)", English: "%d releases · last activity: %s (%s)"},
		"dashboard.state_no_activity":      {German: "%d Releases · keine Aktivität gespeichert", English: "%d releases · no activity stored"},
		"dashboard.last_run_missing":       {German: "Letzter Lauf: keine Daten (Statusbericht fehlt oder ist unlesbar, siehe Hinweise)", English: "Last run: no data (status report missing or unreadable, see notes)"},
		"dashboard.last_run_unset":         {German: "Letzter Lauf: nicht verfügbar (status_file ist nicht konfiguriert)", English: "Last run: unavailable (status_file is not configured)"},
		"dashboard.warning.status_read":    {German: "Statusbericht konnte nicht gelesen werden: %s", English: "Could not read the status report: %s"},
		"dashboard.warning.status_missing": {German: "Statusbericht ist noch nicht vorhanden; der letzte Lauf ist unbekannt.", English: "Status report does not exist yet; the last run is unknown."},
		"dashboard.warning.watcher_read":   {German: "Watcher-Status konnte nicht gelesen werden: %s", English: "Could not read the watcher status: %s"},
		"dashboard.error.status_invalid":   {German: "Statusbericht ist ungültig", English: "Status report is invalid"},
		"dashboard.error.status_empty":     {German: "Statusbericht enthält keine Laufdaten", English: "Status report contains no run data"},
		"dashboard.last_run":               {German: "Letzter Lauf:", English: "Last run:"},
		"dashboard.last_run_value":         {German: "%s (%s, %s%s)", English: "%s (%s, %s%s)"},
		"dashboard.dryrun_suffix":          {German: " · Dry-Run", English: " · dry run"},
		"dashboard.found":                  {German: "Gefunden", English: "Found"},
		"dashboard.found_value":            {German: "%d NFO-Dateien, %d gültige Releases", English: "%d NFO files, %d valid releases"},
		"dashboard.result":                 {German: "Ergebnis", English: "Result"},
		"dashboard.result_counts":          {German: "hochgeladen %d · Duplikate %d · abgelehnt %d · übersprungen %d · fehlgeschlagen %d · offene Retries %d", English: "uploaded %d · duplicates %d · rejected %d · skipped %d · failed %d · open retries %d"},
		"dashboard.skipped_nfos":           {German: "Übersprungene NFO-Dateien im letzten Lauf: %d", English: "Skipped NFO files in the last run: %d"},
		"dashboard.no_state_data":          {German: "keine State-Daten konfiguriert", English: "no state data configured"},
		"dashboard.table.artifact":         {German: "Art", English: "Type"},
		"dashboard.table.uploaded":         {German: "Hochgeladen", English: "Uploaded"},
		"dashboard.table.duplicates":       {German: "Duplikate", English: "Duplicates"},
		"dashboard.table.rejected":         {German: "Abgelehnt", English: "Rejected"},
		"dashboard.table.failed":           {German: "Fehlgeschlagen", English: "Failed"},
		"dashboard.table.attempts":         {German: "Versuche", English: "Attempts"},
		"dashboard.table.skipped":          {German: "Übersprungen*", English: "Skipped*"},
		"dashboard.table.next_retry":       {German: "Nächster Retry", English: "Next retry"},
		"dashboard.totals":                 {German: "Gesamt", English: "Total"},
		"dashboard.na":                     {German: "k. A.", English: "n/a"},
		"dashboard.skipped_note":           {German: "* Übersprungen stammt aus dem letzten Statusbericht; der State speichert diesen Zustand nicht. k. A. = keine Daten.", English: "* Skipped comes from the last status report; state does not store this status. n/a = no data."},
		"dashboard.failed_note":            {German: "Fehlgeschlagen/Versuche zählen nur offene Wiederholungen, nicht die gesamte Historie.", English: "Failed/attempts count only open retries, not the complete history."},
		"dashboard.no_entries":             {German: "keine Einträge", English: "no entries"},
		"dashboard.history.release":        {German: "Release", English: "Release"},
		"dashboard.history.last":           {German: "Zuletzt", English: "Last"},
		"dashboard.history.status":         {German: "Status", English: "Status"},
		"dashboard.open_retry":             {German: "Offene Wiederholungen: %d", English: "Open retries: %d"},
		"dashboard.next_retry":             {German: "nächster Versuch: %s (%s)", English: "next attempt: %s (%s)"},
		"dashboard.showing_retries":        {German: "zeige %d von %d", English: "showing %d of %d"},
		"dashboard.retry_detail":           {German: "%s · %s · Versuche: %d · nächster Versuch: %s (%s)", English: "%s · %s · attempts: %d · next attempt: %s (%s)"},
		"dashboard.retry_error":            {German: "Fehler: %s", English: "Error: %s"},
		"dashboard.watcher_none":           {German: "kein aktiver Watcher (keine Lock-Datei)", English: "no active watcher (no lock file)"},
		"dashboard.watcher_unavailable":    {German: "nicht verfügbar (kein State-Pfad konfiguriert)", English: "unavailable (no state path configured)"},
		"dashboard.watcher.active":         {German: "aktiv", English: "active"},
		"dashboard.watcher.stale":          {German: "Heartbeat veraltet – möglicherweise beendet oder blockiert", English: "heartbeat stale – possibly stopped or blocked"},
		"dashboard.watcher.status":         {German: "Status", English: "Status"},
		"dashboard.watcher.pid":            {German: "PID", English: "PID"},
		"dashboard.watcher.started":        {German: "Gestartet", English: "Started"},
		"dashboard.watcher.heartbeat":      {German: "Letzter Heartbeat", English: "Last heartbeat"},
		"dashboard.menu":                   {German: "Menü: [1] Übersicht  [2] Upload-Historie  [3] Offene Fehler  [4] Aktualisieren  [5] Beenden", English: "Menu: [1] Overview  [2] Upload history  [3] Open errors  [4] Refresh  [5] Quit"},
		"dashboard.menu.prompt":            {German: "Auswahl [1]: ", English: "Choice [1]: "},
		"dashboard.menu.invalid":           {German: "Ungültige Auswahl.", English: "Invalid choice."},
		"dashboard.refresh_failed":         {German: "Fehler beim Aktualisieren: %s", English: "Refresh failed: %s"},
		"dashboard.limit_invalid":          {German: "Fehler: --limit muss mindestens 1 sein", English: "Error: --limit must be at least 1"},

		"state.list_empty":            {German: "Kein Verarbeitungsstatus gespeichert.", English: "No processing state stored."},
		"state.failure":               {German: "! %-9s Versuch %d, nächster Versuch %s: %s", English: "! %-9s attempt %d, next attempt %s: %s"},
		"state.hash":                  {German: "Hash      %s  %s", English: "Hash      %s  %s"},
		"state.removed":               {German: "Status entfernt", English: "State removed"},
		"state.not_found":             {German: "Kein Status-Eintrag gefunden", English: "No state entry found"},
		"state.usage_forget":          {German: "Verwendung: crowdnfo-cli state forget <release-ordner> [--config PFAD] [--lang de|en]", English: "Usage: crowdnfo-cli state forget <release-folder> [--config PATH] [--lang de|en]"},
		"state.prune_requires_filter": {German: "Fehler: mindestens --missing oder --older-than angeben", English: "Error: specify at least --missing or --older-than"},
		"state.prune_would_remove":    {German: "würde entfernen: %s", English: "would remove: %s"},
		"state.prune_removable":       {German: "Entfernbare Einträge: %d", English: "Removable entries: %d"},
		"state.prune_removed":         {German: "Entfernt: %d Einträge", English: "Removed: %d entries"},
		"state.usage":                 {German: "Verwendung: crowdnfo-cli state <list|forget|prune> [Optionen]", English: "Usage: crowdnfo-cli state <list|forget|prune> [options]"},
		"state.help":                  {German: "Verwendung: crowdnfo-cli state <list|forget|prune> [Optionen]\n\n  list    Status anzeigen (--json für JSON)\n  forget  Einen Release-Ordner aus dem Status entfernen\n  prune   Fehlende/alte Einträge entfernen (--missing, --older-than, --dry-run)", English: "Usage: crowdnfo-cli state <list|forget|prune> [options]\n\n  list    Show state (--json for JSON)\n  forget  Remove a release folder from state\n  prune   Remove missing/old entries (--missing, --older-than, --dry-run)"},
		"state.unknown":               {German: "Unbekannter state-Befehl", English: "Unknown state command"},
		"cli.config_needs_path":       {German: "--config benötigt einen Pfad", English: "--config requires a path"},
		"cli.unknown_option":          {German: "unbekannte Option", English: "unknown option"},
		"main.lock_failed":            {German: "Lock konnte nicht erworben werden", English: "Could not acquire lock"},
		"main.start_failed":           {German: "Start fehlgeschlagen", English: "Start failed"},
		"main.scan_failed":            {German: "Scan fehlgeschlagen", English: "Scan failed"},
		"main.watch_started":          {German: "Watch-Modus gestartet", English: "Watch mode started"},
		"main.watch_stopped":          {German: "Watch-Modus beendet", English: "Watch mode stopped"},
		"main.watch_failed":           {German: "Watch-Modus mit Fehler beendet", English: "Watch mode ended with an error"},
		"main.interval_invalid":       {German: "Das Watch-Intervall muss mindestens 1 Sekunde betragen", English: "The watch interval must be at least 1 second"},
		"main.lock_refresh_failed":    {German: "Lock-Heartbeat fehlgeschlagen", English: "Lock heartbeat failed"},
		"main.lock_release_failed":    {German: "Lock konnte nicht freigegeben werden", English: "Could not release lock"},

		"status.uploaded":  {German: "erfolgreich", English: "uploaded"},
		"status.duplicate": {German: "dupliziert", English: "duplicate"},
		"status.rejected":  {German: "abgelehnt", English: "rejected"},
		"status.skipped":   {German: "übersprungen", English: "skipped"},
		"status.failed":    {German: "fehlgeschlagen", English: "failed"},
		"status.planned":   {German: "geplant", English: "planned"},
		"status.retry":     {German: "Retry", English: "retry"},
		"status.offen":     {German: "offen", English: "open"},

		"app.root_errors":             {German: "Scan-Ordner mit Fehlern:", English: "Scan folders with errors:"},
		"app.skipped_nfos":            {German: "Übersprungene NFO-Dateien:", English: "Skipped NFO files:"},
		"app.release":                 {German: "Release: %s", English: "Release: %s"},
		"app.table.upload":            {German: "Upload", English: "Upload"},
		"app.table.status":            {German: "Status", English: "Status"},
		"app.table.detail":            {German: "Detail", English: "Detail"},
		"app.summary":                 {German: "Zusammenfassung", English: "Summary"},
		"app.found":                   {German: "Gefunden:", English: "Found:"},
		"app.found_value":             {German: "%d NFO-Datei(en), %d gültige Releases", English: "%d NFO file(s), %d valid release(s)"},
		"app.result":                  {German: "Ergebnis:", English: "Result:"},
		"app.result_counts":           {German: "hochgeladen %d · dupliziert %d · abgelehnt %d · übersprungen %d · fehlgeschlagen %d", English: "uploaded %d · duplicates %d · rejected %d · skipped %d · failed %d"},
		"app.planned":                 {German: "Geplant:", English: "Planned:"},
		"app.pending":                 {German: "Ausstehend:", English: "Pending:"},
		"app.pending_value":           {German: "%d (Backoff)", English: "%d (backoff)"},
		"app.result_failed":           {German: "Ergebnis: FEHLGESCHLAGEN", English: "Result: FAILED"},
		"app.result_dryrun":           {German: "Ergebnis: DRY-RUN (keine Uploads ausgeführt)", English: "Result: DRY-RUN (no uploads performed)"},
		"app.result_pending":          {German: "Ergebnis: AUSSTEHEND (Wiederholungen zurückgestellt)", English: "Result: PENDING (retries deferred)"},
		"app.result_rejected":         {German: "Ergebnis: OK (%d abgelehnt)", English: "Result: OK (%d rejected)"},
		"app.result_ok":               {German: "Ergebnis: OK", English: "Result: OK"},
		"app.note.category":           {German: "Kategorie: %s", English: "Category: %s"},
		"app.skip.disabled_nfo":       {German: "deaktiviert (upload_nfo=false)", English: "disabled (upload_nfo=false)"},
		"app.skip.disabled_media":     {German: "deaktiviert (upload_mediainfo=false)", English: "disabled (upload_mediainfo=false)"},
		"app.skip.disabled_list":      {German: "deaktiviert (upload_filelist=false)", English: "disabled (upload_filelist=false)"},
		"app.skip.no_media":           {German: "keine Mediendatei im Release-Ordner gefunden", English: "no media file found in the release folder"},
		"app.skip.no_mediainfo":       {German: "MediaInfo nicht verfügbar: %s", English: "MediaInfo unavailable: %s"},
		"app.skip.no_files":           {German: "keine Dateien im Release-Ordner", English: "no files in the release folder"},
		"app.already_processed":       {German: "bereits verarbeitet (%s, %s)", English: "already processed (%s, %s)"},
		"app.already_processed_media": {German: "bereits verarbeitet (%s, unveränderte Mediendatei, %s)", English: "already processed (%s, unchanged media file, %s)"},
		"app.would_upload":            {German: "würde %s hochladen", English: "would upload %s"},
		"app.would_mediainfo":         {German: "würde MediaInfo für %s erzeugen und hochladen", English: "would generate and upload MediaInfo for %s"},
		"app.would_filelist":          {German: "würde %s (%d Bytes) hochladen", English: "would upload %s (%d bytes)"},
		"app.filelist_ignored":        {German: "FileList: ausgeschlossene Einträge: %d", English: "FileList: excluded entries: %d"},
		"app.hash_no_main":            {German: "FileHash übersprungen: keine Hauptdatei gefunden", English: "FileHash skipped: no main file found"},
		"app.hash_dry":                {German: "FileHash würde aus %s berechnet", English: "FileHash would be calculated from %s"},
		"app.hash_skipped":            {German: "FileHash übersprungen: %s", English: "FileHash skipped: %s"},
		"app.hash_cache_failed":       {German: "FileHash konnte nicht zwischengespeichert werden: %s", English: "Could not cache FileHash: %s"},
		"app.retry_deferred":          {German: "Wiederholung zurückgestellt bis %s (Versuch %d", English: "retry deferred until %s (attempt %d"},
		"app.record_failed":           {German: "Upload erfolgreich, aber Status konnte nicht gespeichert werden: %v", English: "Upload succeeded, but the state could not be saved: %v"},
		"app.record_error_suffix":     {German: "; Fehlerstatus konnte nicht gespeichert werden: %s", English: "; failure state could not be saved: %s"},
		"app.api_client_missing":      {German: "API-Client ist nicht konfiguriert", English: "API client is not configured"},
		"app.nfo_read_failed":         {German: "NFO konnte nicht gelesen werden: %w", English: "Could not read NFO: %w"},
		"app.media_check_failed":      {German: "Mediendatei konnte nicht geprüft werden: %w", English: "Could not inspect media file: %w"},
		"app.mediainfo_failed":        {German: "MediaInfo konnte nicht erzeugt werden: %v", English: "Could not generate MediaInfo: %v"},
		"app.filelist_failed":         {German: "FileList konnte nicht erstellt werden: %v", English: "Could not build FileList: %v"},
		"app.entry_one":               {German: "1 Eintrag", English: "1 entry"},
		"app.entry_many":              {German: "%d Einträge", English: "%d entries"},
		"app.log.using_key":           {German: "API-Key wird verwendet", English: "Using API key"},
		"app.log.skip_nfo":            {German: "NFO wird übersprungen", English: "Skipping NFO"},
		"app.log.heartbeat":           {German: "Watcher-Heartbeat", English: "Watcher heartbeat"},
		"app.log.snapshot_failed":     {German: "Release-Ordner kann nicht geprüft werden", English: "Cannot snapshot release folder"},
		"app.log.waiting":             {German: "Warte auf stabile Dateien", English: "Waiting for files to settle"},
		"app.log.ignored":             {German: "FileList-Eintrag ignoriert", English: "FileList entry ignored"},
		"app.log.artifact_failed":     {German: "Upload fehlgeschlagen", English: "Artifact failed"},
		"app.log.artifact_auth":       {German: "Upload fehlgeschlagen: Authentifizierung", English: "Artifact failed: authentication"},
		"app.log.artifact_rejected":   {German: "Upload von der Moderation abgelehnt", English: "Artifact rejected by moderation"},
		"app.log.artifact_duplicate":  {German: "Upload ist ein Duplikat", English: "Artifact duplicate"},
		"app.log.artifact_uploaded":   {German: "Upload erfolgreich", English: "Artifact uploaded"},
		"app.log.artifact_skipped":    {German: "Upload übersprungen", English: "Artifact skipped"},
		"app.log.status_write":        {German: "Statusdatei kann nicht geschrieben werden", English: "Cannot write status file"},
		"app.log.webhook":             {German: "Webhook-Benachrichtigung fehlgeschlagen", English: "Webhook notification failed"},
		"app.log.json_encode":         {German: "JSON-Zusammenfassung kann nicht codiert werden", English: "Cannot encode JSON summary"},

		"app.tool_file_warning": {German: "%s %s liegt im Scan-Ordner %s; Tool-Dateien werden aus FileList und Stabilitäts-Snapshots ausgeschlossen, ein separates Verzeichnis wird empfohlen", English: "%s %s is inside scan folder %s; tool files are excluded from file lists and stability snapshots, but a separate directory is recommended"},

		"release.validate.empty":      {German: "Release-Name ist leer", English: "release name is empty"},
		"release.validate.too_long":   {German: "Release-Name ist länger als %d Zeichen", English: "release name is longer than %d characters"},
		"release.validate.whitespace": {German: "Release-Name enthält Leerzeichen (lokale Regel: Release-Namen dürfen keine Leerzeichen enthalten)", English: "release name contains whitespace (local policy: release names must not contain spaces)"},
		"release.validate.chars":      {German: "Release-Name enthält Zeichen außerhalb von A-Z a-z 0-9 . _ -", English: "release name contains characters outside A-Z a-z 0-9 . _ -"},
		"release.validate.dot_start":  {German: "Release-Name darf nicht mit einem Punkt beginnen oder enden", English: "release name must not start or end with a dot"},
		"release.validate.dots":       {German: "Release-Name darf keine aufeinanderfolgenden Punkte enthalten", English: "release name must not contain consecutive dots"},
		"release.validate.no_alnum":   {German: "Release-Name enthält keine alphanumerischen Zeichen", English: "release name contains no alphanumeric characters"},
		"release.skip.sample_dir":     {German: "NFO liegt in einem Sample-/Proof-Ordner", English: "NFO is located in a sample/proof folder"},
		"release.skip.name_mismatch":  {German: "NFO-Name %q passt nicht zum Release-Ordner %q (erwartet: %s.nfo)", English: "NFO name %q does not match release folder %q (expected %s.nfo)"},
		"release.skip.read_nfo":       {German: "NFO-Datei kann nicht gelesen werden: %v", English: "cannot read NFO file: %v"},
		"release.skip.empty_nfo":      {German: "NFO ist leer (0 Bytes)", English: "NFO is empty (0 bytes)"},
		"release.skip.whitespace_nfo": {German: "NFO enthält nur Leerraum", English: "NFO contains only whitespace"},
		"release.skip.ambiguous":      {German: "mehrdeutig: mehrere NFO-Dateien passen zum Release-Ordner", English: "ambiguous: multiple NFO files match the release folder name"},
		"release.forbidden.mkv":       {German: "mkv.nfo ist eine Metadatendatei eines Mediaplayers, keine Release-NFO", English: "mkv.nfo is a media player metadata file, not a release NFO"},
		"release.forbidden.readme":    {German: "readme.nfo ist keine Release-NFO", English: "readme.nfo is not a release NFO"},
		"release.forbidden.proof":     {German: "proof.nfo ist keine Release-NFO", English: "proof.nfo is not a release NFO"},
		"release.forbidden.sample":    {German: "sample.nfo ist keine Release-NFO", English: "sample.nfo is not a release NFO"},
		"release.root.inaccessible":   {German: "Scan-Ordner %q ist nicht zugänglich: %v", English: "scan folder %q is not accessible: %v"},
		"release.root.not_dir":        {German: "Scan-Ordner %q ist kein Verzeichnis", English: "scan folder %q is not a directory"},
		"release.warning.read":        {German: "%q kann nicht gelesen werden: %v", English: "cannot read %q: %v"},
		"release.warning.scan":        {German: "%q kann nicht durchsucht werden: %v", English: "cannot scan %q: %v"},
		"release.warning.inspect":     {German: "%q kann nicht geprüft werden: %v", English: "cannot inspect %q: %v"},

		"config.no_folders":            {German: "keine Scan-Ordner konfiguriert (scan_folders oder --folder)", English: "no scan folders configured (scan_folders or --folder)"},
		"config.folder_empty":          {German: "scan_folders[%d] ist leer", English: "scan_folders[%d] is empty"},
		"config.api_url_invalid":       {German: "ungültige api_base_url %q: %w", English: "invalid api_base_url %q: %w"},
		"config.api_url_scheme":        {German: "ungültige api_base_url %q: Schema muss http oder https sein", English: "invalid api_base_url %q: scheme must be http or https"},
		"config.api_url_host":          {German: "ungültige api_base_url %q: Host fehlt", English: "invalid api_base_url %q: missing host"},
		"config.api_key_env_empty":     {German: "api_key_env darf nicht leer sein", English: "api_key_env must not be empty"},
		"config.category_invalid":      {German: "ungültige Kategorie %q: erlaubt sind %s", English: "invalid category %q: allowed values are %s"},
		"config.mapping_category":      {German: "category_mappings[%d]: ungültige Kategorie %q", English: "category_mappings[%d]: invalid category %q"},
		"config.mapping_keywords":      {German: "category_mappings[%d]: mindestens ein Keyword ist erforderlich", English: "category_mappings[%d]: at least one keyword is required"},
		"config.mapping_keyword_empty": {German: "category_mappings[%d].keywords[%d] ist leer", English: "category_mappings[%d].keywords[%d] is empty"},
		"config.mediainfo_timeout":     {German: "media_info_timeout_seconds muss größer als 0 sein", English: "media_info_timeout_seconds must be greater than 0"},
		"config.ignore_empty":          {German: "filelist_ignore[%d] ist leer", English: "filelist_ignore[%d] is empty"},
		"config.ignore_invalid":        {German: "filelist_ignore[%d] ist kein gültiges Muster: %q", English: "filelist_ignore[%d] is not a valid pattern: %q"},
		"config.hash_negative":         {German: "max_hash_file_size_bytes darf nicht negativ sein", English: "max_hash_file_size_bytes must not be negative"},
		"config.request_timeout":       {German: "request_timeout_seconds muss größer als 0 sein", English: "request_timeout_seconds must be greater than 0"},
		"config.retry_attempts":        {German: "retry_max_attempts muss mindestens 1 sein", English: "retry_max_attempts must be at least 1"},
		"config.retry_backoff":         {German: "Retry-Backoff-Werte dürfen nicht negativ sein", English: "retry backoff values must not be negative"},
		"config.watch_interval":        {German: "watch_interval_seconds muss mindestens 1 sein", English: "watch_interval_seconds must be at least 1"},
		"config.stable_negative":       {German: "file_stable_seconds darf nicht negativ sein", English: "file_stable_seconds must not be negative"},
		"config.log_values":            {German: "Log-Rotationswerte dürfen nicht negativ sein", English: "log rotation values must not be negative"},
		"config.state_empty":           {German: "state_file darf nicht leer sein", English: "state_file must not be empty"},
		"config.status_empty":          {German: "status_file darf nicht leer sein, wenn es gesetzt ist", English: "status_file must not be empty when set"},
		"config.webhook_invalid":       {German: "ungültige webhook_url %q: %w", English: "invalid webhook_url %q: %w"},
		"config.webhook_scheme":        {German: "ungültige webhook_url %q: Schema muss http oder https sein", English: "invalid webhook_url %q: scheme must be http or https"},
		"config.webhook_host":          {German: "ungültige webhook_url %q: Host fehlt", English: "invalid webhook_url %q: missing host"},
		"config.webhook_timeout":       {German: "webhook_timeout_seconds muss größer als 0 sein", English: "webhook_timeout_seconds must be greater than 0"},
		"config.backoff_initial":       {German: "failure_backoff_initial_minutes muss größer als 0 sein", English: "failure_backoff_initial_minutes must be greater than 0"},
		"config.backoff_max":           {German: "failure_backoff_max_minutes muss größer oder gleich failure_backoff_initial_minutes sein", English: "failure_backoff_max_minutes must be greater than or equal to failure_backoff_initial_minutes"},
		"config.heartbeat_negative":    {German: "watch_heartbeat_seconds darf nicht negativ sein", English: "watch_heartbeat_seconds must not be negative"},
		"config.same_state_log":        {German: "state_file und log_file müssen auf unterschiedliche Dateien zeigen", English: "state_file and log_file must point to different files"},
		"config.same_state_status":     {German: "state_file und status_file müssen auf unterschiedliche Dateien zeigen", English: "state_file and status_file must point to different files"},
		"config.same_status_log":       {German: "status_file und log_file müssen auf unterschiedliche Dateien zeigen", English: "status_file and log_file must point to different files"},
		"config.invalid_language":      {German: "ungültige Sprache %q: erlaubt sind de und en", English: "invalid language %q: allowed values are de and en"},
		"config.warn.inline_key":       {German: "api_key ist in der Konfigurationsdatei gespeichert; api_key_env oder api_key_file bevorzugen", English: "api_key is stored in the config file; prefer api_key_env or api_key_file"},
		"config.warn.permissions":      {German: "Konfigurationsdatei %s enthält einen API-Key, ist aber für Gruppe/Andere zugänglich (Modus %04o)", English: "config file %s contains an API key but is accessible by group/other (mode %04o)"},
	} {
		messages[key] = entry
	}
}
