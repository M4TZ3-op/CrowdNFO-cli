#!/usr/bin/env bash
#
# crowdnfo-cli installer for Linux.
#
# Downloads the latest stable prebuilt release from GitHub, verifies its
# SHA-256 checksum and installs the binary plus a systemd watcher service.
# Configuration, API keys, state and logs are never removed or overwritten.
#
# Public repository:
#   curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash
#
# Private repository:
#   export GITHUB_TOKEN="$(gh auth token)"
#   gh api repos/M4TZ3-op/CrowdNFO-cli/contents/install.sh --jq .content \
#     | base64 -d | sudo -E bash

set -euo pipefail

REPO_OWNER="${CROWDNFO_REPO_OWNER:-M4TZ3-op}"
REPO_NAME="${CROWDNFO_REPO_NAME:-CrowdNFO-cli}"
API_BASE="${CROWDNFO_API_BASE:-https://api.github.com/repos/${REPO_OWNER}/${REPO_NAME}}"
BIN_PATH="${CROWDNFO_BIN_PATH:-/usr/local/bin/crowdnfo-cli}"
CONFIG_DIR="${CROWDNFO_CONFIG_DIR:-/etc/crowdnfo-cli}"
STATE_DIR="${CROWDNFO_STATE_DIR:-/var/lib/crowdnfo-cli}"
CONFIG_PATH="${CONFIG_DIR}/config.json"
STATE_CONFIG="${STATE_DIR}/config.json"
SERVICE_NAME="${CROWDNFO_SERVICE_NAME:-crowdnfo-cli}"
SERVICE_FILE="${CROWDNFO_SERVICE_FILE:-/etc/systemd/system/${SERVICE_NAME}.service}"
SERVICE_USER="${CROWDNFO_SERVICE_USER:-crowdnfo}"
SERVICE_GROUP="${CROWDNFO_SERVICE_GROUP:-}"
TOKEN="${GITHUB_TOKEN:-${GH_TOKEN:-}}"

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != "dumb" ]; then
	C_RESET=$'\033[0m'
	C_BOLD=$'\033[1m'
	C_GREEN=$'\033[32m'
	C_YELLOW=$'\033[33m'
	C_RED=$'\033[31m'
	C_CYAN=$'\033[36m'
	C_DIM=$'\033[2m'
else
	C_RESET=""
	C_BOLD=""
	C_GREEN=""
	C_YELLOW=""
	C_RED=""
	C_CYAN=""
	C_DIM=""
fi
case "${LC_ALL:-${LC_CTYPE:-${LANG:-}}}" in
*UTF-8* | *utf8* | *UTF8*) C_OK_MARK="✓" ;;
*) C_OK_MARK="+" ;;
esac

TMP_DIR=""
STAGED_BIN=""
BIN_BACKUP=""
UNIT_BACKUP=""
ACTIVE_CONFIG=""
SERVICE_WAS_ACTIVE=0
VERSION=""
TAG=""
PREVIOUS_VERSION=""

usage() {
	cat <<'EOF'
Installiert die neueste stabile crowdnfo-cli-Version als vorkompiliertes
Linux-Binary und richtet den systemd-Dienst für den Watch-Modus ein.

Aufruf:
  curl -fsSL https://raw.githubusercontent.com/M4TZ3-op/CrowdNFO-cli/main/install.sh | sudo bash

Das Skript muss als root laufen. Ein vorhandenes Setup unter
/etc/crowdnfo-cli/config.json wird unverändert weiterverwendet. Neue
Installationen legen die Konfiguration unter /var/lib/crowdnfo-cli/config.json
ab und verlinken sie nach /etc/crowdnfo-cli/config.json.

Der systemd-Dienst läuft standardmäßig als dedizierter, nicht privilegierter
Systembenutzer "crowdnfo". Mit CROWDNFO_SERVICE_USER kann ein vorhandener
Benutzer gewählt werden; dieser wird nicht angelegt.

Umgebungsvariablen:
  GITHUB_TOKEN / GH_TOKEN   Token mit Lesezugriff auf Releases (privates Repo)
  NO_COLOR                  Farbausgabe deaktivieren
  CROWDNFO_BIN_PATH         Ziel-Binary (Standard: /usr/local/bin/crowdnfo-cli)
  CROWDNFO_CONFIG_DIR       Konfigurationsverzeichnis (Standard: /etc/crowdnfo-cli)
  CROWDNFO_STATE_DIR        State-/Konfigurationsverzeichnis (Standard: /var/lib/crowdnfo-cli)
  CROWDNFO_SERVICE_USER     Vorhandener Dienstbenutzer (Standard: crowdnfo)
  CROWDNFO_SERVICE_GROUP    Dienstgruppe (Standard: Primärgruppe des Dienstbenutzers)
EOF
}

die() {
	printf '%sFehler:%s %s\n' "$C_RED$C_BOLD" "$C_RESET" "$*" >&2
	exit 1
}

info() {
	printf '%s==>%s %s\n' "$C_CYAN$C_BOLD" "$C_RESET" "$*"
}

