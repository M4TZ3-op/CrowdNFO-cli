# crowdnfo-cli

[Deutsch](README.md) | **English**

CLI tool that finds release NFOs in configured folders and submits NFO, MediaInfo and FileList data to CrowdNFO — once (`scan`) or continuously in the background (`watch`). An interactive setup assistant (`setup`) and an overview (`dashboard`/`stats`) complete the workflow.

- One Go binary, **no external Go dependencies** (standard library only)
- Primarily built for Linux (systemd); also runs on Windows (Task Scheduler) and macOS
- Strictly read-only access to source folders: files are never moved, renamed or modified
- Persistent processing state prevents duplicate uploads across restarts
- Persistent failure backoff, lazy hash/MediaInfo cache, JSON/status-file/webhook monitoring
- NFO upload works even without a media file or MediaInfo
- German and English UI, selectable and persisted

## Quick start

No Go compiler is required on a Linux server. Prebuilt binaries are published at **https://github.com/M4TZ3-op/CrowdNFO-cli/releases**:

```bash
curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
```

The installer detects Linux and `amd64`/`arm64`, downloads the latest stable release, verifies its SHA-256 checksum and installs the binary plus a systemd watcher service. On first use it starts the interactive setup.

```bash
# Start page with state, upload statistics and available commands
crowdnfo-cli

# Run setup again or change settings
sudo -u crowdnfo crowdnfo-cli setup --config /var/lib/crowdnfo-cli/config.json

# Dry run, then upload
sudo -u crowdnfo crowdnfo-cli scan --config /var/lib/crowdnfo-cli/config.json --dry-run
sudo -u crowdnfo crowdnfo-cli scan --config /var/lib/crowdnfo-cli/config.json

# Overview and service state
sudo -u crowdnfo crowdnfo-cli dashboard --config /var/lib/crowdnfo-cli/config.json
sudo systemctl status crowdnfo-cli
sudo journalctl -u crowdnfo-cli -f
```

For development, build from source with Go 1.22 or newer:

```bash
go build -o crowdnfo-cli ./cmd/crowdnfo-cli
./crowdnfo-cli setup
```

## Requirements

- Go 1.22+ to build; the prebuilt binary has no runtime requirement
- Optional: MediaInfo CLI (`mediainfo`) for MediaInfo uploads
- A CrowdNFO API key (from the CrowdNFO profile) and network access to `https://crowdnfo.net/api`

Cross-compile for Linux:

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -o crowdnfo-cli ./cmd/crowdnfo-cli
```

## Prebuilt installation

Supported targets:

| Platform | Architecture | Installation |
|---|---|---|
| Linux | `amd64` (`x86_64`) | one-command installer or manual |
| Linux | `arm64` (`aarch64`) | one-command installer or manual |
| Windows | `amd64` | manual (`.exe` in ZIP) |
| macOS | `amd64`, `arm64` | manual |

Every release contains versioned archives, `SHA256SUMS` and `install.sh`. Archives also contain `README.md`, `README.en.md` and the Docker files. Binaries contain version, commit and build time; `crowdnfo-cli version` displays them.

### One-command installation

```bash
curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
```

The installer:

- detects the Linux distribution and `amd64`/`arm64`,
- downloads the latest **stable** release (never a prerelease),
- verifies SHA-256 and aborts on mismatch,
- installs the binary to `/usr/local/bin/crowdnfo-cli`,
- creates the dedicated unprivileged system user/group `crowdnfo` if needed,
- runs the setup assistant as that user when no configuration exists,
- installs and starts the `crowdnfo-cli` systemd watcher service,
- shows distribution, previous/new version, service user, service state, logs and the most important commands.

Use `CROWDNFO_SERVICE_USER` to run as an existing user instead. The installer does not change permissions on scan folders; it explains how to grant read access when needed.

### Configuration, API key and state

- An existing `/etc/crowdnfo-cli/config.json` is used **unchanged**.
- Existing `state_file`, `status_file` and `log_file` paths must be writable by the service user (recommended: `/var/lib/crowdnfo-cli`).
- New installations store the configuration under `/var/lib/crowdnfo-cli/config.json` and link it from `/etc/crowdnfo-cli/config.json`.
- The API key is stored by setup in `/var/lib/crowdnfo-cli/api-key.txt` with mode `0600`.
- Existing API-key files, state, status and logs are never overwritten or deleted.
- No silent background updates are configured.
- Before starting the service, the installer validates the existing configuration with `setup --non-interactive`. If the API key is missing, setup is restarted when a terminal is available; without a terminal the installer exits with a concrete hint instead of letting the service fail repeatedly.

### systemd operation

```bash
sudo systemctl status crowdnfo-cli
sudo journalctl -u crowdnfo-cli -f
sudo systemctl restart crowdnfo-cli
sudo systemctl stop crowdnfo-cli

