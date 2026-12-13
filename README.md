# crowdnfo-cli

**Deutsch** | [English](README.en.md)

CLI-Tool, das Release-NFOs in konfigurierten Ordnern findet und NFO, MediaInfo und FileList bei CrowdNFO einreicht – einmalig (`scan`) oder dauerhaft im Hintergrund (`watch`). Ein interaktiver Einrichtungsassistent (`setup`) und eine Übersicht (`dashboard`/`stats`) ergänzen den Betrieb.

- Ein einzelnes Go-Binary, **keine externen Abhängigkeiten** (nur Standardbibliothek)
- Primär für Linux (systemd), läuft auch unter Windows (Task Scheduler)
- Reine Lesezugriffe auf die Quellordner: Dateien werden nie verschoben, umbenannt oder verändert
- Persistenter Verarbeitungsstatus verhindert doppelte Uploads über Neustarts hinweg
- Persistenter Fehler-Backoff, Lazy Hash/MediaInfo-Cache, Monitoring per JSON/Statusdatei/Webhook
- NFO-Upload funktioniert auch ohne Mediendatei oder MediaInfo

## Schnellstart

Auf einem Linux-Server ist kein Go und kein Compiler nötig. Fertige Binaries gibt es unter **https://github.com/M4TZ3-op/CrowdNFO-cli/releases**; der Installer lädt die neueste stabile Version, prüft die SHA-256-Summe und richtet den Hintergrunddienst ein:

```bash
curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
```

Beim ersten Start führt der Installer durch die Einrichtung. Danach stehen diese Befehle bereit:

```bash
# Startseite mit Status, Upload-Statistiken und verfügbaren Befehlen
crowdnfo-cli

# Einrichtung erneut öffnen oder Einstellungen ändern
sudo -u crowdnfo crowdnfo-cli setup --config /var/lib/crowdnfo-cli/config.json

# Erst dry-run, dann echter Lauf
sudo -u crowdnfo crowdnfo-cli scan --config /var/lib/crowdnfo-cli/config.json --dry-run
sudo -u crowdnfo crowdnfo-cli scan --config /var/lib/crowdnfo-cli/config.json

# Übersicht und Dienststatus
sudo -u crowdnfo crowdnfo-cli dashboard --config /var/lib/crowdnfo-cli/config.json
sudo systemctl status crowdnfo-cli
sudo journalctl -u crowdnfo-cli -f
```

`setup` schreibt den API-Key in eine separate Key-Datei mit Modus `0600` und zeigt ihn nie im Terminal an. Eine bestehende Konfiguration wird erst nach Bestätigung überschrieben. Der Installer ist für Linux mit systemd gedacht; für Entwicklung und manuelle Tests kann weiterhin aus dem Quellcode gebaut werden:

```bash
go build -o crowdnfo-cli ./cmd/crowdnfo-cli
./crowdnfo-cli setup
```

Manuelle Einrichtung bleibt möglich:

```bash
sudo mkdir -p /etc/crowdnfo-cli
sudo cp config.example.json /etc/crowdnfo-cli/config.json
sudo editor /etc/crowdnfo-cli/config.json   # scan_folders anpassen

# API-Key bereitstellen (empfohlen: Umgebungsvariable oder geschützte Datei)
export CROWDNFO_API_KEY='dein-key'
```

Beispielausgabe eines Laufs:

```
Release: Movie.Name.2024.1080p.BluRay.x264-GRP

  Upload     Status         Detail
  NFO        erfolgreich    status=Pending, fileId=8a3f…, releaseId=4711
  MediaInfo  erfolgreich    status=Pending, fileId=91c2…
  FileList   dupliziert     already submitted

Zusammenfassung
  Gefunden:   1 NFO-Datei(en), 1 gültige Releases
  Ergebnis:   hochgeladen 2 · dupliziert 1 · abgelehnt 0 · übersprungen 0 · fehlgeschlagen 0
✓ Ergebnis: OK
```

## Voraussetzungen

- Go 1.22+ zum Bauen; das fertige Binary benötigt keine Runtime
- Optional: MediaInfo CLI (`mediainfo`) für MediaInfo-Uploads
- Ein CrowdNFO-API-Key (Profilseite von CrowdNFO) und Netzwerkzugriff auf `https://crowdnfo.net/api`

Cross-Compile für Linux:

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -o crowdnfo-cli ./cmd/crowdnfo-cli
```

## Installation mit fertigen Binaries

Fertige Downloads gibt es unter **https://github.com/M4TZ3-op/CrowdNFO-cli/releases**. Auf dem Server werden weder Go noch ein Compiler noch der Quellcode benötigt.

Unterstützt werden:

| Plattform | Architektur | Installation |
|---|---|---|
| Linux | `amd64` (`x86_64`) | Ein-Befehl-Installer oder manuell |
| Linux | `arm64` (`aarch64`) | Ein-Befehl-Installer oder manuell |
| Windows | `amd64` | manuell (`.exe` im ZIP) |
| macOS | `amd64`, `arm64` | manuell |

Jedes Release enthält versionierte Archive, `SHA256SUMS` und `install.sh`. Die Archive enthalten zusätzlich `README.md`, `README.en.md` und die Docker-Dateien. Die Binaries enthalten Version, Commit und Build-Zeit; `crowdnfo-cli version` zeigt sie an.

### Ein-Befehl-Installation auf Linux

```bash
curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
```

Das Skript erkennt die Linux-Distribution und `amd64`/`arm64`, lädt die neueste **stabile** Version (keine Pre-Releases), prüft die SHA-256-Prüfsumme und bricht bei Abweichungen ab. Für die Ersteinrichtung wird ein Terminal benötigt; ohne TTY bricht der Installer mit einem Hinweis ab. Danach:

- installiert es das Binary nach `/usr/local/bin/crowdnfo-cli`,
- legt bei Bedarf den dedizierten, nicht privilegierten Systembenutzer `crowdnfo` mit der Gruppe `crowdnfo` an,
- startet bei fehlender Konfiguration den vorhandenen Einrichtungsassistenten als diesen Benutzer,
- richtet den systemd-Dienst `crowdnfo-cli` für `watch` ein und startet ihn,
- zeigt Distribution, alte und neue Version, Dienstbenutzer, Dienststatus, letzte Logs und die wichtigsten Befehle.

Mit `CROWDNFO_SERVICE_USER` kann stattdessen ein **vorhandener** Benutzer gewählt werden; dieser wird nicht angelegt. Der Dienst läuft nie unbeabsichtigt als root. Der Benutzer muss die Scan-Ordner lesen und die State-/Logpfade beschreiben können. Der Installer ändert keine Rechte an den Scan-Ordnern, sondern erklärt bei fehlendem Zugriff, wie man sie gezielt freigibt.

Das Repository ist öffentlich; der obige `curl`-Befehl funktioniert ohne GitHub-Anmeldung. Für private Forks oder eigene Mirrors kann der Installer weiterhin mit einem Token für Lesezugriff auf Releases verwendet werden (`GITHUB_TOKEN` oder `GH_TOKEN`).

### Konfiguration, API-Key und State

- Eine vorhandene Konfiguration unter `/etc/crowdnfo-cli/config.json` wird **unverändert** verwendet.
- Bei einer bestehenden Konfiguration müssen `state_file`, `status_file` und `log_file` auf Pfade zeigen, die der Dienstbenutzer beschreiben darf (empfohlen: `/var/lib/crowdnfo-cli`). Der Installer ändert diese Pfade nicht. Konfiguration und Key-Datei werden für den Dienst lesbar gemacht.
- Neuinstallationen legen die Konfiguration unter `/var/lib/crowdnfo-cli/config.json` ab und verlinken sie nach `/etc/crowdnfo-cli/config.json`. API-Key-Datei, State und Logs liegen dann unter `/var/lib/crowdnfo-cli` und gehören dem Dienstbenutzer.
- Der API-Key wird vom Setup in `/var/lib/crowdnfo-cli/api-key.txt` mit Modus `0600` gespeichert. Er steht weder in der systemd-Unit noch in Kommandozeilenargumenten.
- Vorhandene API-Key-Dateien, `state_file`, `status_file` und Logs werden weder überschrieben noch gelöscht.
- Der Installer führt keine unbemerkten Hintergrund-Updates aus.
- Vor dem Dienststart prüft der Installer die vorhandene Konfiguration mit `setup --non-interactive`. Fehlt der API-Key, wird die Einrichtung bei verfügbarem Terminal erneut gestartet; ohne Terminal bricht die Installation mit einem konkreten Hinweis ab, statt den Dienst wiederholt scheitern zu lassen.

### systemd-Bedienung

```bash
sudo systemctl status crowdnfo-cli
sudo journalctl -u crowdnfo-cli -f
sudo systemctl restart crowdnfo-cli
sudo systemctl stop crowdnfo-cli