ok() {
	printf '%s  %s%s %s\n' "$C_GREEN" "$C_OK_MARK" "$C_RESET" "$*"
}

warn() {
	printf '%sWarnung:%s %s\n' "$C_YELLOW$C_BOLD" "$C_RESET" "$*" >&2
}

require_root() {
	[ "$(id -u)" -eq 0 ] || die "Bitte als root ausführen: curl ... | sudo bash"
}

require_cmd() {
	command -v "$1" >/dev/null 2>&1 || die "Benötigtes Programm '$1' fehlt."
}

has_terminal() {
	( : </dev/tty >/dev/tty ) 2>/dev/null
}

detect_os() {
	case "${1:-$(uname -s)}" in
	Linux) printf 'linux\n' ;;
	*) return 1 ;;
	esac
}

detect_arch() {
	case "${1:-$(uname -m)}" in
	x86_64 | amd64) printf 'amd64\n' ;;
	aarch64 | arm64) printf 'arm64\n' ;;
	*) return 1 ;;
	esac
}

distro_from_file() {
	local file="${1:-/etc/os-release}" name=""
	if [ -r "$file" ]; then
		name=$(awk -F= '$1 == "PRETTY_NAME" { value=$2; gsub(/^"|"$/, "", value); print value; exit }' "$file")
		if [ -z "$name" ]; then
			name=$(awk -F= '$1 == "NAME" { value=$2; gsub(/^"|"$/, "", value); print value; exit }' "$file")
		fi
	fi
	[ -n "$name" ] || name="Linux"
	printf '%s\n' "$name"
}

detect_distro() {
	distro_from_file /etc/os-release
}

tag_version() {
	printf '%s\n' "${1#v}"
}

is_stable_tag() {
	[[ "${1:-}" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]]
}

asset_name() {
	local version="$1" arch="$2"
	printf 'crowdnfo-cli_%s_linux_%s.tar.gz\n' "$version" "$arch"
}

json_string() {
	local json="$1" key="$2"
	printf '%s' "$json" |
		sed -n "s/.*\"${key}\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p" |
		head -n1
}

asset_api_url() {
	local json="$1" name="$2"
	printf '%s' "$json" |
		grep -o "\"url\":\"[^\"]*/releases/assets/[0-9]*\",\"id\":[0-9]*,\"node_id\":\"[^\"]*\",\"name\":\"${name}\"" |
		head -n1 |
		sed -n 's/^"url":"\([^"]*\)".*/\1/p'
}

available_assets() {
	local json="$1"
	printf '%s' "$json" |
		grep -o '"name":"[^"]*"' |
		sed 's/^"name":"//; s/"$//' |
		awk 'BEGIN { ors="" } { if (n++) printf ", "; printf "%s", $0; } END { printf "\n" }'
}

sha256_of() {
	local file="$1"
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$file" | awk '{print $1}'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$file" | awk '{print $1}'
	elif command -v openssl >/dev/null 2>&1; then
		openssl dgst -sha256 "$file" | awk '{print $NF}'
	else
		return 1
	fi
}

verify_checksum() {
	local file="$1" sums="$2" name="$3" expected actual
	if [ ! -f "$file" ]; then
		warn "Download fehlt: $file"
		return 1
	fi
	if [ ! -f "$sums" ]; then
		warn "Prüfsummendatei fehlt: $sums"
		return 1
	fi
	expected=$(awk -v n="$name" '$2 == n || $2 == "./" n { print $1; exit }' "$sums")
	if [ -z "$expected" ]; then
		warn "Keine Prüfsumme für '$name' in $sums gefunden."
		return 1
	fi
	if ! printf '%s' "$expected" | grep -Eq '^[0-9a-fA-F]{64}$'; then
		warn "Ungültige Prüfsumme für '$name': $expected"
		return 1
	fi
	actual=$(sha256_of "$file") || {
		warn "SHA-256 kann nicht berechnet werden (sha256sum, shasum oder openssl fehlt)."
		return 1
	}
	if [ "$(printf '%s' "$actual" | tr '[:upper:]' '[:lower:]')" != "$(printf '%s' "$expected" | tr '[:upper:]' '[:lower:]')" ]; then
		warn "Prüfsumme für '$name' stimmt nicht."
		warn "  erwartet: $expected"
		warn "  erhalten: $actual"
		return 1
	fi
	return 0
}

CURL_ARGS=(-fsSL --retry 3 --retry-delay 2 -H "User-Agent: crowdnfo-cli-installer")
if [ -n "$TOKEN" ]; then
	CURL_ARGS+=(-H "Authorization: Bearer ${TOKEN}")
fi

fetch() {
	curl "${CURL_ARGS[@]}" "$@"
}

download_asset() {
	local release_json="$1" name="$2" dest="$3" url
	if [ -n "$TOKEN" ]; then
		url=$(asset_api_url "$release_json" "$name")
		if [ -z "$url" ]; then
			warn "Asset '$name' wurde im Release $TAG nicht gefunden."
			local names
			names=$(available_assets "$release_json")
			[ -n "$names" ] && warn "Verfügbare Assets: $names"
			return 1
		fi
		fetch -H "Accept: application/octet-stream" -o "$dest" "$url"
	else
		url="https://github.com/${REPO_OWNER}/${REPO_NAME}/releases/download/${TAG}/${name}"
		fetch -o "$dest" "$url"
	fi
}

