#!/usr/bin/env bash
# PROViO deploy (mirrors loopa/deploy/deploy.sh): uploads Go source and builds natively on the server,
# uploads the Next.js app and runs npm ci + next build on the server, installs each as a systemd unit,
# health-checks it and rolls back automatically when it fails.
set -euo pipefail

DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$DEPLOY_DIR/.." && pwd)"

_n=0; for _a in "$@"; do
  if ((_n)); then export DEPLOY_ENV="$_a"; _n=0; continue; fi
  case "$_a" in -e|--env) _n=1 ;; --env=*) export DEPLOY_ENV="${_a#--env=}" ;; esac
done; unset _n _a

# shellcheck source=config.sh
source "$DEPLOY_DIR/config.sh"

RELEASE="$(date +%Y%m%d-%H%M%S)"
REMOTE_HELPER="/opt/provio-deploy/remote.sh"
SSH_OPTS=(-p "$SSH_PORT" -o StrictHostKeyChecking=accept-new -o IPQoS=none -o ServerAliveInterval=10 -o ServerAliveCountMax=18 -o ConnectTimeout=20)
YES=0 DRY=0; FAILED=()

say()  { printf '\033[1m%s\033[0m\n' "$*"; }
info() { printf '   %s\n' "$*"; }
warn() { printf '\033[33m   ! %s\033[0m\n' "$*"; }
die()  { printf '\033[31m✗ %s\033[0m\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
Pemakaian: ./deploy/deploy.sh <perintah> [nama...] [opsi]

Perintah:
  check                 cek kesiapan server
  all                   deploy semua backend lalu frontend
  backend [api|worker]  deploy service Go
  frontend [web]        deploy aplikasi Next.js
  status                status service di server
  rollback <nama>       kembali ke release sebelumnya
  logs <nama> [-f]      log systemd
  list                  daftar service/app

Opsi:
  -e, --env <nama>  staging (default)
  --dry-run         tampilkan rencana tanpa mengubah server
  -y, --yes         tanpa konfirmasi
EOF
}

ssh_run() { ssh "${SSH_OPTS[@]}" "$SERVER" "$@"; }
remote()  { ssh_run "bash $REMOTE_HELPER $(printf '%q ' "$@")"; }
upload_helper() { ssh_run "mkdir -p $(dirname "$REMOTE_HELPER") && cat > '$REMOTE_HELPER' && chmod 700 '$REMOTE_HELPER'" < "$DEPLOY_DIR/remote.sh"; }

upload_tar() { # upload_tar <local base> <remote dir> <path> [tar excludes...]
  local src=$1 dst=$2 path=$3; shift 3
  COPYFILE_DISABLE=1 tar --no-xattrs "$@" -C "$src" -czf - "$path" | ssh_run "mkdir -p '$dst' && tar -xzf - -C '$dst'"
}

find_entry() { local n=$1; shift; for e in "$@"; do [[ ${e%%|*} == "$n" ]] && { echo "$e"; return 0; }; done; return 1; }

deploy_backend() {
  local name path pkg port; IFS='|' read -r name path pkg port <<<"$1"
  local base="$BACKEND_ROOT/$name"
  say "▸ $name (port $port)"
  ((DRY)) && { info "akan diunggah: $path → $SERVER:$base/releases/$RELEASE, go build $pkg di server"; return 0; }
  remote prepare "$BACKEND_ROOT" "$name" "$RELEASE"
  upload_tar "$ROOT" "$base/releases/$RELEASE/src" "$path" --exclude bin --exclude tmp --exclude .env --exclude '.env.*' \
    --exclude '*.log' --exclude '*_test.go' --exclude "$path/api" --exclude "$path/worker" --exclude "$path/sentrixctl"
  ssh_run "echo 'src/$path' > '$base/releases/$RELEASE/.srcdir' && echo '$REVISION' > '$base/releases/$RELEASE/REVISION'"
  remote activate backend "$BACKEND_ROOT" "$name" "$RELEASE" "$SERVICE_USER" "$KEEP_RELEASES" "$HEALTH_TIMEOUT" "$port" "$pkg" \
    || FAILED+=("$name")
}