sudo -u crowdnfo /usr/local/bin/crowdnfo-cli dashboard \
  --config /var/lib/crowdnfo-cli/config.json
sudo -u crowdnfo /usr/local/bin/crowdnfo-cli setup \
  --config /var/lib/crowdnfo-cli/config.json
```

The service runs as `crowdnfo:crowdnfo`. Grant read access to scan folders without changing the folders themselves:

```bash
sudo setfacl -R -m u:crowdnfo:rX /path/to/scan-folder
# or, when a read group exists:
sudo usermod -aG MEDIA_GROUP crowdnfo
sudo systemctl restart crowdnfo-cli
```

`Restart=on-failure` restarts after crashes; systemd stops the process cleanly. Status and logs can be copied with the commands above.

### Updating

Run the same installer again:

```bash
curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
```

The installer displays the previous and new version, stops the service, replaces binary and unit, and starts the service again. If download, checksum, binary installation or service startup fails, the previous binary is restored. Configuration, API key, state and logs remain intact.

### Manual download

Download the archive and checksum directly from the [release page](https://github.com/M4TZ3-op/CrowdNFO-cli/releases/latest). Example for the current version:

```bash
mkdir -p /tmp/crowdnfo && cd /tmp/crowdnfo
curl -fLO https://github.com/M4TZ3-op/CrowdNFO-cli/releases/download/v1.4.4/SHA256SUMS
curl -fLO https://github.com/M4TZ3-op/CrowdNFO-cli/releases/download/v1.4.4/crowdnfo-cli_1.4.4_linux_amd64.tar.gz
sha256sum -c SHA256SUMS --ignore-missing
tar -xzf crowdnfo-cli_1.4.4_linux_amd64.tar.gz
sudo install -m 0755 crowdnfo-cli_1.4.4_linux_amd64/crowdnfo-cli /usr/local/bin/crowdnfo-cli
crowdnfo-cli version
```

For ARM servers use `linux_arm64` and the matching version. Windows users unzip the ZIP and run `crowdnfo-cli.exe`. Setup and API key handling still happen locally; no key is embedded in the binary.

### Release workflow

[`.github/workflows/release.yml`](.github/workflows/release.yml) builds Linux `amd64`/`arm64` (plus Windows/macOS), runs `gofmt`, `go vet` and `go test ./...`, and publishes archives with `SHA256SUMS`. Version, commit and build time are embedded via `-ldflags`.

```bash
# Update the version in cmd/crowdnfo-cli/main.go
git tag v1.4.4
git push origin v1.4.4
```

Tags containing `-` are prereleases and are not selected by the installer. The release title is `crowdnfo-cli v1.4.4`; assets contain the same version.

## Docker

The image uses a multi-stage build and contains neither Go nor source code in the final layer. It runs as unprivileged user `10001:10001` and handles `SIGTERM` cleanly. Prebuilt images for `linux/amd64` and `linux/arm64` are published to the GitHub Container Registry (GHCR).

Inside the container the tool behaves like the local CLI: without a command the start page appears and offers `setup` when no configuration exists; afterwards `scan`, `watch`, `dashboard` and `state` work with the same options. Configuration lives in `/config`, state and logs in `/data` – no `--config` is needed inside the container.

When the configuration is missing, `watch` does not crash-loop: the container shows the start page, waits for `/config/config.json` and starts watching as soon as setup created it. During that phase this is enough:

```bash
docker compose run --rm crowdnfo-cli setup
```

Open a console in the running container (also via the Unraid console button):

```bash
docker exec -it crowdnfo-cli sh
crowdnfo-cli setup
```

### Use the prebuilt image (no source code)

With Compose (recommended):

```bash
mkdir -p config media
curl -fsSL -o docker-compose.yml https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/docker-compose.yml