find_existing_config() {
	if [ -f "$CONFIG_PATH" ]; then
		printf '%s\n' "$CONFIG_PATH"
		return 0
	fi
	if [ -f "$STATE_CONFIG" ]; then
		printf '%s\n' "$STATE_CONFIG"
		return 0
	fi
	return 1
}

resolve_service_identity() {
	if [ -z "$SERVICE_GROUP" ]; then
		if id -u "$SERVICE_USER" >/dev/null 2>&1; then
			SERVICE_GROUP=$(id -gn "$SERVICE_USER") ||
				die "Primärgruppe von '$SERVICE_USER' kann nicht ermittelt werden."
		else
			SERVICE_GROUP="crowdnfo"
		fi
	fi

	if id -u "$SERVICE_USER" >/dev/null 2>&1; then
		return 0
	fi
	if [ -n "${CROWDNFO_SERVICE_USER:-}" ]; then
		die "Dienstbenutzer '$SERVICE_USER' existiert nicht. Lege ihn an oder wähle mit CROWDNFO_SERVICE_USER einen vorhandenen Benutzer."
	fi

	require_cmd useradd
	if ! getent group "$SERVICE_GROUP" >/dev/null 2>&1; then
		require_cmd groupadd
		groupadd --system "$SERVICE_GROUP" ||
			die "Systemgruppe '$SERVICE_GROUP' kann nicht angelegt werden."
	fi
	info "Lege dedizierten Systembenutzer '$SERVICE_USER' an..."
	useradd --system \
		--gid "$SERVICE_GROUP" \
		--home-dir "$STATE_DIR" \
		--no-create-home \
		--shell /usr/sbin/nologin \
		"$SERVICE_USER" ||
		die "Systembenutzer '$SERVICE_USER' kann nicht angelegt werden."
}

ensure_dirs() {
	install -d -m 0755 "$CONFIG_DIR" || die "Konfigurationsverzeichnis $CONFIG_DIR kann nicht angelegt werden."
	install -d -m 0750 "$STATE_DIR" || die "State-Verzeichnis $STATE_DIR kann nicht angelegt werden."
	if ! chown "$SERVICE_USER:$SERVICE_GROUP" "$STATE_DIR"; then
		die "State-Verzeichnis $STATE_DIR kann nicht dem Dienstbenutzer zugeordnet werden."
	fi
	chmod 0750 "$STATE_DIR" || warn "Rechte von $STATE_DIR können nicht gesetzt werden."
}

run_as_user() {
	if [ "$SERVICE_USER" = "root" ]; then
		"$@"
	elif command -v runuser >/dev/null 2>&1; then
		runuser -u "$SERVICE_USER" -- "$@"
	elif command -v sudo >/dev/null 2>&1; then
		sudo -u "$SERVICE_USER" -- "$@"
	else
		die "runuser/sudo fehlt; Setup kann nicht als '$SERVICE_USER' ausgeführt werden."
	fi
}

setup_hint() {
	if [ "$SERVICE_USER" = "root" ]; then
		printf '%s setup --config %s' "$1" "$STATE_CONFIG"
	else
		printf 'sudo -u %s %s setup --config %s' "$SERVICE_USER" "$1" "$STATE_CONFIG"
	fi
}

resolve_config_path() {
	local config="$1" value="$2"
	if [ -z "$value" ]; then
		return 0
	fi
	case "$value" in
	/*) printf '%s\n' "$value" ;;
	*) printf '%s/%s\n' "$(dirname "$config")" "$value" ;;
	esac
}

check_scan_permissions() {
	local config="$1" json folders folder missing=0
	[ -f "$config" ] || return 0
	json=$(tr '\n' ' ' <"$config")
	folders=$(printf '%s' "$json" |
		sed -n 's/.*"scan_folders"[[:space:]]*:[[:space:]]*\[\([^]]*\)\].*/\1/p' |
		head -n1 |
		tr ',' '\n' |
		sed -e 's/^[[:space:]]*"//' -e 's/"[[:space:]]*$//' -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')
	if [ -z "$folders" ]; then
		return 0
	fi
	while IFS= read -r folder; do
		[ -n "$folder" ] || continue
		if ! run_as_user test -d "$folder" -a -r "$folder" >/dev/null 2>&1; then
			warn "Dienstbenutzer $SERVICE_USER kann den Scan-Ordner nicht lesen: $folder"
			missing=1
		fi
	done <<EOF
$folders
EOF
	if [ "$missing" -eq 1 ]; then
		warn "Der Installer ändert keine Ordnerrechte. Gib dem Dienstbenutzer gezielt Lesezugriff, z. B.:"
		warn "  sudo setfacl -R -m u:$SERVICE_USER:rX /pfad/zum/scan-ordner"
		warn "  oder: sudo usermod -aG <lesegruppe> $SERVICE_USER && sudo systemctl restart $SERVICE_NAME"
	fi
}