# Übersicht und Einstellungen als Dienstbenutzer
sudo -u crowdnfo /usr/local/bin/crowdnfo-cli dashboard \
  --config /var/lib/crowdnfo-cli/config.json
sudo -u crowdnfo /usr/local/bin/crowdnfo-cli setup \
  --config /var/lib/crowdnfo-cli/config.json
```

Der Dienst läuft als `crowdnfo:crowdnfo`. Die Scan-Ordner müssen für diesen Benutzer lesbar sein; der Installer ändert daran nichts. Gezielte Freigabe:

```bash
sudo setfacl -R -m u:crowdnfo:rX /pfad/zum/scan-ordner
# oder, wenn eine lesende Gruppe existiert:
sudo usermod -aG MEDIEN_GRUPPE crowdnfo
sudo systemctl restart crowdnfo-cli
```

Der Dienst startet bei Abstürzen neu (`Restart=on-failure`) und beendet sich bei `systemctl stop` sauber. Status und Logs lassen sich mit den oben genannten Befehlen kopieren und weitergeben.

### Update

Einfach denselben Installer erneut ausführen:

```bash
curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
```

Der Installer zeigt die bisherige und die neue Version, lädt die neueste stabile Version, prüft die Prüfsumme, stoppt den Dienst kontrolliert, ersetzt Binary und Unit und startet den Dienst wieder. Schlägt Download, Prüfsummenprüfung, Binary-Installation oder Dienststart fehl, wird das vorherige Binary wiederhergestellt. Konfiguration, API-Key, State und Logs bleiben erhalten.

### Manueller Download

Falls der Installer nicht verwendet werden soll, lade Archiv und Prüfsummen direkt von der [Release-Seite](https://github.com/M4TZ3-op/CrowdNFO-cli/releases/latest) herunter. Beispiel für die aktuelle Version:

```bash
mkdir -p /tmp/crowdnfo && cd /tmp/crowdnfo
curl -fLO https://github.com/M4TZ3-op/CrowdNFO-cli/releases/download/v1.4.4/SHA256SUMS
curl -fLO https://github.com/M4TZ3-op/CrowdNFO-cli/releases/download/v1.4.4/crowdnfo-cli_1.4.4_linux_amd64.tar.gz
sha256sum -c SHA256SUMS --ignore-missing
tar -xzf crowdnfo-cli_1.4.4_linux_amd64.tar.gz
sudo install -m 0755 crowdnfo-cli_1.4.4_linux_amd64/crowdnfo-cli /usr/local/bin/crowdnfo-cli
crowdnfo-cli version
```

Für ARM-Server `linux_arm64` und die passende Versionsnummer verwenden. Windows-Nutzer entpacken das ZIP und starten `crowdnfo-cli.exe`. Die Einrichtung (`crowdnfo-cli setup`) und der API-Key erfolgen weiterhin lokal auf dem Zielsystem; der Key ist nicht im Binary enthalten.

### Release-Workflow

Der Workflow [`.github/workflows/release.yml`](.github/workflows/release.yml) baut bei einem Tag `v*` automatisch die Binaries, führt `gofmt`, `go vet` und `go test ./...` aus und veröffentlicht Archive plus `SHA256SUMS`. Version, Commit und Build-Zeit werden per `-ldflags` eingebettet:

```bash
# Version in cmd/crowdnfo-cli/main.go anpassen
git tag v1.4.4
git push origin v1.4.4
```

Tags mit `-` (z. B. `v1.3.1-rc1`) werden als Pre-Release markiert und vom Installer nicht als „latest“ gewählt. Der Release-Titel lautet `crowdnfo-cli v1.4.4`; die Assets enthalten dieselbe Versionsnummer.

Falls der Release-Schritt mit fehlenden Rechten abbricht: Im Repository unter **Settings → Actions → General → Workflow permissions** „Read and write permissions“ erlauben. Der Workflow fordert bereits `contents: write` an.

## Docker

Das Image wird mehrstufig gebaut und enthält im finalen Layer weder Go noch Quellcode. Es läuft als nicht privilegierter Benutzer `10001:10001` und beendet sich bei `SIGTERM` sauber. Fertige Images für `linux/amd64` und `linux/arm64` liegen in der GitHub Container Registry (GHCR).

Im Container verhält sich das Tool wie die lokale CLI: ohne Befehl erscheint die Startseite und bietet bei fehlender Einrichtung `setup` an; danach funktionieren `scan`, `watch`, `dashboard` und `state` mit denselben Optionen. Die Konfiguration liegt in `/config`, State und Logs in `/data` – ein `--config` ist im Container nicht nötig.

Fehlt die Konfiguration, startet `watch` nicht in einer Neustart-Schleife: Der Container zeigt die Startseite, wartet auf `/config/config.json` und startet die Überwachung automatisch, sobald die Einrichtung sie angelegt hat. In dieser Phase genügt:

```bash
docker compose run --rm crowdnfo-cli setup
```

Konsole im laufenden Container (auch bei Unraid über den Konsolen-Button):

```bash
docker exec -it crowdnfo-cli sh
crowdnfo-cli setup
```

### Fertiges Image nutzen (ohne Quellcode)

Mit Compose (empfohlen):

```bash
mkdir -p config media
curl -fsSL -o docker-compose.yml https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/docker-compose.yml

# ./media in docker-compose.yml auf den echten Download-Ordner zeigen lassen,
# z. B. /srv/downloads:/media:ro
sudo chown -R 10001:10001 config   # /config muss beschreibbar sein, damit setup speichern kann

docker compose pull
docker compose run --rm crowdnfo-cli start          # Startseite, bietet setup an
docker compose run --rm crowdnfo-cli setup          # API-Key, Scan-Ordner, Upload-Arten
docker compose run --rm crowdnfo-cli scan --dry-run # prüfen, was hochgeladen würde
docker compose run --rm crowdnfo-cli dashboard
```

Ohne Compose, direkt als CLI-Ersatz:

```bash
docker run -it --rm \
  --name crowdnfo-cli \
  -v "$PWD/config:/config" \
  -v /srv/downloads:/media:ro \
  -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4
```

Ohne Befehl startet die Startseite und anschließend eine Shell; fehlt die Konfiguration, wird die Einrichtung angeboten. Eine Shell direkt öffnest du mit `docker run -it --rm -v "$PWD/config:/config" ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 sh`. Einzelne Befehle funktionieren genauso wie lokal:

```bash
docker run -it --rm -v "$PWD/config:/config" -v /srv/downloads:/media:ro -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 setup
docker run --rm -v "$PWD/config:/config" -v /srv/downloads:/media:ro -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 scan --dry-run
docker run --rm -v "$PWD/config:/config" -v /srv/downloads:/media:ro -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 dashboard
```

Dauerbetrieb mit Compose:

```bash
docker compose up -d
docker compose ps
docker compose logs -f
```

Update auf eine neuere Version – Konfiguration, API-Key und das Volume mit State und Logs bleiben erhalten:

```bash
docker compose pull
docker compose up -d
```

Image-Tags: `1.4.4` (exakt), `1.4` (Patch-Updates, Standard im Compose-File) und `latest` (neueste stabile Version). Prereleases erhalten nur ihren eigenen Tag. Für reproduzierbare Installationen den exakten Tag oder den Digest verwenden: `CROWDNFO_IMAGE=ghcr.io/m4tz3-op/crowdnfo-cli@sha256:…`.

### Eigenes Image bauen

```bash
# Image bauen
docker build -t crowdnfo-cli:local .

# Version und Hilfe prüfen
docker run --rm crowdnfo-cli:local version
docker run --rm --env CROWDNFO_LANG=en crowdnfo-cli:local --help
```

Dauerbetrieb mit `docker run`: Konfiguration und Key liegen in `/config`, Scan-Ordner read-only in `/media`, State und Logs in `/data`:

```bash
mkdir -p config media
sudo chown -R 10001:10001 config