# point ./media in docker-compose.yml at your real download folder,
# for example /srv/downloads:/media:ro
sudo chown -R 10001:10001 config   # /config must be writable so setup can save

docker compose pull
docker compose run --rm crowdnfo-cli start          # start page, offers setup
docker compose run --rm crowdnfo-cli setup          # API key, scan folders, upload types
docker compose run --rm crowdnfo-cli scan --dry-run # check what would be uploaded
docker compose run --rm crowdnfo-cli dashboard
```

Without Compose, directly as a CLI replacement:

```bash
docker run -it --rm \
  --name crowdnfo-cli \
  -v "$PWD/config:/config" \
  -v /srv/downloads:/media:ro \
  -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4
```

Without a command the start page appears followed by a shell; if the configuration is missing, setup is offered. Run `docker run -it --rm -v "$PWD/config:/config" ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 sh` for a shell directly. Individual commands work exactly like locally:

```bash
docker run -it --rm -v "$PWD/config:/config" -v /srv/downloads:/media:ro -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 setup
docker run --rm -v "$PWD/config:/config" -v /srv/downloads:/media:ro -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 scan --dry-run
docker run --rm -v "$PWD/config:/config" -v /srv/downloads:/media:ro -v crowdnfo-data:/data \
  ghcr.io/m4tz3-op/crowdnfo-cli:1.4.4 dashboard
```

Continuous operation with Compose:

```bash
docker compose up -d
docker compose ps
docker compose logs -f
```

Update to a newer version – configuration, API key and the volume with state and logs stay intact:

```bash
docker compose pull
docker compose up -d
```

Image tags: `1.4.4` (exact), `1.4` (patch updates, the default in the Compose file) and `latest` (newest stable release). Prereleases only receive their own tag. For reproducible installs pin the exact tag or digest: `CROWDNFO_IMAGE=ghcr.io/m4tz3-op/crowdnfo-cli@sha256:…`.

### Build your own image

```bash
docker build -t crowdnfo-cli:local .
docker run --rm crowdnfo-cli:local version
docker run --rm --env CROWDNFO_LANG=en crowdnfo-cli:local --help
```

Continuous operation with `docker run`: configuration and key in `/config`, scan folders read-only in `/media`, state and logs in `/data`:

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

Or build with Compose from source (`docker-compose.build.yml`):

```bash
docker compose -f docker-compose.build.yml build
docker compose -f docker-compose.build.yml run --rm crowdnfo-cli setup
docker compose -f docker-compose.build.yml up -d --build
docker compose -f docker-compose.build.yml logs -f
```

For servers without source code, use `docker-compose.yml` with the prebuilt GHCR image (see above).

`config.docker.example.json` uses `/config/api-key.txt`, `/data/state.json`, `/data/status.json` and `/data/crowdnfo-cli.log`. Secrets are never baked into the image, Dockerfile or Compose file; the key is read from a protected file in `/config` or `CROWDNFO_API_KEY`. Scan folders are never written. The named volume `crowdnfo-data` keeps state, status and logs across container restarts.

The image sets `CROWDNFO_CLI_CONFIG=/config/config.json`, so every command without `--config` uses the container configuration. A different path still works:

```bash
docker run --rm --env CROWDNFO_LANG=en \
  --volume "$PWD/config:/config" \
  --volume /srv/downloads:/media:ro \
  crowdnfo-cli:local scan --dry-run --config /config/config.json
