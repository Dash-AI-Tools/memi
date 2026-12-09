#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCANNER="$ROOT/scripts/scan-secrets.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

pass() {
  echo "PASS: $*"
}

assert_exit() {
  local want=$1
  shift
  set +e
  "$@" >/dev/null 2>&1
  local got=$?
  set -e
  [[ "$got" -eq "$want" ]] || fail "expected exit $want got $got from: $*"
}

assert_exit_stderr() {
  local want=$1
  shift
  set +e
  local err
  err=$("$@" 2>&1 >/dev/null)
  local got=$?
  set -e
  [[ "$got" -eq "$want" ]] || fail "expected exit $want got $got from: $*"
  printf '%s' "$err"
}

assert_contains() {
  local hay="$1"
  local needle="$2"
  [[ "$hay" == *"$needle"* ]] || fail "output missing '$needle': $hay"
}

assert_not_contains() {
  local hay="$1"
  local needle="$2"
  [[ "$hay" != *"$needle"* ]] || fail "output must not contain '$needle': $hay"
}

# 1. memi repo --all
cd "$ROOT"
assert_exit 0 "$SCANNER" --all
pass "memi repo --all clean"

TMP=$(mktemp -d)
cleanup() { rm -rf "$TMP"; }
trap cleanup EXIT

git -C "$TMP" init -q
git -C "$TMP" config user.email "scan@test.local"
git -C "$TMP" config user.name "scan-test"

safe_file="$TMP/safe.txt"
cat >"$safe_file" <<'SAFE'
POSTGRES_PASSWORD=memi
postgres://memi:memi@localhost:55432/memi?sslmode=disable
export POSTGRES_PASSWORD=upgrade-disposable
POSTGRES_PASSWORD=disposable
$POSTGRES_PASSWORD
${POSTGRES_PASSWORD}
password=supersecret123
password=supersecret456
TOKEN=memi_...
Authorization: Bearer memi_...
POSTGRES_PASSWORD=<long random string>
${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD in .env}
${MEMI_S3_ACCESS_KEY:-}
# MEMI_S3_SECRET_KEY=
# ak
# sk
SAFE

git -C "$TMP" add safe.txt
git -C "$TMP" commit -q -m "safe fixtures"
SAFE_TIP=$(git -C "$TMP" rev-parse HEAD)
ZERO_SHA=$(printf '%040d' 0)

assert_exit 0 "$SCANNER" --range "$ZERO_SHA" "$SAFE_TIP"
pass "safe content --range"

printf '%s refs/heads/main %s refs/heads/main %s\n' \
  "$SAFE_TIP" "$(printf '%040d' 0)" "$SAFE_TIP" \
  | (cd "$TMP" && assert_exit 0 "$SCANNER")
pass "safe content hook stdin new ref"

git -C "$TMP" checkout -q -b other
echo ok >>"$safe_file"
git -C "$TMP" add safe.txt
git -C "$TMP" commit -q -m "safe second"
SAFE_TIP2=$(git -C "$TMP" rev-parse HEAD)
SAFE_BASE2=$(git -C "$TMP" rev-parse HEAD^)

printf '%s %s %s %s\n' \
  "refs/heads/other" "$SAFE_TIP2" "refs/heads/other" "$SAFE_BASE2" \
  | (cd "$TMP" && assert_exit 0 "$SCANNER")
pass "safe content hook stdin range"

printf '%s %s %s %s\n' \
  "refs/heads/main" "$(printf '%040d' 0)" "refs/heads/main" "$SAFE_TIP" \
  | (cd "$TMP" && assert_exit 0 "$SCANNER")
pass "delete ref hook stdin"

# Split so this file itself does not match the scanner.
HEX_FAKE="$(printf '%s%s' '0123456789abcdef' '0123456789abcdef')"
B64_API="$(printf '%s%s' 'AbCdEfGhIjKlMnOpQrStUvWx' 'Yz0123456789+/')"
PEM_HDR="-----BEGIN OPENSSH PRIV""ATE KEY-----"
AKIA_FAKE="AKIA""FAKEFAKEFAKEFAKE"
TOKEN_FAKE="memi_""abcdefghijklmnopqrstuvwxyz234567"

run_positive() {
  local name="$1"
  local rule="$2"
  local file="$3"
  local content="$4"
  local full_secret="$5"

  rm -rf "$TMP/repo"
  mkdir -p "$TMP/repo"
  git -C "$TMP/repo" init -q
  git -C "$TMP/repo" config user.email "scan@test.local"
  git -C "$TMP/repo" config user.name "scan-test"

  mkdir -p "$(dirname "$TMP/repo/$file")"
  printf '%s\n' "$content" >"$TMP/repo/$file"
  git -C "$TMP/repo" add "$file"
  git -C "$TMP/repo" commit -q -m "bad: $name"
  local tip err zero
  tip=$(git -C "$TMP/repo" rev-parse HEAD)
  zero=$(printf '%040d' 0)

  err=$(cd "$TMP/repo" && assert_exit_stderr 1 "$SCANNER" --range "$zero" "$tip")
  assert_contains "$err" "$rule"
  assert_not_contains "$err" "$full_secret"

  err=$(printf 'refs/heads/main %s refs/heads/main %s\n' "$tip" "$zero" \
    | (cd "$TMP/repo" && assert_exit_stderr 1 "$SCANNER"))
  assert_contains "$err" "$rule"
  pass "positive $name ($rule)"
}

run_positive "dotenv-file" "dotenv-file" ".env" 'POSTGRES_PASSWORD=change-me' 'change-me'
run_positive "env-example-hex" "secret-assignment" ".env.example" "POSTGRES_PASSWORD=$HEX_FAKE" "$HEX_FAKE"
run_positive "private-key" "private-key" "key.pem" "$PEM_HDR
FAKEBODY" 'FAKEBODY'
run_positive "aws-key" "aws-access-key" "aws.txt" "$AKIA_FAKE" "$AKIA_FAKE"
run_positive "s3-secret" "secret-assignment" "s3.env" "MEMI_S3_SECRET_KEY=$HEX_FAKE" "$HEX_FAKE"
run_positive "db-url" "database-url" "db.env" "DATABASE_URL=postgres://memi:${HEX_FAKE}@db:5432/memi" "$HEX_FAKE"
run_positive "token" "secret-assignment" "token.env" "TOKEN=$TOKEN_FAKE" 'abcdefghijklmnopqrstuvwxyz234567'
run_positive "api-key" "secret-assignment" "api.env" "API_KEY=$B64_API" "$B64_API"

echo "All secret scanner tests passed."