docker run -d --name crowdnfo-cli \
  --restart unless-stopped \
  --read-only \
  --tmpfs /tmp:size=32m,noexec,nosuid,nodev \
  --user 10001:10001 \
  --cap-drop ALL \
  --security-opt no-new-privileges \
  --volume "$PWD/config:/config" \
  --volume /srv/downloads:/media:ro \
  --volume crowdnfo-data:/data \
  crowdnfo-cli:local watch
```

Alternativ mit Compose aus dem Quellcode bauen (`docker-compose.build.yml`):

```bash
docker compose -f docker-compose.build.yml build
docker compose -f docker-compose.build.yml run --rm crowdnfo-cli setup
docker compose -f docker-compose.build.yml up -d --build
docker compose -f docker-compose.build.yml logs -f
```

Für den Serverbetrieb ohne Quellcode die Datei `docker-compose.yml` mit dem fertigen GHCR-Image verwenden (siehe oben).

`config.docker.example.json` verwendet `/config/api-key.txt`, `/data/state.json`, `/data/status.json` und `/data/crowdnfo-cli.log`. Der API-Key wird **nicht** in das Image, Dockerfile oder Compose-File geschrieben; er kommt aus einer geschützten Datei in `/config` oder aus `CROWDNFO_API_KEY`. Scan-Ordner werden nie beschrieben. Das benannte Volume `crowdnfo-data` erhält State, Status und Logs über Container-Neustarts hinweg.

Das Image setzt `CROWDNFO_CLI_CONFIG=/config/config.json`. Dadurch nutzen alle Befehle ohne `--config` automatisch die Container-Konfiguration. Ein anderer Pfad ist weiterhin möglich:

```bash
docker run --rm --env CROWDNFO_LANG=en \
  --volume "$PWD/config:/config" \
  --volume /srv/downloads:/media:ro \
  crowdnfo-cli:local scan --dry-run --config /config/config.json
```

Hinweise:

- Das Verzeichnis `config/` muss für UID/GID `10001` **beschreibbar** sein, damit `setup` Konfiguration und Key-Datei anlegen kann; `config/api-key.txt` selbst bleibt `0600`.
- Der Dienstbenutzer im Container benötigt Lesezugriff auf die eingebundenen Scan-Ordner. Der Container ändert keine Rechte.
- `docker compose down` entfernt das benannte Volume nicht; `docker compose down -v` löscht State und Logs und sollte nur bewusst verwendet werden.
- Für MediaInfo ist das CLI im Image enthalten. Eigene MediaInfo-Pfade können in der Konfiguration gesetzt werden.
- Sprache im Container: ohne Vorgabe gilt `language` aus der Konfiguration. `CROWDNFO_LANG=de`/`en` oder `--lang` im `command` überschreibt sie für den Lauf.
- Schlägt `docker compose pull` mit `unauthorized` fehl, ist das GHCR-Paket noch nicht öffentlich. Sichtbarkeit in den GitHub-Paketeinstellungen auf „Public“ stellen; alternativ einmalig `docker login ghcr.io` mit einem Token, das `read:packages` darf.
- Ein `docker compose up -d` zieht kein neues Image. Für Updates bewusst `docker compose pull` ausführen; es gibt keine automatischen Hintergrund-Updates.
- Läuft der Watch-Container, hält er `<state_file>.lock` (im Container `/data/state.json.lock`). Ein echter `scan` in einem zweiten Container bricht dann mit `another instance is already running` ab – den Watch vorher kurz stoppen. `scan --dry-run`, `dashboard` und `state list` laufen ohne Lock und funktionieren jederzeit.

## CLI

```
crowdnfo-cli <Befehl> [Optionen]

Befehle:
  start      Startseite mit Status und verfügbaren Befehlen (auch ohne Argument)
  scan       Einmaliger Scan der konfigurierten Ordner und Upload zu CrowdNFO
  watch      Dauerhafter Überwachungsmodus für unbeaufsichtigten Betrieb
  setup      Interaktive Ersteinrichtung (Konfiguration und API-Key)
  language   Sprache anzeigen oder ändern (de/en)
  dashboard  Upload-Statistiken, letzte Releases und offene Wiederholungen
  stats      Alias für dashboard
  state      Verarbeitungsstatus (list, forget, prune)
  version    Version anzeigen
```

| Option | Bedeutung |
|---|---|
| `--config PFAD` | Konfigurationsdatei; Standard `./crowdnfo-cli.json`, sonst `$CROWDNFO_CLI_CONFIG` |
| `--lang de\|en` | Sprache für diesen Aufruf; überschreibt `CROWDNFO_LANG` und `language` aus der Konfiguration |
| `--folder PFAD` | Scan-Ordner, mehrfach angebbar; überschreibt `scan_folders` |
| `--dry-run` | Nur `scan`: zeigt geplante Uploads und Ausschlüsse, führt **keine** Uploads, State-Writes, MediaInfo-Aufrufe oder Hash-Berechnungen aus |
| `--force` | Nur `scan`: ignoriert lokalen Erfolgsstatus und Fehler-Backoff (erneuter Upload-Versuch) |
| `--json` | Maschinenlesbare JSON-Ausgabe: `scan` einmalig, `watch` pro Aktivität als JSON Line, `state list` und `dashboard`/`stats` als JSON-Objekt |
| `--interval 60s` | Nur `watch`: Polling-Intervall, überschreibt `watch_interval_seconds` |
| `--non-interactive` | Nur `setup`: keine Eingaben lesen; prüft die vorhandene Konfiguration und nennt fehlende Pflichtangaben |
| `--no-interactive` | Nur `dashboard`/`stats`: kein Textmenü, nur die Übersicht ausgeben (automatisch bei Pipe/JSON) |
| `--limit N` | Nur `dashboard`/`stats`: Anzahl der angezeigten letzten Releases und offenen Wiederholungen (Standard: 5) |
| `--verbose` | Debug-Logging |

Exit-Codes: `0` = Lauf ohne Fehler, `1` = fehlgeschlagene Uploads, ausstehende Wiederholungen (Backoff) bzw. nicht erreichbarer Scan-Ordner, `2` = Nutzungs-/Konfigurationsfehler, `3` = Authentifizierungsfehler (API-Key). Ein Lauf mit fehlgeschlagenen Uploads oder ausstehenden Wiederholungen meldet nie „OK“. `setup` endet bei Abbruch mit `0`, bei fehlenden Pflichtangaben im nicht-interaktiven Modus mit `2`; `dashboard` liefert bei Lesefehlern `1`, bei Konfigurationsfehlern `2`.

`crowdnfo-cli version` zeigt die eingebettete Version sowie Commit und Build-Zeit der CI-Binaries, z. B. `crowdnfo-cli 1.4.4 (commit abc1234, built 2026-12-12T13:00:00Z)`.

`crowdnfo-cli state list` zeigt pro Release-Ordner die gespeicherten Artefakte (NFO, MediaInfo, FileList) mit Ergebnis, Zeitstempel und Fingerprint-Präfix, dazu offene Fehler mit nächstem Versuch und den Hash-Cache. `state list --json` liefert denselben Inhalt maschinenlesbar.

## Einrichtung mit `setup`

`setup` führt interaktiv durch die Ersteinrichtung und speichert erst am Ende. Der Befehl respektiert `--config` und sonst denselben Pfad-Fallback wie alle anderen Befehle (`./crowdnfo-cli.json` bzw. `$CROWDNFO_CLI_CONFIG`). Ohne Argumente zeigt `crowdnfo-cli` eine Startseite und bietet die Einrichtung an, wenn noch keine Konfiguration existiert.

```bash
crowdnfo-cli
crowdnfo-cli setup
crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json
```

Ablauf:

1. Sprache wählen (Deutsch/Englisch) und in der Konfiguration merken
2. API-Key verdeckt eingeben; ein vorhandener Key kann mit Enter beibehalten werden
3. API-Basis-URL (Standard `https://crowdnfo.net/api/releases`)
4. Ein oder mehrere Scan-Ordner, durch Komma getrennt; jeder Ordner wird auf Existenz und Lesbarkeit geprüft, bei Fehlern wird erneut gefragt
5. Upload-Arten: NFO, MediaInfo und FileList jeweils mit Ja/Nein
6. Kategorie (optional, nur die laut API gültigen Werte)
7. MediaInfo-Programm, falls MediaInfo-Uploads aktiv sind; ein vorhandenes `mediainfo` im `PATH` wird erkannt
8. FileHash-Verhalten inklusive Größenlimit
9. Optional erweiterte Werte: Watch-Intervall, Stabilitätszeit und Statusdatei
10. Zusammenfassung ohne Geheimnisse
11. Optionaler API-Verbindungstest (öffentlicher `GET /releases?pageSize=1`, kein Upload)
12. Bestätigung zum Speichern; danach wird ein Dry-Run angeboten

