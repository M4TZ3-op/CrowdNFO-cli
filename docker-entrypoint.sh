#!/bin/sh
# Container entrypoint: behaves like the regular CLI and never falls into a
# restart loop when the configuration is still missing.
set -eu

CLI=/usr/local/bin/crowdnfo-cli
CONFIG="${CROWDNFO_CLI_CONFIG:-/config/config.json}"

language="${CROWDNFO_LANG:-de}"
case "$language" in
en*)
	t_shell='Shell opened. Use the CLI directly:'
	t_wait='Waiting for %s. Create it with: docker compose run --rm crowdnfo-cli setup'
	t_ready='Configuration found, starting %s'
	;;
*)
	t_shell='Shell geöffnet. Das CLI direkt nutzen:'
	t_wait='Warte auf %s. Einrichtung mit: docker compose run --rm crowdnfo-cli setup'
	t_ready='Konfiguration gefunden, starte %s'
	;;
esac

# Allow a plain shell: docker run -it <image> sh
case "${1:-}" in
sh | ash | bash | /bin/sh | /bin/bash) exec "$@" ;;
esac

# An explicit --config only opts out of the wait when it points somewhere else
# than the container configuration.
explicit_config=0
case " $* " in
*" --config "* | *" --config="* | *" -config "* | *" -config="*)
	explicit_config=1
	case " $* " in
	*" --config $CONFIG "* | *" --config=$CONFIG "* | *" -config $CONFIG "* | *" -config=$CONFIG "*) explicit_config=0 ;;
	esac
	;;
esac

# Informational start page. Without a real terminal /dev/null would otherwise
# be mistaken for a TTY and the CLI would wait for input that never arrives.
show_start_page() {
	if [ -t 0 ]; then
		"$CLI" || true
	else
		CROWDNFO_NO_INTERACTIVE=1 "$CLI" || true
	fi
}

# No command: show the start page (setup is offered there) and open a shell so
# the container stays usable from a console instead of exiting immediately.
if [ "$#" -eq 0 ]; then
	show_start_page
	printf '\n%s\n' "$t_shell"
	printf '  crowdnfo-cli setup\n'
	printf '  crowdnfo-cli scan --dry-run\n'
	printf '  crowdnfo-cli dashboard\n'
	printf '  crowdnfo-cli watch\n\n'
	exec /bin/sh
fi

# Watch mode must not crash-loop while the first setup is still missing.
if [ "$1" = "watch" ] && [ "$explicit_config" -eq 0 ] && [ ! -f "$CONFIG" ]; then
	show_start_page
	printf '\n' >&2
	# shellcheck disable=SC2059
	printf "$t_wait\n" "$CONFIG" >&2
	while [ ! -f "$CONFIG" ]; do
		sleep 5
	done
	# shellcheck disable=SC2059
	printf "$t_ready\n" "$*" >&2
fi

exec "$CLI" "$@"