```

Notes:

- `config/` must be **writable** by UID/GID `10001` so `setup` can create the configuration and key file; `config/api-key.txt` itself stays `0600`.
- The container user needs read access to mounted scan folders; the container changes no permissions.
- `docker compose down` keeps the named volume; `docker compose down -v` deletes state and logs and should be used deliberately.
- MediaInfo CLI is included in the image. Custom paths can be configured.
- Container language: without an override, the config `language` is used. `CROWDNFO_LANG=de`/`en` or `--lang` in the command overrides it for that run.
- If `docker compose pull` fails with `unauthorized`, the GHCR package is not public yet. Set its visibility to public in the GitHub package settings, or run `docker login ghcr.io` once with a token that has `read:packages`.
- `docker compose up -d` never pulls a new image. Updates are explicit: run `docker compose pull`. There are no silent background updates.
- While the watch container runs, it holds `<state_file>.lock` (`/data/state.json.lock` inside the container). A real `scan` in a second container then fails with `another instance is already running` – stop the watcher first. `scan --dry-run`, `dashboard` and `state list` need no lock and always work.

## CLI

```text
crowdnfo-cli [command] [options]

Commands:
  start      Start page with status and available commands
  scan       One-time scan and upload to CrowdNFO
  watch      Continuous watch mode for unattended operation
  setup      Interactive initial setup
  language   Show or change the language (de/en)
  dashboard  Upload statistics, recent releases and open retries
  stats      Alias for dashboard
  state      Processing state (list, forget, prune)
  version    Show version
```

| Option | Meaning |
|---|---|
| `--config PATH` | Configuration file; default `./crowdnfo-cli.json` or `$CROWDNFO_CLI_CONFIG` |
| `--lang de\|en` | Language for this invocation; overrides `CROWDNFO_LANG` and config `language` |
| `--folder PATH` | Scan folder, repeatable; overrides `scan_folders` |
| `--dry-run` | `scan` only: show planned uploads/exclusions; no uploads, state writes, MediaInfo calls or hash calculations |
| `--force` | `scan` only: ignore local success state and failure backoff |
| `--json` | Machine-readable output (`scan` once, `watch` JSON Lines, `state list`, `dashboard`) |
| `--interval 60s` | `watch` only: polling interval |
| `--non-interactive` | `setup` only: read no input, validate the existing configuration |
| `--no-interactive` | `dashboard`/`stats` only: no text menu |
| `--limit N` | `dashboard`/`stats`: recent releases and retries shown (default 5) |
| `--verbose` | Debug logging |

Exit codes: `0` no errors, `1` failed uploads/pending backoff/inaccessible scan folder, `2` usage/configuration error, `3` authentication error. A run with failed uploads or pending retries never reports “OK”.

## Setup

`setup` guides through initial configuration and only saves at the end. It respects `--config` and the normal fallback path. Without arguments, `crowdnfo-cli` shows the start page and offers setup when no configuration exists.

```bash
crowdnfo-cli
crowdnfo-cli setup
crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json
```

Steps:

1. Enter the API key hidden; an existing key can be kept with Enter.
2. Choose the UI language on first setup.
3. API base URL (default `https://crowdnfo.net/api/releases`).
4. One or more scan folders separated by commas; existence and readability are checked and invalid input is re-prompted.
5. Enable/disable NFO, MediaInfo and FileList uploads.
6. Category (optional, only API-valid values).
7. MediaInfo program if MediaInfo is enabled; existing `mediainfo` in `PATH` is detected.
8. FileHash behavior including size limit.
9. Optional advanced values: watch interval, stability time, status file.
10. Summary without secrets.
11. Optional API connectivity test (public `GET /releases?pageSize=1`, no upload).
12. Save confirmation; a dry run is offered afterwards.