Sicherheit und Überschreiben:

- Die Key-Eingabe ist verdeckt und wird nie zurückgezeigt, geloggt oder in die Shell-History geschrieben.
- Der Key wird in einer separaten Datei mit Modus `0600` gespeichert, standardmäßig neben der Konfiguration als `api-key.txt`.
- Eine Umgebungsvariable `CROWDNFO_API_KEY` hat weiterhin Vorrang, falls sie gesetzt ist; das Setup speichert den Key trotzdem für den Dienstbetrieb.
- Eine bestehende Konfiguration wird nur nach ausdrücklicher Bestätigung überschrieben (Standard: nein). Bei Abbruch bleiben Konfiguration und eine eventuell geplante Key-Datei unverändert.
- Die Konfiguration wird vor dem Speichern validiert und atomar geschrieben.

Der optionale Verbindungstest prüft die Erreichbarkeit, **nicht** die Gültigkeit des Keys. Ein fehlgeschlagener Test verhindert das Speichern nicht.

Nicht-interaktiv:

```bash
crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json --non-interactive
```

Ohne Terminal (Pipe, Cron, Automatisierung) wartet `setup` nicht auf Eingaben. Es prüft die vorhandene Konfiguration einschließlich der Existenz/Lesbarkeit der Scan-Ordner und eines konfigurierten MediaInfo-Programms und nennt fehlende oder ungültige Pflichtangaben; bei vollständiger Konfiguration endet es ohne Änderung. Für den Dienstbetrieb `setup` als derselbe Benutzer ausführen, der später `watch` startet, damit die Key-Datei lesbar ist. Mit `CROWDNFO_NO_INTERACTIVE=1` lässt sich die interaktive Erkennung auch in Skripten erzwingen; `crowdnfo-cli` ohne Argument zeigt dann nur die Startseite bzw. den Setup-Hinweis.

## Sprache

Die Anwendung unterstützt Deutsch (`de`) und Englisch (`en`). Beim ersten interaktiven Start bzw. beim ersten `setup` wird die Sprache abgefragt und in der Konfiguration gespeichert. Spätere Aufrufe verwenden die gespeicherte Sprache.

```bash
# Sprache dauerhaft ändern
crowdnfo-cli language en
crowdnfo-cli language de --config /etc/crowdnfo-cli/config.json

# Nur für einen Aufruf
crowdnfo-cli dashboard --lang en
crowdnfo-cli --lang en scan --dry-run
CROWDNFO_LANG=en crowdnfo-cli scan --dry-run
```

Priorität: `--lang` vor `CROWDNFO_LANG`, danach `language` aus der Konfiguration. Ohne Angabe und ohne interaktives Terminal gilt **Deutsch** als dokumentierte Standardsprache. Die Auswahl ändert keine JSON-Schlüssel, Statuswerte, API-Felder, Exit-Codes oder technischen Werte.

## Dashboard und Statistiken

`dashboard` (Alias: `stats`) wertet ausschließlich den persistenten State, den optionalen Statusbericht und das Lockfile aus. Es werden keine Uploads ausgelöst und keine Quelldateien verändert.

```bash
crowdnfo-cli dashboard
crowdnfo-cli dashboard --json
crowdnfo-cli stats --limit 10 --no-interactive
```

Angezeigt werden:

- Uploads getrennt nach NFO, MediaInfo und FileList: erfolgreich, Duplikate, abgelehnt, offene Fehlschläge und Versuche
- Zeitpunkt des letzten Laufs aus `status_file` (falls konfiguriert und vorhanden), sonst als fehlend gekennzeichnet
- letzte Aktivität aus dem State sowie die zuletzt verarbeiteten Releases
- offene Wiederholungen mit nächstem Retry-Zeitpunkt; Fehlertexte werden gekürzt und bekannte lokale Pfade durch `<Pfad>` ersetzt
- Watcher-Status aus `<state_file>.lock`: PID, Startzeit, letzter Heartbeat und ob der Heartbeat veraltet ist

Wichtig zur Einordnung:

- Erfolgreich/Duplikat/Abgelehnt/Fehlgeschlagen sind der **aktuelle Stand pro Release und Upload-Art**, keine kumulierte Historie. Der State speichert pro Artefakt nur das letzte Ergebnis.
- Übersprungene Uploads speichert der State nicht. Die Spalte `Übersprungen*` stammt ausschließlich aus dem letzten gespeicherten Statusbericht; ohne Statusbericht steht dort `k. A.`.
- Offene Wiederholungen und Versuche zählen nur aktuell gespeicherte Fehler, nicht alle Fehlversuche der Vergangenheit.
- Fehlende Informationen werden als `k. A.`, „keine Daten“ oder „nicht konfiguriert“ ausgewiesen. Es werden keine Werte geschätzt.
- API-Keys erscheinen nie. Release-Namen sind sichtbar, lokale Verzeichnisse und State-/Status-/Logpfade werden in der Text- und JSON-Ausgabe nicht ausgegeben.

Beispielausgabe:

```
CrowdNFO Dashboard
Stand: 2026-01-02 18:04:11
  State: 12 Releases · letzte Aktivität: 2026-01-02 17:55:04 (vor 9m)
  Letzter Lauf:       2026-01-02 17:55:02 (watch, ok)
  Gefunden            3 NFO-Dateien, 2 gültige Releases
  Ergebnis            hochgeladen 4 · Duplikate 2 · abgelehnt 0 · übersprungen 1 · fehlgeschlagen 0 · offene Retries 1

Uploads
  Art        Hochgeladen  Duplikate  Abgelehnt  Fehlgeschlagen  Versuche  Übersprungen*  Nächster Retry
  NFO                10          2          0               0         0              0  -
  MediaInfo           8          1          0               0         0              0  -
  FileList            9          2          0               1         2              1  2026-01-02 18:10
  Gesamt             27          5          0               1         2              1  2026-01-02 18:10
  * Übersprungen stammt aus dem letzten Statusbericht; der State speichert diesen Zustand nicht. k. A. = keine Daten.
  Fehlgeschlagen/Versuche zählen nur offene Wiederholungen, nicht die gesamte Historie.

Zuletzt verarbeitete Releases:
  Release                          Zuletzt              Status
  Show.S01E02.1080p.WEB-GRP        2026-01-02 17:55:04  NFO=hochgeladen MediaInfo=hochgeladen FileList=hochgeladen
  Movie.Name.2024.1080p.BluRay-GRP 2026-01-02 17:40:13  NFO=Duplikat MediaInfo=hochgeladen FileList=Duplikat

Offene Wiederholungen
! Offene Wiederholungen: 1 · nächster Versuch: 2026-01-02 18:10:00 (in 6m)
  ! Broken.Release.2024-GRP · FileList · Versuche: 2 · nächster Versuch: 2026-01-02 18:10:00 (in 6m)
    Fehler: HTTP 500

Watcher
  Status               aktiv
  PID                  4242
  Gestartet            2026-01-02 06:00:01
  Letzter Heartbeat    2026-01-02 18:03:41 (vor 30s)
```

Die Startseite `crowdnfo-cli` ohne Argument zeigt dieselbe Übersicht, ergänzt um API-Key-Status, Konfigurationshinweise und die wichtigsten Befehle. Bei fehlender Konfiguration bietet sie die Einrichtung an; bei nicht-interaktivem Aufruf nennt sie stattdessen `crowdnfo-cli setup`.