preflight_config() {
	local binary="$1" output
	if output=$(run_as_user "$binary" setup --config "$ACTIVE_CONFIG" --non-interactive 2>&1); then
		ok "Konfiguration ist vollständig."
		return 0
	fi
	warn "Die vorhandene Konfiguration ist noch nicht dienstfähig:"
	printf '%s\n' "$output" >&2
	if has_terminal; then
		info "Starte die Einrichtung erneut, damit fehlende Angaben ergänzt werden können..."
		if ! run_as_user "$binary" setup --config "$ACTIVE_CONFIG" </dev/tty >/dev/tty; then
			die "Einrichtung wurde abgebrochen. Führe den Installer in einem Terminal erneut aus."
		fi
		if output=$(run_as_user "$binary" setup --config "$ACTIVE_CONFIG" --non-interactive 2>&1); then
			ok "Konfiguration ist vollständig."
			return 0
		fi
	fi
	die "Konfiguration ist unvollständig oder der API-Key fehlt. Führe den Installer in einem Terminal erneut aus oder ergänze sie mit: sudo -u $SERVICE_USER crowdnfo-cli setup --config $ACTIVE_CONFIG"
}

ensure_config() {
	local binary="$1" existing
	if existing=$(find_existing_config); then
		ACTIVE_CONFIG="$existing"
		if [ -L "$ACTIVE_CONFIG" ]; then
			ACTIVE_CONFIG=$(readlink -f "$ACTIVE_CONFIG" 2>/dev/null || printf '%s' "$existing")
		fi
		info "Bestehende Konfiguration bleibt unverändert: $ACTIVE_CONFIG"
	else
		info "Keine Konfiguration gefunden; starte die Einrichtung."
		if ! has_terminal; then
			die "Keine interaktive Konsole verfügbar. Führe die Einrichtung manuell aus: $(setup_hint "$binary")"
		fi
		run_as_user "$binary" setup --config "$STATE_CONFIG" </dev/tty >/dev/tty ||
			die "Einrichtung wurde abgebrochen oder ist fehlgeschlagen."
		if [ ! -f "$STATE_CONFIG" ]; then
			die "Die Einrichtung hat keine Konfiguration erzeugt."
		fi
		ACTIVE_CONFIG="$STATE_CONFIG"
	fi

	if [ "$ACTIVE_CONFIG" = "$STATE_CONFIG" ]; then
		if [ -L "$CONFIG_PATH" ] && [ ! -e "$CONFIG_PATH" ]; then
			rm -f "$CONFIG_PATH"
		fi
		if [ ! -e "$CONFIG_PATH" ]; then
			ln -s "$STATE_CONFIG" "$CONFIG_PATH" || die "Konfigurations-Symlink $CONFIG_PATH kann nicht erstellt werden."
		fi
	fi
}

fix_config_permissions() {
	local config="$1" key
	[ -f "$config" ] || return 0
	if [ "$SERVICE_USER" = "root" ]; then
		return 0
	fi
	if ! chown "$SERVICE_USER:$SERVICE_GROUP" "$config" 2>/dev/null; then
		warn "Eigentümer der Konfiguration $config konnte nicht auf $SERVICE_USER gesetzt werden."
		return 0
	fi
	chmod 0600 "$config" 2>/dev/null || true
	key=$(json_string "$(cat "$config")" api_key_file)
	key=$(resolve_config_path "$config" "$key")
	if [ -n "$key" ] && [ -f "$key" ]; then
		if ! chown "$SERVICE_USER:$SERVICE_GROUP" "$key" 2>/dev/null; then
			warn "Eigentümer der API-Key-Datei $key konnte nicht auf $SERVICE_USER gesetzt werden."
			return 0
		fi
		chmod 0600 "$key" 2>/dev/null || true
	fi
}

fix_runtime_permissions() {
	local config="$1" key path
	[ "$SERVICE_USER" = "root" ] && return 0
	if [ -d "$STATE_DIR" ]; then
		chown "$SERVICE_USER:$SERVICE_GROUP" "$STATE_DIR" 2>/dev/null || true
		chmod 0750 "$STATE_DIR" 2>/dev/null || true
	fi
	for key in state_file status_file log_file; do
		path=$(json_string "$(cat "$config")" "$key")
		path=$(resolve_config_path "$config" "$path")
		if [ -n "$path" ] && [ -f "$path" ]; then
			chown "$SERVICE_USER:$SERVICE_GROUP" "$path" 2>/dev/null ||
				warn "Eigentümer von $path konnte nicht auf $SERVICE_USER gesetzt werden."
		fi
	done
}

