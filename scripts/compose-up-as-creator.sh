#!/usr/bin/env sh
set -eu

# Run Docker Compose with a container user that matches the repository creator.
# If invoked through sudo, prefer SUDO_UID/SUDO_GID so bind-mounted files remain
# readable by the original user. Otherwise, use the current process UID/GID.
resolve_app_ids() {
  APP_UID="${APP_UID:-${SUDO_UID:-$(id -u)}}"
  APP_GID="${APP_GID:-${SUDO_GID:-$(id -g)}}"
  export APP_UID APP_GID
}

print_usage() {
  cat <<'USAGE'
Usage: scripts/compose-up-as-creator.sh [docker compose up args...]

Exports APP_UID and APP_GID from SUDO_UID/SUDO_GID when present, otherwise
from the current process id, then runs: docker compose up <args>.

Utility modes:
  --print-env    Print the resolved APP_UID/APP_GID and exit.
  --dry-run      Print the docker compose command and exit.
USAGE
}

resolve_app_ids

case "${1:-}" in
  --help|-h)
    print_usage
    exit 0
    ;;
  --print-env)
    printf 'APP_UID=%s\nAPP_GID=%s\n' "$APP_UID" "$APP_GID"
    exit 0
    ;;
  --dry-run)
    shift
    printf 'APP_UID=%s APP_GID=%s docker compose up' "$APP_UID" "$APP_GID"
    for arg in "$@"; do
      printf ' %s' "$arg"
    done
    printf '\n'
    exit 0
    ;;
esac

exec docker compose up "$@"