`--json` liefert ein Objekt mit `generated_at`, `state_configured`, `status_configured`, `total_releases`, `artifacts` (pro Upload-Art), `totals`, `last_activity`, `last_run`, `recent_releases`, `open_retry_count`, `next_retry`, `open_retries`, `watcher` und `warnings`. Pro Upload-Art enthält `skipped_last_run` die Zahl aus dem letzten Statusbericht oder `null`. Nicht verfügbare Felder werden weggelassen oder als `null` ausgegeben, nicht erfunden.

Im Terminal startet nach der Übersicht ein kleines Textmenü:

```
Menü: [1] Übersicht  [2] Upload-Historie  [3] Offene Fehler  [4] Aktualisieren  [5] Beenden
Auswahl [1]:
```

Bei Pipe, `--json` oder `--no-interactive` gibt es kein Menü, sondern genau eine Text- bzw. JSON-Ausgabe. `dashboard`/`stats` teilen sich State und Status mit `scan`, `watch` und `state list`; es gibt keine zweite Statusquelle.

## Konfiguration

JSON, snake_case. Unbekannte Schlüssel sind ein Fehler (Tippfehler-Schutz). Relative Pfade für `state_file`, `status_file`, `log_file` und `api_key_file` beziehen sich auf das Verzeichnis der Konfigurationsdatei. `setup` löst diese Pfade beim Speichern auf und schreibt absolute Pfade. Die Datei darf UTF-8 (optional mit BOM) oder UTF-16 mit BOM sein – praktisch, weil Windows PowerShell 5.1 standardmäßig UTF-16 schreibt. `state_file`, `status_file` und `log_file` müssen auf unterschiedliche Dateien zeigen.

| Schlüssel | Default | Bedeutung |
|---|---|---|
| `scan_folders` | – | Liste der rekursiv zu durchsuchenden Ordner (erforderlich, außer `--folder` wird genutzt) |
| `language` | `de` | Sprache der sichtbaren Ausgaben: `de` oder `en` |
| `api_base_url` | `https://crowdnfo.net/api/releases` | Basis-URL der Release-Endpunkte |
| `api_key_env` | `CROWDNFO_API_KEY` | Umgebungsvariable mit dem API-Key (höchste Priorität) |
| `api_key_file` | `""` | Datei mit dem API-Key (0600 empfohlen), genutzt wenn die Env-Variable leer ist |
| `api_key` | `""` | Inline-Key in der Config; möglich, aber unsicher (Warnung beim Start) |
| `category` | `""` | Feste Kategorie als Fallback; leer = Feld weglassen |
| `category_mappings` | `[]` | Geordnete Liste `{category, keywords}`; erstes passendes Keyword gewinnt |
| `upload_nfo` | `true` | NFO-Upload aktiv |
| `upload_mediainfo` | `true` | MediaInfo-Upload aktiv |
| `upload_filelist` | `true` | FileList-Upload aktiv |
| `filelist_ignore` | `[]` | Case-insensitive Glob-Muster, die aus der FileList ausgeschlossen werden (siehe unten) |
| `media_info_path` | `""` | Pfad zur MediaInfo-CLI; leer = `mediainfo` aus `PATH` |
| `media_info_timeout_seconds` | `120` | Timeout für den MediaInfo-Aufruf |
| `compute_file_hash` | `false` | SHA-256 der Hauptdatei (Video/Audio, auch ISO/IMG) berechnen und mitsenden |
| `max_hash_file_size_bytes` | `8589934592` | Hash-Limit; `0` = unbegrenzt (deaktivieren über `compute_file_hash`) |
| `state_file` | `crowdnfo-cli-state.json` | Persistenter Verarbeitungsstatus |
| `status_file` | `""` | Optionaler JSON-Status des letzten Laufs (Monitoring), z. B. `status.json` |
| `log_file` | `crowdnfo-cli.log` | Logdatei; `""` deaktiviert Datei-Logging |
| `log_max_size_bytes` | `5242880` | Rotationsschwelle pro Logdatei |
| `log_max_backups` | `5` | Anzahl aufbewahrter Rotationen (`*.log.1` … `*.log.N`); `0` = beim Rotieren löschen |
| `webhook_url` | `""` | Optionaler Webhook (HTTP POST mit JSON-Report nach jedem Lauf bzw. jeder Watch-Aktivität) |
| `webhook_timeout_seconds` | `10` | Timeout für den Webhook-Aufruf |
| `watch_interval_seconds` | `60` | Polling-Intervall im Watch-Modus |
| `file_stable_seconds` | `15` | Dateien müssen so lange unverändert sein, bevor ein Release verarbeitet wird |
| `watch_heartbeat_seconds` | `3600` | Intervall für die „watcher alive“-Logzeile; `0` = deaktiviert |
| `failure_backoff_initial_minutes` | `1` | Erste Wartezeit nach einem fehlgeschlagenen Artefakt |
| `failure_backoff_max_minutes` | `60` | Obergrenze des persistenten Fehler-Backoffs |
| `request_timeout_seconds` | `120` | HTTP-Timeout pro Anfrage |
| `retry_max_attempts` | `4` | Maximale Versuche bei Netzwerk-/429-/5xx-Fehlern |
| `retry_initial_backoff_ms` | `1000` | Startwert für exponentielles Backoff |
| `retry_max_backoff_ms` | `30000` | Obergrenze für Backoff |

### Kategorien

Erlaubt sind ausschließlich die API-Werte `Movies`, `TV`, `Games`, `Software`, `Music`, `Books`, `Audiobooks`, `Other`, `Unknown`. Andere Werte brechen den Start mit einer klaren Meldung ab.

Auflösung:

1. `category_mappings` in Reihenfolge – das erste Mapping, dessen Keyword (case-insensitive Teilstring) im Pfad **unterhalb des Scan-Ordners inklusive Release-Ordner** vorkommt, gewinnt.
2. sonst `category`.
3. sonst wird das optionale Feld weggelassen – es wird keine Kategorie geraten.

```json
{
  "scan_folders": ["/srv/downloads"],
  "category_mappings": [
    { "category": "TV", "keywords": ["tv", "sonarr"] },
    { "category": "Movies", "keywords": ["movies", "radarr"] }
  ]
}
```

Für `/srv/downloads/movies/Film.2024-GRP` greift `Movies`, für `/srv/downloads/tv/Show.S01E01-GRP` greift `TV`.

### FileList-Ignore-Regeln