stage_binary() {
	local source="$1" reported
	[ -f "$source" ] || die "Binary im Release-Archiv fehlt: $source"
	[ -x "$source" ] || die "Binary im Release-Archiv ist nicht ausführbar: $source"
	reported=$("$source" version 2>/dev/null | head -n1) ||
		die "Das neue Binary lässt sich nicht ausführen (falsche Architektur?)."
	case "$reported" in
	"crowdnfo-cli ${VERSION}"*) ;;
	*) die "Versionsprüfung fehlgeschlagen: Binary meldet '$reported', erwartet 'crowdnfo-cli $VERSION'." ;;
	esac
	install -d -m 0755 "$(dirname "$BIN_PATH")" || die "Zielverzeichnis für $BIN_PATH kann nicht angelegt werden."
	STAGED_BIN="${BIN_PATH}.new.$$"
	install -m 0755 "$source" "$STAGED_BIN" || die "Neues Binary kann nicht bereitgestellt werden."
}

replace_binary() {
	local old="$1" staged="$2"
	BIN_BACKUP=""
	if [ -f "$old" ]; then
		BIN_BACKUP="${old}.previous.$$"
		cp -p "$old" "$BIN_BACKUP" || return 1
	fi
	if ! mv -f "$staged" "$old"; then
		if [ -n "$BIN_BACKUP" ] && [ -f "$BIN_BACKUP" ]; then
			mv -f "$BIN_BACKUP" "$old" || true
		fi
		return 1
	fi
	return 0
}

install_unit() {
	local unit="$1"
	[ -f "$unit" ] || return 1
	UNIT_BACKUP=""
	if [ -f "$SERVICE_FILE" ]; then
		UNIT_BACKUP="${TMP_DIR}/service.previous"
		cp -p "$SERVICE_FILE" "$UNIT_BACKUP" || return 1
	fi
	install -m 0644 "$unit" "$SERVICE_FILE" || return 1
	return 0
}

prepare_unit() {
	local source="$1" target="$TMP_DIR/${SERVICE_NAME}.service" exec_config exec_start
	[ -f "$source" ] || return 1
	exec_config="${ACTIVE_CONFIG:-$CONFIG_PATH}"
	exec_start="ExecStart=${BIN_PATH} watch --config ${exec_config}"
	sed 's/\r$//' "$source" | awk -v user="$SERVICE_USER" -v group="$SERVICE_GROUP" -v exec_start="$exec_start" '
		/^\[Service\]$/ {
			print
			if (user != "root") {
				print "User=" user
				print "Group=" group
			}
			print exec_start
			next
		}
		/^(User|Group|ExecStart)=/ { next }
		{ print }
	' >"$target" || return 1
	printf '%s\n' "$target"
}

restore_unit() {
	if [ -n "$UNIT_BACKUP" ] && [ -f "$UNIT_BACKUP" ]; then
		install -m 0644 "$UNIT_BACKUP" "$SERVICE_FILE" || return 1
	fi
	return 0
}

start_service() {
	systemctl daemon-reload || return 1
	systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || return 1
	systemctl restart "$SERVICE_NAME" || return 1
	sleep 2
	systemctl is-active --quiet "$SERVICE_NAME"
}

rollback() {
	warn "Der Dienststart ist fehlgeschlagen; der vorherige Stand wird wiederhergestellt."
	systemctl stop "$SERVICE_NAME" >/dev/null 2>&1 || true
	if [ -n "$BIN_BACKUP" ] && [ -f "$BIN_BACKUP" ]; then
		mv -f "$BIN_BACKUP" "$BIN_PATH" || warn "Vorheriges Binary konnte nicht wiederhergestellt werden: $BIN_BACKUP"
	fi
	restore_unit || warn "Vorherige systemd-Unit konnte nicht wiederhergestellt werden."
	systemctl daemon-reload >/dev/null 2>&1 || true
	if [ "$SERVICE_WAS_ACTIVE" -eq 1 ]; then
		systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || warn "Vorheriger Dienst konnte nicht erneut gestartet werden."
	fi
}

show_logs() {
	if command -v journalctl >/dev/null 2>&1; then
		echo
		info "Letzte Dienst-Logs:"
		journalctl -u "$SERVICE_NAME" -n 20 --no-pager 2>&1 || true
	fi
}