deploy_frontend() {
  local name path port; IFS='|' read -r name path port <<<"$1"
  local base="$FRONTEND_ROOT/$name" excludes=()
  say "▸ $name (port $port)"
  for x in "${FRONTEND_EXCLUDES[@]}"; do excludes+=(--exclude "$x"); done
  ((DRY)) && { info "akan diunggah: $path → $SERVER:$base/releases/$RELEASE, npm ci + next build di server"; return 0; }
  remote prepare "$FRONTEND_ROOT" "$name" "$RELEASE"
  upload_tar "$ROOT/$path" "$base/releases/$RELEASE" . "${excludes[@]}"
  ssh_run "echo '$REVISION' > '$base/releases/$RELEASE/REVISION'"
  remote activate frontend "$FRONTEND_ROOT" "$name" "$RELEASE" "$SERVICE_USER" "$KEEP_RELEASES" "$HEALTH_TIMEOUT" "$port" "$BUILD_NODE_OPTIONS" \
    || FAILED+=("$name")
}

run_deploy() {
  local what=$1; shift
  local back=() front=() e
  if [[ $what == all || $what == backend ]]; then
    if (($#)) && [[ $what == backend ]]; then for n in "$@"; do back+=("$(find_entry "$n" "${BACKEND_SERVICES[@]}" || die "backend '$n' tidak ada")"); done
    else back=("${BACKEND_SERVICES[@]}"); fi
  fi
  if [[ $what == all || $what == frontend ]]; then
    if (($#)) && [[ $what == frontend ]]; then for n in "$@"; do front+=("$(find_entry "$n" "${FRONTEND_APPS[@]}" || die "frontend '$n' tidak ada")"); done
    else front=("${FRONTEND_APPS[@]}"); fi
  fi
  REVISION="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
  [[ -n "$(git -C "$ROOT" status --porcelain 2>/dev/null | head -1)" ]] && { REVISION+="-dirty"; warn "ada perubahan yang belum di-commit; yang di-deploy adalah isi folder saat ini"; }
  say "Deploy [$DEPLOY_ENV] $RELEASE ($REVISION) → $SERVER"
  ((${#back[@]})) && info "backend : ${back[*]%%|*}"
  ((${#front[@]})) && info "frontend: ${front[*]%%|*}"
  if ((!YES && !DRY)); then read -r -p "Lanjut? [y/N] " a; [[ $a == [yY] ]] || die "dibatalkan"; fi
  ((DRY)) || upload_helper
  for e in "${back[@]+"${back[@]}"}"; do deploy_backend "$e"; done
  for e in "${front[@]+"${front[@]}"}"; do deploy_frontend "$e"; done
  ((${#FAILED[@]})) && die "Gagal: ${FAILED[*]}"
  say "✓ Selesai ($RELEASE)"
}

main() {
  local args=() cmd
  while (($#)); do
    case "$1" in
      -e|--env) shift 2; continue ;;
      --env=*) shift; continue ;;
      -y|--yes) YES=1 ;;
      --dry-run) DRY=1 ;;
      *) args+=("$1") ;;
    esac
    shift
  done
  set -- "${args[@]+"${args[@]}"}"
  cmd=${1:-help}; shift || true
  case $cmd in
    all) run_deploy all ;;
    backend|frontend) run_deploy "$cmd" "$@" ;;
    check)  upload_helper; remote check "$BACKEND_ROOT" "$FRONTEND_ROOT" ;;
    status) upload_helper; remote status "$BACKEND_ROOT" "$FRONTEND_ROOT" ;;
    rollback)
      (($# == 1)) || die "pemakaian: rollback <nama>"
      local e kind root port
      if e=$(find_entry "$1" "${BACKEND_SERVICES[@]}"); then kind=backend root=$BACKEND_ROOT port=${e##*|}
      elif e=$(find_entry "$1" "${FRONTEND_APPS[@]}"); then kind=frontend root=$FRONTEND_ROOT port=${e##*|}
      else die "tidak ada '$1'"; fi
      upload_helper; remote rollback "$kind" "$root" "$1" "$HEALTH_TIMEOUT" "$port" ;;
    logs)
      (($# >= 1)) || die "pemakaian: logs <nama> [-f]"
      if [[ ${2:-} == -f ]]; then ssh -t "${SSH_OPTS[@]}" "$SERVER" "journalctl -u provio-$1 -f -n 100"
      else ssh_run "journalctl -u provio-$1 -n 200 --no-pager"; fi ;;
    list) say Backend; printf '   %s\n' "${BACKEND_SERVICES[@]}"; say Frontend; printf '   %s\n' "${FRONTEND_APPS[@]}" ;;
    help|-h|--help) usage ;;
    *) usage; exit 1 ;;
  esac
}

main "$@"