Security and overwrite behavior:

- Key input is hidden and never echoed, logged or written to shell history.
- The key is stored in a separate `0600` file, normally `api-key.txt` next to the configuration.
- `CROWDNFO_API_KEY` still takes precedence when set; setup also stores the key for service operation.
- Existing configuration is only overwritten after explicit confirmation (default: no).
- Configuration is validated before writing and saved atomically.

Non-interactive:

```bash
crowdnfo-cli setup --config /etc/crowdnfo-cli/config.json --non-interactive
```

Without a terminal, setup does not wait for input. It checks existing configuration, scan-folder readability and a configured MediaInfo program, and reports missing/invalid required values. `CROWDNFO_NO_INTERACTIVE=1` forces non-interactive detection in scripts.

## Language

The application supports German (`de`) and English (`en`). The first interactive start or first `setup` asks for the language and stores it in the configuration. Later runs use the stored language.

```bash
crowdnfo-cli language en
crowdnfo-cli language de --config /etc/crowdnfo-cli/config.json

crowdnfo-cli dashboard --lang en
crowdnfo-cli --lang en scan --dry-run
CROWDNFO_LANG=en crowdnfo-cli scan --dry-run
```

Priority: `--lang`, then `CROWDNFO_LANG`, then config `language`. Without an explicit choice and without an interactive terminal, **German** is the documented default. Language selection never changes JSON keys, status values, API fields, exit codes or technical values.

## Dashboard and statistics

`dashboard` (alias `stats`) uses only persistent state, the optional status report and the lock file. It never starts uploads and never modifies source files.

```bash
crowdnfo-cli dashboard
crowdnfo-cli dashboard --json
crowdnfo-cli stats --limit 10 --no-interactive
```

It shows:

- upload results separated by NFO, MediaInfo and FileList, with uploaded/duplicate/rejected/failed/attempts,
- last run from `status_file` if configured and available,
- last activity and recently processed releases,
- open retries with next attempt time; known local paths are redacted,
- watcher state from `<state_file>.lock`: PID, start time, last heartbeat and stale status.

Important:

- Uploaded/duplicate/rejected/failed are **current state counts per release/artifact**, not cumulative history.
- Skipped uploads are not stored in state; the `Skipped*` column comes only from the last status report (`n/a` otherwise).
- Missing data is marked as `n/a`, “no data” or “not configured”; nothing is invented.
- API keys are never shown; local directory state paths are omitted or redacted in text and JSON output.

`--json` returns `generated_at`, `state_configured`, `status_configured`, `total_releases`, `artifacts`, `totals`, `last_activity`, `last_run`, `recent_releases`, `open_retry_count`, `next_retry`, `open_retries`, `watcher` and `warnings`. `skipped_last_run` is a number or `null`.

On a terminal, a small text menu offers overview, upload history, open errors, refresh and quit. Pipes, `--json` and `--no-interactive` produce a single text/JSON result without a menu. `dashboard` shares state and status with `scan`, `watch` and `state list`; there is no second status source.

## Configuration

JSON, snake_case. Unknown keys are rejected. Relative `state_file`, `status_file`, `log_file` and `api_key_file` paths are relative to the configuration file directory; setup writes absolute paths. UTF-8 (optional BOM) and UTF-16 with BOM are accepted.