show_status() {
	local display_config="$CONFIG_PATH"
	if [ ! -e "$display_config" ]; then
		display_config="$ACTIVE_CONFIG"
	fi

	echo
	info "Installation abgeschlossen"
	printf 'Distribution:     %s\n' "$(detect_distro)"
	printf 'Version:          %s (%s)\n' "$VERSION" "$TAG"
	printf 'Vorherige Version: %s\n' "${PREVIOUS_VERSION:-keine (Neuinstallation)}"
	printf 'Binary:           %s\n' "$BIN_PATH"
	printf 'Konfiguration:    %s\n' "$display_config"
	if [ -f "$STATE_CONFIG" ] && [ "$display_config" != "$STATE_CONFIG" ]; then
		printf 'Konfigurationsziel: %s\n' "$STATE_CONFIG"
	fi
	printf 'Dienst:           %s\n' "$SERVICE_NAME"
	printf 'Dienstbenutzer:   %s:%s\n' "$SERVICE_USER" "$SERVICE_GROUP"
	if systemctl is-active --quiet "$SERVICE_NAME"; then
		printf 'Dienststatus:     %saktiv%s\n' "$C_GREEN" "$C_RESET"
	else
		printf 'Dienststatus:     %snicht aktiv%s\n' "$C_RED" "$C_RESET"
	fi
	echo
	"$BIN_PATH" version 2>&1 || true
	echo
	systemctl --no-pager --full status "$SERVICE_NAME" 2>&1 | sed -n '1,12p' || true
	show_logs

	if [ "$SERVICE_USER" = "root" ]; then
		dashboard_command="$BIN_PATH dashboard --config $display_config"
		setup_command="$BIN_PATH setup --config $ACTIVE_CONFIG"
	else
		dashboard_command="sudo -u $SERVICE_USER $BIN_PATH dashboard --config $display_config"
		setup_command="sudo -u $SERVICE_USER $BIN_PATH setup --config $ACTIVE_CONFIG"
	fi

	cat <<EOF

Bedienung:
  sudo systemctl status $SERVICE_NAME
  sudo journalctl -u $SERVICE_NAME -f
  sudo systemctl restart $SERVICE_NAME
  $dashboard_command
  $setup_command

Dienstbenutzer und Scan-Ordner:
  $SERVICE_USER muss die konfigurierten Scan-Ordner lesen dürfen. Fehlende
  Rechte werden nicht automatisch geändert. Beispiel:
    sudo setfacl -R -m u:$SERVICE_USER:rX /pfad/zum/scan-ordner
    sudo usermod -aG <lesegruppe> $SERVICE_USER && sudo systemctl restart $SERVICE_NAME

Update auf die neueste stabile Version:
  curl -fsSL https://raw.githubusercontent.com/${REPO_OWNER}/${REPO_NAME}/main/install.sh | sudo bash
EOF
}

cleanup() {
	if [ -n "${STAGED_BIN:-}" ] && [ -f "$STAGED_BIN" ]; then
		rm -f "$STAGED_BIN"
	fi
	if [ -n "${TMP_DIR:-}" ] && [ -d "$TMP_DIR" ]; then
		rm -rf "$TMP_DIR"
	fi
}

