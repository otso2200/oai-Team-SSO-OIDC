#!/usr/bin/env sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
HELPER="$SCRIPT_DIR/compose-up-as-creator.sh"
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

cat > "$TMP_DIR/id" <<'STUB'
#!/usr/bin/env sh
case "$1" in
  -u) printf '%s\n' "${TEST_ID_U:-0}" ;;
  -g) printf '%s\n' "${TEST_ID_G:-0}" ;;
  *) exit 64 ;;
esac
STUB
chmod +x "$TMP_DIR/id"

assert_output() {
  name="$1"
  expected="$2"
  shift 2
  actual=$(env -i PATH="$TMP_DIR:/usr/bin:/bin" "$@" "$HELPER" --print-env)
  if [ "$actual" != "$expected" ]; then
    printf 'FAIL %s\nexpected:\n%s\nactual:\n%s\n' "$name" "$expected" "$actual" >&2
    exit 1
  fi
  printf 'ok - %s\n' "$name"
}

assert_output "root fallback" "APP_UID=0
APP_GID=0" TEST_ID_U=0 TEST_ID_G=0

assert_output "sudo originator wins" "APP_UID=501
APP_GID=20" TEST_ID_U=0 TEST_ID_G=0 SUDO_UID=501 SUDO_GID=20

assert_output "normal user fallback" "APP_UID=1000
APP_GID=1000" TEST_ID_U=1000 TEST_ID_G=1000

assert_output "explicit APP_UID and APP_GID win" "APP_UID=2000
APP_GID=3000" TEST_ID_U=1000 TEST_ID_G=1000 SUDO_UID=501 SUDO_GID=20 APP_UID=2000 APP_GID=3000

printf 'compose user helper validation passed\n'