| Key | Default | Meaning |
|---|---|---|
| `language` | `de` | Visible output language: `de` or `en` |
| `scan_folders` | `[]` | Folders scanned recursively |
| `api_base_url` | `https://crowdnfo.net/api/releases` | Base URL of release endpoints |
| `api_key_env` | `CROWDNFO_API_KEY` | Environment variable with highest key priority |
| `api_key_file` | `""` | Key file, used when the environment variable is empty |
| `api_key` | `""` | Inline key (not recommended; triggers warning) |
| `category` | `""` | Fallback category or empty |
| `category_mappings` | `[]` | Keyword-to-category mappings |
| `upload_nfo` | `true` | Upload NFO |
| `upload_mediainfo` | `true` | Upload MediaInfo |
| `upload_filelist` | `true` | Upload FileList |
| `filelist_ignore` | `[]` | Glob patterns excluded from FileList |
| `media_info_path` | `""` | MediaInfo CLI path; empty = `PATH` |
| `media_info_timeout_seconds` | `120` | MediaInfo timeout |
| `compute_file_hash` | `false` | Compute SHA-256 of the main media file |
| `max_hash_file_size_bytes` | `8589934592` | Hash size limit in bytes; `0` = unlimited |
| `state_file` | `crowdnfo-cli-state.json` | Persistent processing state |
| `status_file` | `""` | Optional last-run JSON report |
| `log_file` | `crowdnfo-cli.log` | Log file; empty disables file logging |
| `log_max_size_bytes` | `5242880` | Rotate after this size |
| `log_max_backups` | `5` | Number of rotated logs |
| `webhook_url` | `""` | Optional webhook for run reports |
| `webhook_timeout_seconds` | `10` | Webhook timeout |
| `watch_interval_seconds` | `60` | Watch polling interval |
| `file_stable_seconds` | `15` | File stability window |
| `watch_heartbeat_seconds` | `3600` | Watch heartbeat log interval |
| `failure_backoff_initial_minutes` | `1` | Initial failure backoff |
| `failure_backoff_max_minutes` | `60` | Maximum failure backoff |
| `request_timeout_seconds` | `120` | API request timeout |
| `retry_max_attempts` | `4` | API retry attempts for retryable errors |
| `retry_initial_backoff_ms` | `1000` | Initial retry delay |
| `retry_max_backoff_ms` | `30000` | Maximum retry delay |

Valid categories: `Movies`, `TV`, `Games`, `Software`, `Music`, `Books`, `Audiobooks`, `Other`, `Unknown`.

API key priority: `api_key_env` → `api_key_file` → `api_key`. The key is never logged or printed. Recommended permissions: config and key file `0600`, owned by the service user; environment file `0600`, owned by root.

## Release detection

- Only `.nfo` files are processed.
- A release is accepted only when `<scan-root>/<ReleaseName>/<ReleaseName>.nfo` exists (recursive).
- Release names must match the local scene policy: no whitespace, only `A-Z a-z 0-9 . _ -`, no leading/trailing dot, no `..`, at least one alphanumeric character.
- The whitespace ban is a **local tool rule**, not a CrowdNFO API rule.
- No release name is derived from arbitrary paths.
- `mkv.nfo`, `readme.nfo`, `proof.nfo`, `sample.nfo`, sample/proof folders, empty NFOs, whitespace-only NFOs and mismatched names are skipped with a reason.
- Ambiguous multiple matching NFOs are skipped.
- MediaInfo uses the largest video/audio file; FileHash uses the largest main file including ISO/IMG, never the NFO.
- Source files are never modified.

## Uploads

- **NFO**: `POST /releases/{releaseName}/files`, `multipart/form-data`, fields `FileType=NFO`, `File`, `OriginalFileName`, optional category/hash.
- **MediaInfo**: same endpoint with `FileType=MediaInfo`; generated by MediaInfo CLI. If no media file or CLI is available, only this upload is skipped with a reason; NFO still uploads.
- **FileList**: `POST /releases/{releaseName}/filelists`, JSON `releaseName`, `category`, `entries`; each entry contains a relative `/`-separated `filePath` and `fileSizeBytes`. Absolute local paths are never sent.
- API key header: `X-Api-Key`.
- A NFO upload does not require a media file, hash or FileList.
- Per release and artifact, NFO/MediaInfo/FileList are reported separately as uploaded, duplicate, rejected, skipped or failed. One artifact failure does not prevent the others.
- A run summary reports found, valid, uploaded, skipped, duplicate and failed entries. Failed uploads never produce an overall “OK”.