self_test() {
	local failures=0 tmp
	tmp=$(mktemp -d) || return 1

	check_eq() {
		local label="$1" got="$2" want="$3"
		if [ "$got" != "$want" ]; then
			printf 'FAIL: %s (got %q, want %q)\n' "$label" "$got" "$want"
			failures=$((failures + 1))
		else
			printf 'ok: %s\n' "$label"
		fi
	}
	check_true() {
		local label="$1"
		shift
		if "$@" >/dev/null 2>&1; then
			printf 'ok: %s\n' "$label"
		else
			printf 'FAIL: %s\n' "$label"
			failures=$((failures + 1))
		fi
	}
	check_false() {
		local label="$1"
		shift
		if "$@" >/dev/null 2>&1; then
			printf 'FAIL: %s\n' "$label"
			failures=$((failures + 1))
		else
			printf 'ok: %s\n' "$label"
		fi
	}

	check_eq "detect linux" "$(detect_os Linux)" "linux"
	check_false "reject non-linux" detect_os Darwin
	check_eq "detect amd64" "$(detect_arch x86_64)" "amd64"
	check_eq "detect arm64" "$(detect_arch aarch64)" "arm64"
	check_false "reject unknown architecture" detect_arch riscv64
	printf 'PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"\nID=debian\n' >"$tmp/os-release"
	check_eq "detect distro pretty name" "$(distro_from_file "$tmp/os-release")" "Debian GNU/Linux 12 (bookworm)"
	printf 'NAME="Alpine Linux"\n' >"$tmp/os-release"
	check_eq "detect distro name fallback" "$(distro_from_file "$tmp/os-release")" "Alpine Linux"
	check_eq "missing os-release falls back to Linux" "$(distro_from_file "$tmp/missing-os-release")" "Linux"
	check_eq "relative key path" "$(resolve_config_path /etc/crowdnfo-cli/config.json api-key.txt)" "/etc/crowdnfo-cli/api-key.txt"
	check_eq "absolute state path is preserved" "$(resolve_config_path /etc/crowdnfo-cli/config.json /var/lib/crowdnfo-cli/state.json)" "/var/lib/crowdnfo-cli/state.json"
	check_eq "stable tag" "$(tag_version v1.2.3)" "1.2.3"
	check_true "accept stable release tag" is_stable_tag v1.2.3
	check_false "reject prerelease tag" is_stable_tag v1.2.3-rc1
	check_eq "linux amd64 asset" "$(asset_name 1.2.3 amd64)" "crowdnfo-cli_1.2.3_linux_amd64.tar.gz"
	check_eq "linux arm64 asset" "$(asset_name 1.2.3 arm64)" "crowdnfo-cli_1.2.3_linux_arm64.tar.gz"

	fixture='{"tag_name":"v1.2.3","assets":[{"url":"https://api.github.com/repos/o/r/releases/assets/77","id":77,"node_id":"n","name":"crowdnfo-cli_1.2.3_linux_amd64.tar.gz"}]}'
	check_eq "release tag from JSON" "$(json_string "$fixture" tag_name)" "v1.2.3"
	check_eq "asset API URL from JSON" \
		"$(asset_api_url "$fixture" "crowdnfo-cli_1.2.3_linux_amd64.tar.gz")" \
		"https://api.github.com/repos/o/r/releases/assets/77"
	check_eq "missing asset has no API URL" \
		"$(asset_api_url "$fixture" "crowdnfo-cli_1.2.3_linux_arm64.tar.gz")" ""

	printf 'payload' >"$tmp/asset.tar.gz"
	expected=$(sha256_of "$tmp/asset.tar.gz")
	printf '%s  ./asset.tar.gz\n' "$expected" >"$tmp/SHA256SUMS"
	check_true "checksum matches" verify_checksum "$tmp/asset.tar.gz" "$tmp/SHA256SUMS" asset.tar.gz
	printf '%064d  ./asset.tar.gz\n' 0 >"$tmp/BADSUMS"
	check_false "checksum mismatch is rejected" verify_checksum "$tmp/asset.tar.gz" "$tmp/BADSUMS" asset.tar.gz
	printf '%s  ./other.tar.gz\n' "$expected" >"$tmp/OTHERSUMS"
	check_false "missing checksum entry is rejected" verify_checksum "$tmp/asset.tar.gz" "$tmp/OTHERSUMS" asset.tar.gz

	printf 'old' >"$tmp/old-bin"
	printf 'new' >"$tmp/new-bin"
	chmod 0755 "$tmp/old-bin" "$tmp/new-bin"
	(
		BIN_BACKUP=""
		replace_binary "$tmp/old-bin" "$tmp/new-bin"
	) >/dev/null 2>&1
	check_eq "update replaces binary" "$(cat "$tmp/old-bin")" "new"
	printf 'old' >"$tmp/old-bin"
	check_false "failed update is rejected" replace_binary "$tmp/old-bin" "$tmp/missing-bin"
	check_eq "failed update keeps old binary" "$(cat "$tmp/old-bin")" "old"

	printf '{"state_file":"state.json"}' >"$tmp/config.json"
	printf 'state' >"$tmp/state.json"
	cat >"$tmp/service" <<'UNIT'
[Service]
Type=simple
ExecStart=/bin/true

[Install]
WantedBy=multi-user.target
UNIT
	if (
		SERVICE_USER="testuser"
		SERVICE_GROUP="testgroup"
		SERVICE_NAME="test-service"
		TMP_DIR="$tmp"
		ACTIVE_CONFIG="/var/lib/crowdnfo-cli/config.json"
		BIN_PATH="/usr/local/bin/crowdnfo-cli"
		unit=$(prepare_unit "$tmp/service")
		grep -q '^User=testuser$' "$unit" &&
			grep -q '^Group=testgroup$' "$unit" &&
			grep -q '^ExecStart=/usr/local/bin/crowdnfo-cli watch --config /var/lib/crowdnfo-cli/config.json$' "$unit"
	); then
		printf 'ok: unit gets configured service user and config\n'
	else
		printf 'FAIL: unit gets configured service user and config\n'
		failures=$((failures + 1))
	fi
	if (
		SERVICE_USER="root"
		SERVICE_NAME="test-service"
		TMP_DIR="$tmp"
		unit=$(prepare_unit "$tmp/service")
		! grep -q '^User=' "$unit" &&
			! grep -q '^Group=' "$unit"
	); then
		printf 'ok: root service has no User/Group lines\n'
	else
		printf 'FAIL: root service has no User/Group lines\n'
		failures=$((failures + 1))
	fi
	if (
		CONFIG_PATH="$tmp/config.json"
		STATE_CONFIG="$tmp/other-config.json"
		ACTIVE_CONFIG=$(find_existing_config)
		[ "$ACTIVE_CONFIG" = "$tmp/config.json" ]
	); then
		printf 'ok: existing config is selected\n'
	else
		printf 'FAIL: existing config is selected\n'
		failures=$((failures + 1))
	fi
	check_eq "existing config is unchanged" "$(cat "$tmp/config.json")" '{"state_file":"state.json"}'
	check_eq "existing state is unchanged" "$(cat "$tmp/state.json")" "state"

	rm -rf "$tmp"
	if [ "$failures" -ne 0 ]; then
		printf 'self-test: %d failure(s)\n' "$failures" >&2
		return 1
	fi
	printf 'self-test: ok\n'
}

