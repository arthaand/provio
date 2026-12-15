#!/usr/bin/env bash
# Server side of the PROViO deploy (mirrors loopa/deploy/remote.sh). deploy.sh uploads and runs it over ssh:
#   remote.sh check <backend_root> <frontend_root>
#   remote.sh prepare <root> <name> <release>
#   remote.sh activate <kind> <root> <name> <release> <user> <keep> <timeout> <port|-> <pkg|node_options>
#   remote.sh rollback <kind> <root> <name> <timeout> <port|->
#   remote.sh status <backend_root> <frontend_root>
set -euo pipefail

log() { printf '   %s\n' "$*"; }
die() { printf '   ✗ %s\n' "$*" >&2; exit 1; }
unit_name() { echo "provio-$1"; }
ENV_FILE=/etc/provio/staging.env

ensure_user() {
  id "$1" >/dev/null 2>&1 || useradd --system --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin "$1"
}

write_unit() {
  local kind=$1 base=$2 name=$3 user=$4 port=$5 unit exec env=""
  unit=$(unit_name "$name")
  if [[ $kind == backend ]]; then
    exec="$base/current/server"
    case $name in
      api) env="Environment=SENTRIX_API_ADDR=127.0.0.1:$port" ;;
      worker) env="Environment=SENTRIX_WORKER_HEALTH_ADDR=127.0.0.1:$port" ;;
    esac
  else
    local node; node=$(command -v node) || die "node tidak ditemukan di server"
    exec="$node $base/current/node_modules/next/dist/bin/next start -H 127.0.0.1 -p $port"
    env="Environment=NODE_ENV=production
Environment=PORT=$port"
  fi
  cat > "/etc/systemd/system/$unit.service.new" <<EOF
# Managed by provio deploy/remote.sh — changes are overwritten on the next deploy
[Unit]
Description=PROViO $name
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=$user
Group=$user
UMask=0077
WorkingDirectory=$base/current
ExecStart=$exec
EnvironmentFile=$ENV_FILE
$env
Restart=always
RestartSec=3
LimitNOFILE=65536
NoNewPrivileges=true
PrivateTmp=true
PrivateDevices=true
ProtectHome=true
ProtectSystem=strict
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
LockPersonality=true
ReadWritePaths=$base/shared $base/current

[Install]
WantedBy=multi-user.target
EOF
  if ! cmp -s "/etc/systemd/system/$unit.service.new" "/etc/systemd/system/$unit.service" 2>/dev/null; then
    mv "/etc/systemd/system/$unit.service.new" "/etc/systemd/system/$unit.service"
    systemctl daemon-reload
  else
    rm -f "/etc/systemd/system/$unit.service.new"
  fi
  systemctl enable "$unit" >/dev/null 2>&1 || true
}

healthy() {
  local unit=$1 port=$2 timeout=$3 start restarts0 restarts
  restarts0=$(systemctl show -p NRestarts --value "$unit" 2>/dev/null || echo 0)
  start=$(date +%s)
  while (( $(date +%s) - start < timeout )); do
    sleep 2
    restarts=$(systemctl show -p NRestarts --value "$unit" 2>/dev/null || echo 0)
    [[ $restarts != "$restarts0" ]] && return 1
    systemctl is-active --quiet "$unit" || continue
    if [[ -z $port || $port == - ]]; then
      (( $(date +%s) - start >= 8 )) && return 0
    elif ss -ltnH "sport = :$port" 2>/dev/null | grep -q .; then
      return 0
    fi
  done
  return 1
}

switch_to() {
  local base=$1 rel=$2 unit=$3
  ln -sfn "$rel" "$base/current.tmp" && mv -Tf "$base/current.tmp" "$base/current"
  systemctl restart "$unit"
}

prune() {
  local base=$1 keep=$2 current
  current=$(readlink -f "$base/current" 2>/dev/null || true)
  ls -1d "$base"/releases/*/ 2>/dev/null | sed 's#/$##' | sort -r | tail -n +"$((keep + 1))" | while read -r old; do
    [[ $(readlink -f "$old") == "$current" ]] || rm -rf "$old"
  done
}

cmd=${1:-}; shift || true
case $cmd in
check)
  echo "   OS      : $(. /etc/os-release 2>/dev/null && echo "$PRETTY_NAME") ($(uname -m))"
  echo "   node    : $(node -v 2>/dev/null || echo 'TIDAK ADA') / npm $(npm -v 2>/dev/null || echo '-')"
  echo "   go      : $(PATH=/usr/local/go/bin:$PATH go version 2>/dev/null || echo 'TIDAK ADA')"
  echo "   postgres: $(pg_isready -h 127.0.0.1 2>&1 || true)"
  echo "   env     : $([[ -f $ENV_FILE ]] && echo "$ENV_FILE ada" || echo "$ENV_FILE BELUM ADA (server-setup.sh env)")"
  for root in "$@"; do
    [[ -d $root ]] || { echo "   $root belum ada"; continue; }
    for d in "$root"/*/; do
      [[ -d "$d/releases" ]] || continue
      printf '   %-10s release=%s\n' "$(basename "$d")" "$(basename "$(readlink -f "$d/current" 2>/dev/null)")"
    done
  done
  ;;

prepare)
  root=$1 name=$2 release=$3; base="$root/$name"
  rm -rf "$base/releases/$release"
  mkdir -p "$base/releases/$release" "$base/shared"
  ;;