## Duplicates and state

State is stored atomically per release/artifact with path and content fingerprints (NFO SHA-256, media source fingerprint, FileList hash). Restarts therefore avoid repeated uploads. `isNewFile=false`, `isNewFileList=false`, HTTP 409 “already submitted” and equivalent API responses are treated as duplicates, not new successes. Use `--force` to deliberately resubmit.

## Failure backoff

Retryable errors (network, timeout, 408/429/5xx) use bounded exponential backoff with jitter; `Retry-After` is honored up to 5 minutes. Auth errors (401/403) are not retried. Validation errors (400/404 except duplicate) are not retried. Failed artifacts are recorded with the next attempt time and retried by later scans/watch cycles; `state forget <release-folder>` or `--force` clears the way.

## State maintenance

```bash
crowdnfo-cli state list --config /etc/crowdnfo-cli/config.json
crowdnfo-cli state list --json --config /etc/crowdnfo-cli/config.json
crowdnfo-cli state forget /data/downloads/Release.Name --config /etc/crowdnfo-cli/config.json
crowdnfo-cli state prune --missing --dry-run --config /etc/crowdnfo-cli/config.json
crowdnfo-cli state prune --missing --config /etc/crowdnfo-cli/config.json
crowdnfo-cli state prune --older-than 90d --config /etc/crowdnfo-cli/config.json
```

`prune` removes entries matching any supplied criterion. A complete reset leads to new upload attempts and possible API duplicates.

## Watch mode and file stability

`watch` polls scan folders at the configured interval. A release is processed only when all files in its folder have been unchanged for `file_stable_seconds` and observed identically in at least two consecutive cycles; changes reset the timer. `scan` does not wait and processes immediately. State/status/config/key/log files and rotations are excluded from stability snapshots and FileLists. A lock file `<state_file>.lock` prevents parallel runs; SIGINT/SIGTERM stop the watch mode cleanly after the current release.

## Background operation on Linux (systemd)

The installer creates configuration directories, a dedicated `crowdnfo` user and the systemd unit automatically. Manual variant:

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
sudo systemctl daemon-reload
sudo systemctl enable --now crowdnfo-cli
```

The unit runs as `crowdnfo:crowdnfo`, restarts on failure and handles SIGTERM. Scan folders must be readable by `crowdnfo`; the installer/unit do not change their permissions.

## Background operation on Windows (Task Scheduler)

```powershell
Copy-Item config.example.json C:\ProgramData\CrowdNFO\config.json
# edit scan_folders, state_file, status_file and log_file
[Environment]::SetEnvironmentVariable("CROWDNFO_API_KEY", "your-key", "Machine")

.\deploy\install-windows-task.ps1 `
  -ExePath "C:\Program Files\CrowdNFO\crowdnfo-cli.exe" `
  -ConfigPath "C:\ProgramData\CrowdNFO\config.json"