main() {
	while [ "$#" -gt 0 ]; do
		case "$1" in
		-h | --help)
			usage
			return 0
			;;
		*)
			die "Unbekannte Option: $1"
			;;
		esac
	done

	require_root
	require_cmd curl
	require_cmd tar
	require_cmd systemctl
	require_cmd install
	require_cmd awk
	require_cmd sed
	require_cmd grep
	require_cmd mktemp

	local os arch release_json
	os=$(detect_os) || die "Nicht unterstütztes Betriebssystem. Unterstützt wird Linux."
	[ "$os" = "linux" ] || die "Nicht unterstütztes Betriebssystem. Unterstützt wird Linux."
	arch=$(detect_arch) || die "Nicht unterstützte CPU-Architektur. Unterstützt werden x86_64/amd64 und aarch64/arm64."
	info "Plattform: linux/$arch"
	info "Distribution: $(detect_distro)"
	if [ -x "$BIN_PATH" ]; then
		PREVIOUS_VERSION=$("$BIN_PATH" version 2>/dev/null | head -n1 || true)
	fi

	TMP_DIR=$(mktemp -d) || die "Temporäres Verzeichnis kann nicht angelegt werden."
	trap cleanup EXIT

	info "Ermittle neueste stabile Version von GitHub..."
	if ! release_json=$(fetch -H "Accept: application/vnd.github+json" "${API_BASE}/releases/latest"); then
		if [ -z "$TOKEN" ]; then
			die "GitHub-Release konnte nicht geladen werden. Ist das Repository privat? Setze GITHUB_TOKEN mit Lesezugriff."
		fi
		die "GitHub-Release konnte nicht geladen werden (Token prüfen, API-Limit, Netzwerk)."
	fi
	TAG=$(json_string "$release_json" tag_name)
	[ -n "$TAG" ] || die "GitHub-Release enthält keinen Tag."
	is_stable_tag "$TAG" || die "Release $TAG ist keine stabile Version (vMAJOR.MINOR.PATCH)."
	VERSION=$(tag_version "$TAG")
	local archive
	archive=$(asset_name "$VERSION" "$arch")
	info "Version: $TAG, Asset: $archive"

	download_asset "$release_json" "$archive" "$TMP_DIR/$archive" ||
		die "Download von $archive fehlgeschlagen."
	download_asset "$release_json" "SHA256SUMS" "$TMP_DIR/SHA256SUMS" ||
		die "Download der Prüfsummendatei fehlgeschlagen."
	verify_checksum "$TMP_DIR/$archive" "$TMP_DIR/SHA256SUMS" "$archive" ||
		die "Prüfsummenprüfung fehlgeschlagen; Installation abgebrochen."
	ok "SHA-256-Prüfsumme OK"

	tar -xzf "$TMP_DIR/$archive" -C "$TMP_DIR" || die "Release-Archiv kann nicht entpackt werden."
	local release_dir="$TMP_DIR/crowdnfo-cli_${VERSION}_linux_${arch}"
	[ -f "$release_dir/crowdnfo-cli" ] || die "Binary im Release-Archiv fehlt."
	stage_binary "$release_dir/crowdnfo-cli"
	if [ -n "$PREVIOUS_VERSION" ]; then
		info "Aktualisiere: $PREVIOUS_VERSION -> $VERSION"
	else
		info "Neuinstallation: $VERSION"
	fi

	resolve_service_identity
	ensure_dirs
	ensure_config "$STAGED_BIN"
	fix_config_permissions "$ACTIVE_CONFIG"
	fix_runtime_permissions "$ACTIVE_CONFIG"
	preflight_config "$STAGED_BIN"
	check_scan_permissions "$ACTIVE_CONFIG"

	if systemctl is-active --quiet "$SERVICE_NAME" 2>/dev/null; then
		SERVICE_WAS_ACTIVE=1
		info "Stoppe bestehenden Dienst $SERVICE_NAME..."
		systemctl stop "$SERVICE_NAME" || die "Dienst $SERVICE_NAME kann nicht gestoppt werden."
	fi

	local unit_to_install
	unit_to_install=$(prepare_unit "$release_dir/deploy/crowdnfo-cli.service") ||
		die "systemd-Unit kann nicht vorbereitet werden."
	if ! install_unit "$unit_to_install"; then
		warn "systemd-Unit konnte nicht installiert werden."
		restore_unit || true
		if [ "$SERVICE_WAS_ACTIVE" -eq 1 ]; then
			systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true
		fi
		exit 1
	fi
	if ! replace_binary "$BIN_PATH" "$STAGED_BIN"; then
		warn "Binary konnte nicht ersetzt werden."
		restore_unit || true
		if [ "$SERVICE_WAS_ACTIVE" -eq 1 ]; then
			systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true
		fi
		exit 1
	fi
	ok "Binary installiert: $BIN_PATH"

	if ! start_service; then
		rollback
		show_logs
		die "Dienst $SERVICE_NAME konnte nicht gestartet werden. Das vorherige Binary wurde, sofern vorhanden, wiederhergestellt."
	fi
	ok "Dienst $SERVICE_NAME läuft."

	[ -n "$BIN_BACKUP" ] && rm -f "$BIN_BACKUP"
	BIN_BACKUP=""
	if [ -f "$release_dir/README.md" ]; then
		install -d -m 0755 /usr/local/share/doc/crowdnfo-cli 2>/dev/null || true
		install -m 0644 "$release_dir/README.md" /usr/local/share/doc/crowdnfo-cli/README.md 2>/dev/null || true
	fi
	show_status
}

if [ "${1:-}" = "--self-test" ]; then
	self_test
	exit $?
fi

main "$@"