`filelist_ignore` schließt Dateien und Ordner aus der FileList aus (Standard: keine Ausschlüsse). Die Muster sind case-insensitive; `/` und `\` sind als Trenner erlaubt:

- **ohne `/`**: trifft Datei- oder Ordnernamen auf jeder Ebene, z. B. `*.tmp`, `Thumbs.db`, `@eaDir`
- **mit `/`**: trifft den relativen Pfad, z. B. `Sub/*.sfv`
- **mit abschließendem `/`**: nur Ordner, z. B. `@eaDir/`

```json
"filelist_ignore": ["*.tmp", "Thumbs.db", ".DS_Store", "@eaDir/"]
```

Ausgeschlossene Einträge erscheinen nicht in der FileList; die Zusammenfassung nennt die Anzahl, `--verbose` zeigt Pfad und Regel. Unabhängig von der Konfiguration schließt das Tool seine eigenen Dateien (State, Status, Lockfile, Logdatei und Rotationen sowie Config- und API-Key-Datei) immer aus – auch wenn sie innerhalb eines Release-Ordners liegen.

### API-Key

Priorität: `api_key_env` → `api_key_file` → `api_key`. Der Key wird nie geloggt, nie in Statusausgaben angezeigt und in Serverfehlermeldungen redigiert. Für systemd:

```bash
sudo install -m 0600 -o root -g crowdnfo deploy/crowdnfo-cli.env.example /etc/crowdnfo-cli/crowdnfo-cli.env
sudo editor /etc/crowdnfo-cli/crowdnfo-cli.env   # CROWDNFO_API_KEY setzen
```

## Release-Erkennung

Ein Ordner gilt nur dann als Release, wenn er eine NFO mit exakt passendem Namen enthält:

```
<ReleaseName>/<ReleaseName>.nfo
```

- Groß-/Kleinschreibung der NFO wird ignoriert, der Ordnername bestimmt den Release-Namen.
- Zeigt ein Scan-Ordner direkt auf einen Release-Ordner, gilt dessen Name.
- **Lokale Namensregel:** keine Leerzeichen, nur `A–Z a–z 0–9 . _ -`, kein führender/abschließender Punkt, keine `..`, maximal 500 Zeichen. Die CrowdNFO-API verbietet Leerzeichen nicht – dieses Tool tut es bewusst.
- Übersprungen werden u. a. `mkv.nfo`, `readme.nfo`, `proof.nfo`, `sample.nfo`, NFOs in `Sample`/`Proof`-Ordnern, NFOs deren Name nicht zum Ordnernamen passt, leere NFOs (0 Byte oder nur Whitespace) sowie mehrdeutige Treffer (z. B. `Foo.nfo` und `foo.nfo` auf case-sensitiven Dateisystemen). Jeder Skip erscheint mit Begründung.
- Aus mehreren NFOs in einem Ordner wird nie ein Name geraten.
- Als Haupt-Mediendatei gilt die größte Video- oder Audiodatei im Release-Ordner (gleich große Dateien werden deterministisch aufgelöst). `sample`-Dateien und `Sample`/`Proof`-Unterordner werden ignoriert.

Die FileList wird ausschließlich aus Dateien **innerhalb des Release-Ordners** erzeugt. Benachbarte Releases oder der übergeordnete Sammelordner fließen nie ein.

## Uploads

Alle drei Upload-Arten sind unabhängig: Ein Fehler bei NFO, MediaInfo oder FileList verhindert die jeweils anderen nicht.

| Artefakt | Endpunkt | Inhalt |
|---|---|---|
| NFO | `POST {api_base_url}/{releaseName}/files` | Multipart: `FileType=NFO`, `OriginalFileName=<echter NFO-Dateiname>`, `File`, optional `Category` und `FileHash` |
| MediaInfo | derselbe Endpunkt | Multipart: `FileType=MediaInfo`, `File` = MediaInfo-JSON, Teil-Dateiname `<ReleaseName>.json`; `OriginalFileName` wird weggelassen |
| FileList | `POST {api_base_url}/{releaseName}/filelists` | JSON `{releaseName, category?, fileHash?, entries:[{filePath, fileSizeBytes}]}` |

Eigenschaften:

- Der Release-Name wird als URL-Pfadsegment sicher kodiert (`url.PathEscape`).
- Der API-Key wird als Header `X-Api-Key` gesendet.
- FileList-Pfade sind relativ zum Release-Ordner, immer mit `/`, mit echten Byte-Größen. Pfade über 500 Zeichen lassen den FileList-Upload fehlschlagen (statt Dateien stillschweigend zu entfernen).
- `FileHash` ist ausschließlich der SHA-256 der **Hauptdatei**, nie der NFO. Als Hauptdatei gilt die größte Datei aus Video/Audio **und ISO/IMG** – damit funktioniert der Hash auch für Games-/Software-Releases ohne Mediendatei. MediaInfo wird weiterhin nur für Video/Audio erzeugt. Ohne Hauptdatei, bei deaktivierter Berechnung oder Überschreiten von `max_hash_file_size_bytes` wird kein Hash gesendet. Der Hash wird nur berechnet, wenn tatsächlich ein Upload ansteht, und über Pfad+Größe+mtime gecacht.
- MediaInfo-JSON entsteht über `mediainfo --Output=JSON <datei>` und wird auf gültiges JSON mit `media`-Abschnitt geprüft. Fehlt die Mediendatei oder das Programm, wird nur der MediaInfo-Upload übersprungen – die Begründung steht in der Ausgabe. Die Erzeugung wird über die Identität der Mediendatei (Pfad, Größe, mtime) gecacht.
- Ein NFO-Upload benötigt weder Mediendatei noch MediaInfo.

## Duplikate und Status

Der Status liegt in `state_file` (JSON, Modus 0600, atomare Writes) und enthält pro Release-Ordner:

- Release-Name
- pro Artefakt einen **Content-Fingerprint** (SHA-256 von NFO-Inhalt, MediaInfo-JSON bzw. kanonischer FileList) sowie Ergebnis (`uploaded`, `duplicate`, `rejected`) und Zeitstempel
- offene Fehler mit Versuchszähler und nächstem Versuch (persistenter Backoff)
- den Hash-Cache der Hauptdatei

Damit gilt:

- Unveränderte Dateien werden nach einem Neustart ohne API-Aufruf übersprungen („bereits verarbeitet“).
- Geänderte Inhalte werden erneut eingereicht; unveränderte MediaInfo-Daten werden ohne erneuten MediaInfo-Aufruf erkannt.
- Fehlgeschlagene Uploads werden **nicht** als verarbeitet gespeichert und beim nächsten Lauf erneut versucht – zunächst nach dem konfigurierten Backoff.
- Antworten der API werden als Duplikat gewertet, wenn `isNewFile`/`isNewFileList` `false` ist oder die API den bekannten `400`-Text „already submitted“ liefert. Duplikate zählen in der Zusammenfassung als „dupliziert“, nicht als neuer Erfolg.
- `status=Rejected` der API wird als **abgelehnt** gezählt (eigener Zähler, Warn-Log) und im State als `rejected` gespeichert. Es ist kein Upload-Fehler und führt nicht zu Exit-Code 1; ein erneuter Upload desselben Inhalts wird nicht automatisch versucht.
- Eine beschädigte State-Datei wird nach `<state_file>.corrupt-<zeitstempel>` verschoben, danach startet der Status leer (Warnung im Log).

## Fehler-Backoff

Fehlgeschlagene Artefakte werden nicht bei jedem Watch-Zyklus erneut versucht. Pro Release und Artefakt speichert der State:

- Anzahl der Fehlversuche
- Zeitpunkt des nächsten Versuchs
- letzte Fehlermeldung
- den Fingerprint des betroffenen Inhalts

Die Wartezeit beginnt bei `failure_backoff_initial_minutes` und verdoppelt sich bis `failure_backoff_max_minutes`. Ändert sich der Inhalt (NFO-Fingerprint, Medien-Identität bzw. FileList), wird sofort erneut versucht. `scan --force` ignoriert Status und Backoff vollständig; `state forget <ordner>` entfernt den Eintrag gezielt. Ein Lauf, der nur zurückgestellte Wiederholungen findet, meldet „Ergebnis: AUSSTEHEND“ und Exit-Code 1.

## State-Wartung

```bash
# Einen Release-Ordner gezielt erneut versuchen lassen
crowdnfo-cli state forget /data/downloads/Release.Name --config /etc/crowdnfo-cli/config.json

# Einträge für nicht mehr vorhandene Release-Ordner anzeigen/entfernen
crowdnfo-cli state prune --missing --dry-run --config /etc/crowdnfo-cli/config.json
crowdnfo-cli state prune --missing --config /etc/crowdnfo-cli/config.json

# Alte Einträge entfernen (90 Tage, 12 Wochen oder Go-Duration)
crowdnfo-cli state prune --older-than 90d --config /etc/crowdnfo-cli/config.json
```

`state prune` entfernt bei kombinierten Kriterien alles, was auf mindestens eines zutrifft. `state list --json` liefert den vollständigen Status maschinenlesbar.

Kompletter Reset (führt zu erneuten Upload-Versuchen, die die API ggf. als Duplikat meldet):

```bash
sudo systemctl stop crowdnfo-cli
sudo mv /var/lib/crowdnfo-cli/state.json /var/lib/crowdnfo-cli/state.json.bak
sudo systemctl start crowdnfo-cli
```

## Watch-Modus und Dateistabilität

`watch` pollt die Scan-Ordner im konfigurierten Intervall. Ein Release wird erst verarbeitet, wenn **alle Dateien im Release-Ordner** mindestens `file_stable_seconds` unverändert sind (Größe und mtime) und in mindestens zwei aufeinanderfolgenden Zyklen identisch beobachtet wurden. Änderungen setzen die Wartezeit zurück. So werden halb geschriebene Downloads nicht verarbeitet. `scan` prüft die Stabilität nicht und verarbeitet sofort – für laufende Downloads daher `watch` verwenden.

Nach erfolgreicher Verarbeitung merkt sich der Prozess den Dateistand: Unveränderte Releases erzeugen keine wiederholten Logzeilen. Ändert sich der Ordnerinhalt, wird er erneut geprüft (der State verhindert doppelte Uploads unveränderter Inhalte). Fehlgeschlagene Releases bleiben zur Wiederholung vorgemerkt und werden nach Ablauf des Backoffs erneut versucht.

State-, Status-, Config-, Key- und Logdateien (inklusive Rotationen) werden aus den Stabilitäts-Snapshots und der FileList ausgeschlossen – auch wenn sie innerhalb eines Scan-Ordners liegen. Beim Start erscheint eine Warnung, wenn `state_file`, `status_file`, `config_file`, `api_key_file` oder `log_file` innerhalb eines Scan-Ordners liegen; ein separates Verzeichnis wird empfohlen.

Parallel-Läufe verhindert ein Lockfile `<state_file>.lock` mit PID und Heartbeat (alle 30 s). Ein veralteter Heartbeat (älter als 5 Minuten) wird übernommen. `scan` bricht mit Exit-Code 1 ab, wenn bereits eine Instanz läuft.

SIGINT/SIGTERM beenden den Watch-Modus sauber: Das laufende Release wird abgeschlossen, der Status ist bereits nach jedem Artefakt persistiert, die letzte Zusammenfassung wird ausgegeben.

## Hintergrundbetrieb unter Linux (systemd, empfohlen)

Der Ein-Befehl-Installer aus dem Abschnitt [Installation mit fertigen Binaries](#installation-mit-fertigen-binaries) übernimmt Verzeichnisse, systemd-Unit und Start automatisch. Die folgenden Schritte sind die manuelle Variante.

```bash
sudo groupadd --system crowdnfo 2>/dev/null || true
sudo useradd --system --gid crowdnfo --home-dir /var/lib/crowdnfo-cli \
  --no-create-home --shell /usr/sbin/nologin crowdnfo 2>/dev/null || true
sudo install -d -m 0755 /etc/crowdnfo-cli
sudo install -d -m 0750 -o crowdnfo -g crowdnfo /var/lib/crowdnfo-cli
sudo install -m 0755 crowdnfo-cli /usr/local/bin/crowdnfo-cli
sudo install -m 0644 deploy/crowdnfo-cli.service /etc/systemd/system/crowdnfo-cli.service
sudo -u crowdnfo /usr/local/bin/crowdnfo-cli setup \
  --config /var/lib/crowdnfo-cli/config.json
sudo ln -sfn /var/lib/crowdnfo-cli/config.json /etc/crowdnfo-cli/config.json
```

Die mitgelieferte Unit läuft bereits als `crowdnfo:crowdnfo`. Für einen vorhandenen Benutzer stattdessen `User=`/`Group=` in der Unit anpassen und `/var/lib/crowdnfo-cli` entsprechend berechtigen.

Der Dienstbenutzer muss `/var/lib/crowdnfo-cli` beschreiben und die Scan-Ordner lesen können. Der Setup-Assistent prüft die Lesbarkeit der Scan-Ordner bereits für diesen Benutzer.

Für den Dienst absolute Pfade verwenden, damit `ProtectSystem=strict` nicht in die Quere kommt:

```json
{
  "state_file": "/var/lib/crowdnfo-cli/state.json",
  "status_file": "/var/lib/crowdnfo-cli/status.json",
  "log_file": "/var/lib/crowdnfo-cli/crowdnfo-cli.log"
}
```

Dann:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now crowdnfo-cli
journalctl -u crowdnfo-cli -f
```

`Restart=on-failure` startet nach Abstürzen neu; der State verhindert doppelte Uploads. Bei Bedarf in der Unit `ReadOnlyPaths=/srv/downloads` ergänzen.

Für den Key im Dienstbetrieb schreibt `setup` die Key-Datei mit `0600` in das Konfigurationsverzeichnis. Alternativ kann `CROWDNFO_API_KEY` in einer Env-Datei (`0600`, Besitzer root) gesetzt oder `api_key_file` auf eine für den Dienstbenutzer lesbare Datei gezeigt werden. Den Assistenten dafür als Dienstbenutzer ausführen.

## Hintergrundbetrieb unter Windows (Task Scheduler)

```powershell
Copy-Item config.example.json C:\ProgramData\CrowdNFO\config.json
# scan_folders, state_file, status_file und log_file anpassen, z. B. C:\ProgramData\CrowdNFO\state.json
[Environment]::SetEnvironmentVariable("CROWDNFO_API_KEY", "dein-key", "Machine")

.\deploy\install-windows-task.ps1 `
  -ExePath "C:\Program Files\CrowdNFO\crowdnfo-cli.exe" `
  -ConfigPath "C:\ProgramData\CrowdNFO\config.json"
```

Alternativ ohne Skript:

```powershell
schtasks /Create /SC ONSTART /TN "CrowdNFO CLI Watch" /RU SYSTEM ^
  /TR "\"C:\Program Files\CrowdNFO\crowdnfo-cli.exe\" watch --config \"C:\ProgramData\CrowdNFO\config.json\""
```

Hinweise: Der Task läuft als `SYSTEM`; der API-Key muss für dieses Konto verfügbar sein (Machine-Env oder `api_key_file` mit restriktiven Rechten). `MultipleInstances IgnoreNew` verhindert Doppelstarts zusätzlich zum Lockfile. `setup` als Administrator ausführen, wenn die Konfiguration unter `C:\ProgramData` liegt; für den Maschinen-Env-Weg den Key zusätzlich als Machine-Variable setzen oder eine Key-Datei mit Leserechten für `SYSTEM` verwenden.

## Logging

- Konsole: Logs nach `stderr`, Zusammenfassungen nach `stdout`
- Datei: `log_file` (0600), Rotation bei `log_max_size_bytes` nach `*.log.1`, `*.log.2`, … bis `log_max_backups`; ältere Dateien werden gelöscht
- Pro Release und Artefakt eine Zeile mit Ergebnis und Begründung; `--verbose` ergänzt Debug-Details
- Der API-Key erscheint in keinem Logeintrag und in keiner Fehlermeldung

## Monitoring und Benachrichtigungen

- **`--json`**: `scan` gibt genau ein JSON-Objekt aus, `watch` eine JSON-Zeile pro Aktivität. Enthalten sind `result` (`ok`/`pending`/`failed`/`dry-run`), `mode`, die Zähler (`uploaded`, `duplicates`, `rejected`, `skipped`, `failed`, `planned`, `pending_retries`), pro Release die Artefaktstatus und `skipped_nfos` mit Begründungen.
- **`dashboard --json`**: read-only Übersicht aus State, Statusbericht und Lockfile (siehe oben), ohne API-Key und ohne lokale Verzeichnispfade.
- **`status_file`**: optionaler JSON-Status des letzten Laufs (atomar geschrieben, Modus 0600) – ideal für Healthchecks/Monitoring. Bei `watch` wird er nach jeder Aktivität aktualisiert.
- **`webhook_url`**: optionaler HTTP-POST mit demselben JSON-Report nach jedem `scan` bzw. jeder Watch-Aktivität. Der Report enthält Release-Namen und lokale Pfade, aber keine API-Keys. Webhook-Fehler werden geloggt und beeinflussen den Upload-Status nicht.
- **Heartbeat**: `watch_heartbeat_seconds` schreibt regelmäßig eine „watcher alive“-Logzeile mit der Anzahl seit dem Start verarbeiteter Releases.
- **Exit-Codes**: `0` ok, `1` Upload-/Scanfehler, `2` Konfiguration/Nutzung, `3` Authentifizierung.

```json
{"generated_at":"2026-01-01T12:00:00Z","mode":"scan","result":"ok","found_nfos":3,"valid_releases":2,"uploaded":5,"duplicates":1,"rejected":0,"skipped":0,"failed":0,"pending_retries":0}
```

Die Artefaktstatus im JSON sind `uploaded`, `duplicate`, `rejected`, `skipped`, `failed`, `planned`.

## Fehlerbehandlung

| Situation | Verhalten |
|---|---|
| Netzwerkfehler, Timeout, HTTP 408/429/5xx | Retry mit exponentiellem Backoff und Jitter, maximal `retry_max_attempts`; `Retry-After` wird respektiert (max. 5 Minuten) |
| HTTP 401/403 | Kein Retry; klare Meldung „API-Key prüfen“, Exit-Code 3 |
| HTTP 400/404 (außer Duplikat) | Kein Retry; Servermeldung wird angezeigt |
| HTTP 400/409 „already submitted“ | Duplikat, kein Fehler |
| `isNewFile`/`isNewFileList = false` | Duplikat, kein Fehler |
| HTTP 200/201/202 | Erfolg; `status` (`Pending`/`Accepted`/`Rejected`) wird protokolliert; eine 2xx-Antwort ohne JSON wird als Fehler behandelt, damit kein falscher Erfolg gemeldet wird |
| `status=Rejected` | Wird als „abgelehnt“ gezählt und als `rejected` gespeichert; kein Upload-Fehler, kein Exit-Code 1, kein automatischer Retry desselben Inhalts |
| Fehler eines Artefakts | Andere Artefakte werden weiterhin versucht; Ergebnis wird als fehlgeschlagen gezählt, der Lauf endet mit Exit-Code 1, und der nächste Versuch wird persistent zurückgestellt (Backoff) |

## Sicherheit

- API-Key bevorzugt über `CROWDNFO_API_KEY` oder `api_key_file` (0600); Inline-`api_key` erzeugt eine Warnung.
- `setup` liest den Key verdeckt, zeigt und loggt ihn nie und schreibt eine neue Key-Datei atomar mit `0600` erst nach der letzten Bestätigung. Ein vorhandener Inline-Key kann in die Key-Datei migriert werden.
- `dashboard`/`stats` geben keine API-Keys aus und ersetzen bekannte lokale Pfade in Fehlertexten durch `<Pfad>`.
- Empfohlene Rechte: Config und Key-Datei `0600` im Besitz des Dienstbenutzers `crowdnfo`, Env-Datei `0600` im Besitz von root, State/Status/Logs `0600` im Besitz des Dienstbenutzers. Der Installer legt den dedizierten Benutzer `crowdnfo` bei Bedarf an; mit `CROWDNFO_SERVICE_USER` kann ein vorhandener Benutzer gewählt werden.
- `scan`/`watch`/`dashboard` verändern keine Quelldateien; sie schreiben State, Status, Logs und Lockfile. `setup` schreibt zusätzlich die Konfiguration und optional die Key-Datei.
- Eine beschädigte State-Datei wird beim Öffnen (auch von `dashboard`) nach `<state_file>.corrupt-<zeitstempel>` verschoben; das ist die einzige Reparaturmaßnahme.
- Quellordner niemals als State-/Status-/Log-/Key-Ziel konfigurieren; das Tool warnt beim Start, falls doch, und schließt seine eigenen Dateien (inkl. Config und API-Key-Datei) aus FileList und Snapshots aus.
- Der Webhook-Report enthält Release-Namen und lokale Pfade – die Ziel-URL entsprechend vertrauenswürdig wählen.

## API-Hinweise (verifiziert)

Geprüft gegen `https://crowdnfo.net/api/swagger/v1/swagger.json` (OpenAPI 3.0.4, Server `/api`) und den Referenzclient `pixelhunterX/crowdclient-sabnzbd`:

- `POST /releases/{releaseName}/files`: `multipart/form-data`; `File` und `FileType` (`NFO`/`MediaInfo`) sind erforderlich; `OriginalFileName` ist für NFOs erforderlich; `FileHash` ist die optionale SHA-256 der Hauptdatei; `Category` ist optional.
- `POST /releases/{releaseName}/filelists`: JSON mit erforderlichem `entries`; `releaseName`, `category`, `fileHash` optional; `entries` enthalten `filePath` (relativ, max. 500 Zeichen) und `fileSizeBytes` (int64).
- Kategorien: `Movies`, `TV`, `Games`, `Software`, `Music`, `Books`, `Audiobooks`, `Other`, `Unknown`.
- Erfolgsantworten: `FileSubmissionResultDto` (`isNewFile`, `status`, IDs) bzw. `FileListSubmissionResultDto` (`isNewFileList`, `entryCount`, IDs). Die FileList-Doku nennt zusätzlich `202 Accepted`; das Tool akzeptiert 200/201/202.
- Die Swagger-Doku nennt als Security-Schema nur `Bearer`; der API-Key wird – wie im Referenzclient und laut CrowdNFO-Profil – über `X-Api-Key` gesendet. Der Key wird im CrowdNFO-Profil erzeugt.
- Das Leerzeichenverbot ist eine **lokale Regel dieses Tools**, keine CrowdNFO-API-Regel.

## Entwicklung

```bash
gofmt -l .                 # muss leer sein
go vet ./...
go test ./...
go build ./...
GOOS=linux GOARCH=amd64 go build ./...   # Cross-Build prüfen
```

Testabdeckung (Auszug): Config-Encoding (UTF-8/UTF-16/BOM), Namens-/NFO-Validierung (inkl. leerer NFOs), Ordnerzuordnung und Medien-/Hauptdateiwahl (inkl. ISO/IMG), FileList-Pfade/-Größen/Ignore-Regeln, Multipart-/JSON-Request-Aufbau, Retry-/Duplikat-/Auth-Verhalten, persistenter Fehler-Backoff über Neustarts, Lazy Hash-/MediaInfo-Cache, Rejected-Zählung, Stabilitätslogik inkl. Tool-Datei-Ausschluss, State-Persistenz/-Wartung, Statusdatei/Webhook/JSON-Ausgabe, Dry-Run und Watch-Integration. Zusätzlich: Setup-Pflichtfelder, ungültige Ordner, Abbruch ohne Überschreiben, Key-Datei/Env/Inline-Migration und verdeckte Key-Behandlung sowie Dashboard-Statistiken pro Upload-Art, Duplikate, Fehler, leerer State, JSON-Redaktion, Watcher-Heartbeat und Textmenü.

## Troubleshooting

| Problem | Ursache / Lösung |
|---|---|
| `no scan folders configured` | `scan_folders` oder `--folder` setzen |
| `scan folder … is not accessible` | Pfad prüfen; Dienstbenutzer braucht Leserechte |
| Kein Release gefunden | NFO muss `<Release>/<Release>.nfo` heißen; Leerzeichen/Sonderzeichen im Ordnernamen sind laut lokaler Regel ungültig |
| `MediaInfo nicht verfügbar` | `mediainfo` installieren (`apt install mediainfo`) oder `media_info_path` setzen |
| `authentication failed` | API-Key prüfen (Env/Datei), Key im Profil aktiv? Exit-Code 3 |
| `no API key configured` | Der Dienstbenutzer findet keinen Key: `sudo -u crowdnfo crowdnfo-cli setup --config /var/lib/crowdnfo-cli/config.json` ausführen oder `api_key_file` auf eine für `crowdnfo` lesbare Datei setzen |
| `Wiederholung zurückgestellt` | Persistenter Fehler-Backoff aktiv; auf den genannten Zeitpunkt warten, `scan --force` oder `state forget <ordner>` nutzen |
| `already submitted` | Wird als Duplikat gewertet; kein Eingriff nötig |
| `another instance is already running` | Watch/Scan läuft bereits; die Meldung nennt PID, Heartbeat-Alter und Lockdatei. Läuft wirklich kein Prozess mehr, den Watch stoppen und `<state_file>.lock` löschen. Im Container: `docker compose stop`, `docker compose run --rm crowdnfo-cli scan`, `docker compose start`; `scan --dry-run`, `dashboard` und `state list` benötigen kein Lock |
| `Setup benötigt eine interaktive Eingabe` | `setup` ohne Terminal und mit fehlender/ungültiger Konfiguration; im Terminal starten oder die genannten Pflichtfelder manuell ergänzen |
| `dashboard`: überall `k. A.` bei Übersprungen | Kein `status_file` konfiguriert bzw. noch kein Statusbericht vorhanden; der State speichert übersprungene Uploads nicht |
| `Watcher: Heartbeat veraltet` | Watch-Prozess beendet/hängt oder Lockfile eines anderen Laufs; Heartbeat älter als 5 Minuten, Prozessstatus prüfen |
| Doppelte Uploads nach Umzug | Der State ist an den Release-Ordnerpfad gebunden; nach dem Verschieben wird erneut eingereicht und die API meldet ggf. Duplikat |

## Lizenz

Dieses Projekt enthält keinen Lizenztext. Vor einer Veröffentlichung die gewünschte Lizenz ergänzen.

---

**Deutsch** | [English](README.en.md)