activate)
  kind=$1 root=$2 name=$3 release=$4 user=$5 keep=$6 timeout=$7 port=$8 extra=$9
  base="$root/$name"; rel="$base/releases/$release"; unit=$(unit_name "$name")
  [[ -d $rel ]] || die "release $rel tidak ada"
  [[ -f $ENV_FILE ]] || { rm -rf "$rel"; die "$ENV_FILE belum ada (jalankan ./deploy/server-setup.sh --env staging env)"; }
  ensure_user "$user"
  if [[ $kind == frontend ]]; then
    # Reuse cached node_modules via hardlink copy (cp -al): instant, zero symlinks (Turbopack-safe), rollback-safe
    lock_hash=$(sha256sum "$rel/package-lock.json" 2>/dev/null | awk '{print $1}' | cut -c1-16)
    nm_parent="$base/shared/nm-${lock_hash:-default}"
    nm_cache="$nm_parent/node_modules"
    if [[ -d "$nm_cache" && -f "$nm_parent/.ready" ]]; then
      log "node_modules cache hit ($lock_hash)…"
      cp -al "$nm_cache" "$rel/node_modules"
    else
      log "npm ci…"
      rm -rf "$nm_parent"
      mkdir -p "$nm_parent"
      (cd "$rel" && npm ci --legacy-peer-deps --prefer-offline --no-audit --no-fund --loglevel=error) > "$base/shared/last-install.log" 2>&1 \
        || { tail -30 "$base/shared/last-install.log" >&2; rm -rf "$rel"; die "$name: npm ci gagal, versi lama tetap jalan"; }
      cp -al "$rel/node_modules" "$nm_cache"
      touch "$nm_parent/.ready"
      chown -R "$user:$user" "$nm_parent"
    fi
    # Reuse Next.js incremental build cache across releases without symlinks
    mkdir -p "$rel/.next"
    [[ -d "$base/shared/next-cache" ]] && cp -a "$base/shared/next-cache" "$rel/.next/cache"
    log "next build…"
    (cd "$rel" && set -a && . "$ENV_FILE" && set +a \
      && NODE_OPTIONS="$extra" NEXT_TELEMETRY_DISABLED=1 npm run build --silent -- --no-lint) > "$base/shared/last-build.log" 2>&1 \
      || { tail -30 "$base/shared/last-build.log" >&2; rm -rf "$rel"; die "$name: build gagal (log: $base/shared/last-build.log), versi lama tetap jalan"; }
    if [[ -d "$rel/.next/cache" ]]; then
      rm -rf "$base/shared/next-cache"
      cp -al "$rel/.next/cache" "$base/shared/next-cache"
    fi
  else
    export PATH="/usr/local/go/bin:$PATH"
    command -v go >/dev/null || die "go tidak ditemukan di server"
    log "go build $extra…"
    mkdir -p /opt/provio-deploy/gomod /opt/provio-deploy/gocache
    srcdir="$rel/$(cat "$rel/.srcdir")"
    (cd "$srcdir" && CGO_ENABLED=0 GOMODCACHE=/opt/provio-deploy/gomod GOCACHE=/opt/provio-deploy/gocache \
      go build -buildvcs=false -trimpath -ldflags "-s -w" -o "$rel/server" "$extra") \
      || { rm -rf "$rel"; die "$name: go build gagal, versi lama tetap jalan"; }
    # Migrations are read from the working directory at startup; keep them next to the binary
    [[ -d "$srcdir/migrations" ]] && cp -a "$srcdir/migrations" "$rel/migrations"
    find "$rel" -mindepth 1 -maxdepth 1 ! -name server ! -name REVISION ! -name migrations -exec rm -rf {} +
    chmod 755 "$rel/server"
  fi
  chown "$user:$user" "$base" "$base/shared"
  chown -R "$user:$user" "$rel"
  chmod 0750 "$base" "$base/shared"
  previous=$(readlink -e "$base/current" 2>/dev/null || true)
  write_unit "$kind" "$base" "$name" "$user" "$port"
  switch_to "$base" "$rel" "$unit"
  if healthy "$unit" "$port" "$timeout"; then
    log "✓ $name aktif ($release, port $port)"
    prune "$base" "$keep"
  else
    journalctl -u "$unit" -n 25 --no-pager >&2 || true
    if [[ -n $previous && -d $previous ]]; then
      switch_to "$base" "$previous" "$unit"; rm -rf "$rel"
      die "$name gagal start, dikembalikan ke $(basename "$previous")"
    fi
    systemctl stop "$unit" || true
    die "$name gagal start (belum ada versi sebelumnya)"
  fi
  ;;

rollback)
  kind=$1 root=$2 name=$3 timeout=$4 port=$5
  base="$root/$name"; unit=$(unit_name "$name")
  current=$(basename "$(readlink -f "$base/current")")
  prev=$(ls -1 "$base/releases" | sort | awk -v c="$current" '$0 < c' | tail -1)
  [[ -n $prev ]] || die "$name: tidak ada release sebelumnya"
  switch_to "$base" "$base/releases/$prev" "$unit"
  healthy "$unit" "$port" "$timeout" && log "✓ $name kembali ke $prev" || die "$name tidak sehat setelah rollback"
  ;;

status)
  for root in "$@"; do
    [[ -d $root ]] || continue
    for d in "$root"/*/; do
      [[ -d "$d/releases" ]] || continue
      n=$(basename "$d")
      printf '   %-10s %-10s %s\n' "$n" "$(systemctl is-active "$(unit_name "$n")" 2>/dev/null || true)" \
        "$(basename "$(readlink -f "$d/current" 2>/dev/null)")"
    done
  done
  ;;

*) die "perintah tidak dikenal: $cmd" ;;
esac