```

The task runs as `SYSTEM`; the key must be available to that account (machine environment or a protected `api_key_file`). The lock file additionally prevents parallel starts.

## Logging

- Console logs go to `stderr`; summaries go to `stdout`.
- File logging uses `log_file` with mode `0600`, rotation at `log_max_size_bytes` to `*.log.1`, `*.log.2`, … up to `log_max_backups`.
- Every release/artifact yields a line with result and reason; `--verbose` adds debug details.
- API keys never appear in logs or errors.

## Monitoring

- `--json`: `scan` emits one JSON object; `watch` emits one JSON line per activity. Includes `result` (`ok`/`pending`/`failed`/`dry-run`), mode, counters, per-release artifact statuses and skipped NFO reasons.
- `dashboard --json`: read-only overview from state/status/lock without API key and without local directory paths.
- `status_file`: optional last-run JSON, written atomically with mode `0600`.
- `webhook_url`: optional HTTP POST with the same report; errors are logged and do not change upload status.
- Heartbeat: `watch_heartbeat_seconds` logs periodic alive messages.

## Security

- Prefer `CROWDNFO_API_KEY` or `api_key_file` (`0600`); inline `api_key` produces a warning.
- Setup reads the key hidden, never prints/logs it, and writes a new key file atomically with `0600` only after confirmation.
- Dashboard/statistics never show keys and redact known local paths in error text.
- Recommended permissions: config/key `0600` owned by `crowdnfo`; env file `0600` owned by root; state/status/logs `0600` owned by `crowdnfo`.
- Scan/watch/dashboard never modify source files; they write state, status, logs and the lock file.
- Do not mount secrets into images. Docker Compose examples use a read-only key file or environment variable.
- A corrupt state file is moved aside as `<state_file>.corrupt-<timestamp>`; this is the only repair action.

## API notes (verified)

Checked against `https://crowdnfo.net/api/swagger/v1/swagger.json` and the reference client `pixelhunterX/crowdclient-sabnzbd`:

- `POST /releases/{releaseName}/files`: multipart; `File` and `FileType` (`NFO`/`MediaInfo`) required; `OriginalFileName` required for NFO; optional `FileHash` (SHA-256 of main media file) and `Category`.
- `POST /releases/{releaseName}/filelists`: JSON with required `entries`; optional `releaseName`, `category`, `fileHash`; entries use relative `filePath` (max 500 characters) and `fileSizeBytes` (int64).
- Categories: `Movies`, `TV`, `Games`, `Software`, `Music`, `Books`, `Audiobooks`, `Other`, `Unknown`.
- Success responses: `FileSubmissionResultDto` (`isNewFile`, `status`, IDs) and `FileListSubmissionResultDto` (`isNewFileList`, `entryCount`, IDs).
- Swagger documents `Bearer`, while the reference client and profile use `X-Api-Key`; this tool sends `X-Api-Key`.
- The whitespace ban is a local tool rule, not a CrowdNFO API rule.

## Development

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./...
bash -n install.sh
bash install.sh --self-test
docker build -t crowdnfo-cli:local .
```

No external Go dependencies are used. Docker tests use no real API key and perform no uploads.

## Troubleshooting

| Problem | Cause / solution |
|---|---|
| `no scan folders configured` | Set `scan_folders` or use `--folder` |
| `scan folder … is not accessible` | Check path; service user needs read permission |
| No release found | NFO must be `<Release>/<Release>.nfo`; spaces/special characters in folder names are invalid under the local policy |
| `MediaInfo not available` | Install `mediainfo` or set `media_info_path` |
| `authentication failed` | Check key (env/file), key active in profile, exit code 3 |
| `no API key configured` | Run setup as the service user: `sudo -u crowdnfo crowdnfo-cli setup --config /var/lib/crowdnfo-cli/config.json`, or point `api_key_file` to a file readable by `crowdnfo` |
| Retry deferred | Failure backoff is active; wait, use `scan --force` or `state forget <folder>` |
| `already submitted` | Treated as duplicate; no action required |
| `another instance is already running` | Watch/scan already running; the message names the PID, heartbeat age and lock file. If no process is left, stop the watcher and delete `<state_file>.lock`. In Docker: `docker compose stop`, `docker compose run --rm crowdnfo-cli scan`, `docker compose start`; `scan --dry-run`, `dashboard` and `state list` need no lock |
| Setup requires interactive input | Setup without a terminal and missing/invalid config; run in a terminal or add required fields manually |
| Dashboard shows `n/a` for skipped | No `status_file`/status report exists; state does not store skipped uploads |
| Watcher heartbeat stale | Watch process stopped/hung or lock file from another run; check process state |
| Duplicate uploads after moving a release | State is tied to release folder path; after moving, the API may report a duplicate |

## License

This project does not currently include a license text. Add the intended license before publishing.

---

[Deutsch](README.md) | **English**
