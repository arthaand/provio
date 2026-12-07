#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

usage() {
  cat <<'EOF'
Usage: ./run.sh [--worker | --no-worker]

Builds and runs the PROViO / SENTRIX local stack:
  - Go HTTP API        (default http://localhost:5001)
  - Go Background Worker (default http://localhost:5002/healthz; auto-enabled when
                          SENTRIX_EMBEDDED_WORKERS=false or --worker is passed)
  - Next.js Web App    (http://localhost:5000)

Options:
  --worker      Force-start the standalone cmd/worker process
  --no-worker   Do not start the standalone cmd/worker process
  -h, --help    Show this help message
EOF
}

WORKER_MODE="auto"
while (($# > 0)); do
  case "$1" in
    --worker) WORKER_MODE="on" ;;
    --no-worker) WORKER_MODE="off" ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
  esac
  shift
done

for command in go npm; do
  if ! command -v "$command" >/dev/null 2>&1; then
    echo "Error: '$command' is required but was not found in PATH." >&2
    exit 1
  fi
done

# Literal KEY=VALUE loader matching services/api/internal/infrastructure/envfile/dotenv.go
# (never executes shell code or expands $ variables, and preserves pre-set caller env vars).
load_dotenv() {
  local env_file="$1"
  [[ -f "$env_file" ]] || return 0

  local line key val
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    [[ -z "$line" || "${line:0:1}" == "#" ]] && continue
    if [[ "$line" == "export "* ]]; then
      line="${line#export }"
      line="${line#"${line%%[![:space:]]*}"}"
    fi
    [[ "$line" != *"="* ]] && continue

    key="${line%%=*}"
    val="${line#*=}"
    key="${key%"${key##*[![:space:]]}"}"
    val="${val#"${val%%[![:space:]]*}"}"
    val="${val%"${val##*[![:space:]]}"}"

    [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue

    if (( ${#val} >= 2 )); then
      if [[ ( "${val:0:1}" == '"' && "${val: -1}" == '"' ) || ( "${val:0:1}" == "'" && "${val: -1}" == "'" ) ]]; then
        val="${val:1:${#val}-2}"
      fi
    fi

    if [[ -z "${!key+x}" ]]; then
      export "$key=$val"
    fi
  done < "$env_file"
}

load_dotenv "$ROOT_DIR/.env"

# Default cookie_secure=false only outside production (SEC-06 requires true in production).
if [[ -z "${SENTRIX_COOKIE_SECURE+x}" && "${SENTRIX_ENV:-development}" != "production" ]]; then
  export SENTRIX_COOKIE_SECURE="false"
fi

if [[ -z "${SENTRIX_DATABASE_URL:-}" ]]; then
  echo "Error: SENTRIX_DATABASE_URL is not set. Configure it in .env for your running PostgreSQL instance." >&2
  exit 1
fi

if [[ ! -d "$ROOT_DIR/apps/web/node_modules" ]]; then
  echo "Error: frontend dependencies are missing. Run 'npm --prefix apps/web install' first." >&2
  exit 1
fi

WITH_WORKER=false
case "$WORKER_MODE" in
  on)
    WITH_WORKER=true
    export SENTRIX_EMBEDDED_WORKERS="false"
    ;;
  off)
    WITH_WORKER=false
    ;;
  auto)
    if [[ "${SENTRIX_EMBEDDED_WORKERS:-true}" == "false" ]]; then
      WITH_WORKER=true
    fi
    ;;
esac

extract_port() {
  local addr="$1" default_port="$2"
  if [[ "$addr" =~ :([0-9]+)$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
  else
    printf '%s' "$default_port"
  fi
}

API_PORT="$(extract_port "${SENTRIX_API_ADDR:-:5001}" "5001")"
WORKER_ADDR="${SENTRIX_WORKER_HEALTH_ADDR:-:5002}"
WORKER_PORT="$(extract_port "$WORKER_ADDR" "5002")"
WEB_PORT="5000"

check_port_free() {
  local port="$1" label="$2"
  command -v lsof >/dev/null 2>&1 || return 0
  local existing
  existing="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null | head -n 1 || true)"
  if [[ -n "$existing" ]]; then
    echo "Error: port $port ($label) is already in use by PID $existing." >&2
    exit 1
  fi
}

check_port_free "$API_PORT" "SENTRIX API"
if [[ "$WITH_WORKER" == true && "$WORKER_ADDR" != "off" && "$WORKER_ADDR" != "OFF" ]]; then
  check_port_free "$WORKER_PORT" "SENTRIX Worker"
fi
check_port_free "$WEB_PORT" "SENTRIX Web"

TMP_BIN_DIR="$(mktemp -d "${TMPDIR:-/tmp}/sentrix-run.XXXXXX")"
children=()
names=()

terminate_tree() {
  local pid="$1" sig="${2:-TERM}" child
  if command -v pgrep >/dev/null 2>&1; then
    for child in $(pgrep -P "$pid" 2>/dev/null || true); do
      terminate_tree "$child" "$sig"
    done
  fi
  kill "-$sig" "$pid" 2>/dev/null || true
}

cleanup() {
  local pid
  if (( ${#children[@]} > 0 )); then
    for pid in "${children[@]}"; do
      terminate_tree "$pid" TERM
    done
    for pid in "${children[@]}"; do
      wait "$pid" 2>/dev/null || true
    done
  fi
  rm -rf "$TMP_BIN_DIR" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo "Building SENTRIX Go binaries..."
(
  cd "$ROOT_DIR/services/api"
  go build -o "$TMP_BIN_DIR/sentrix-api" ./cmd/api
  if [[ "$WITH_WORKER" == true ]]; then
    go build -o "$TMP_BIN_DIR/sentrix-worker" ./cmd/worker
  fi
)

echo "Starting SENTRIX API at http://localhost:${API_PORT}..."
(cd "$ROOT_DIR/services/api" && exec "$TMP_BIN_DIR/sentrix-api") &
api_pid="$!"
children+=("$api_pid")
names+=("SENTRIX API")

# Wait for API startup migrations/DDL and /healthz before starting Worker & Web.
if command -v curl >/dev/null 2>&1; then
  ready=false
  for _ in $(seq 1 50); do
    if ! kill -0 "$api_pid" 2>/dev/null; then
      status=0
      wait "$api_pid" || status=$?
      echo "Error: SENTRIX API exited during startup (status $status)." >&2
      exit 1
    fi
    if curl -fsS "http://127.0.0.1:${API_PORT}/healthz" >/dev/null 2>&1; then
      ready=true
      break
    fi
    sleep 0.3
  done
  if [[ "$ready" != true ]]; then
    echo "Warning: SENTRIX API /healthz did not respond within 15s; continuing startup..." >&2
  fi
fi

if [[ "$WITH_WORKER" == true ]]; then
  echo "Starting SENTRIX Background Worker (health: ${WORKER_ADDR})..."
  (cd "$ROOT_DIR/services/api" && exec "$TMP_BIN_DIR/sentrix-worker") &
  children+=("$!")
  names+=("SENTRIX Worker")
fi

echo "Starting SENTRIX Web App at http://localhost:${WEB_PORT}..."
(cd "$ROOT_DIR/apps/web" && exec npm run dev) &
children+=("$!")
names+=("SENTRIX Web")

echo "SENTRIX stack is running at http://localhost:${WEB_PORT}. Press Ctrl+C to stop."
while true; do
  for idx in "${!children[@]}"; do
    pid="${children[$idx]}"
    if ! kill -0 "$pid" 2>/dev/null; then
      status=0
      wait "$pid" || status=$?
      echo "Error: ${names[$idx]} (PID $pid) exited (status $status); stopping remaining processes." >&2
      exit 1
    fi
  done
  sleep 1
done
