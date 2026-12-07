#!/usr/bin/env bash
# PROViO server setup (mirrors loopa/deploy/server-setup.sh):
#   ./deploy/server-setup.sh --env staging env        upload deployments/<env>/.env → /etc/provio/<env>.env
#   ./deploy/server-setup.sh --env staging db [dump]   create role + DB, restore a pg_dump (-Fc) file
#   ./deploy/server-setup.sh --env staging nginx      write vhosts for WEB_DOMAIN / API_DOMAIN
#   ./deploy/server-setup.sh --env staging ssl        certbot certificates for both domains
#   ./deploy/server-setup.sh --env staging legacy-stop stop the legacy provio app (:3000) and provio-etl (:8080)
#   ./deploy/server-setup.sh --env staging preview    print the nginx config locally
set -euo pipefail
DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$DEPLOY_DIR/.." && pwd)"
_n=0; for _a in "$@"; do
  if ((_n)); then export DEPLOY_ENV="$_a"; _n=0; continue; fi
  case "$_a" in -e|--env) _n=1 ;; --env=*) export DEPLOY_ENV="${_a#--env=}" ;; esac
done; unset _n _a
source "$DEPLOY_DIR/config.sh"
SSH_OPTS=(-p "$SSH_PORT" -o StrictHostKeyChecking=accept-new -o ConnectTimeout=20 -o ServerAliveInterval=10)
ssh_run() { ssh "${SSH_OPTS[@]}" "$SERVER" "$@"; }
die() { printf '\033[31m✗ %s\033[0m\n' "$*" >&2; exit 1; }
say() { printf '\033[1m%s\033[0m\n' "$*"; }

vhost() { # vhost <domain> <port> [extra server names...] — cert from /etc/letsencrypt/live/<domain>
  local d=$1 p=$2; shift 2
  local names="$d${*:+ $*}"
  cat <<EOF
# Managed by provio deploy/server-setup.sh ($DEPLOY_ENV)
server {
    listen 80;
    server_name $names;
    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 301 https://\$host\$request_uri; }
}
server {
    listen 443 ssl;
    http2 on;
    server_name $names;
    ssl_certificate /etc/letsencrypt/live/$d/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/$d/privkey.pem;
    include /etc/letsencrypt/options-ssl-nginx.conf;
    ssl_dhparam /etc/letsencrypt/ssl-dhparams.pem;
    client_max_body_size 50M;

EOF
  if [[ $p == redirect:* ]]; then
    printf '    location / { return 301 %s$request_uri; }\n}\n' "${p#redirect:}"
    return
  fi
  cat <<EOF
    location / {
        proxy_pass http://127.0.0.1:$p;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 120s;
    }
}
EOF
}

cmd=""; for a in "$@"; do case $a in -e|--env|--env=*|staging|production) ;; *) cmd=${cmd:-$a} ;; esac; done
case $cmd in
  env)
    f="$ROOT/deployments/$DEPLOY_ENV/.env"; [[ -f $f ]] || die "$f tidak ada"
    ssh_run "mkdir -p /etc/provio && chmod 750 /etc/provio && cat > /etc/provio/$DEPLOY_ENV.env.new && chmod 640 /etc/provio/$DEPLOY_ENV.env.new && (id $SERVICE_USER >/dev/null 2>&1 || useradd --system --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin $SERVICE_USER) && chgrp $SERVICE_USER /etc/provio /etc/provio/$DEPLOY_ENV.env.new && mv /etc/provio/$DEPLOY_ENV.env.new /etc/provio/$DEPLOY_ENV.env" < "$f"
    say "✓ /etc/provio/$DEPLOY_ENV.env diperbarui" ;;
  db)
    dump=""; for a in "$@"; do [[ -f $a ]] && dump=$a; done
    pw=$(sed -n -E "s#^SENTRIX_DATABASE_URL=postgres://[^:]+:([^@]+)@.*#\1#p" "$ROOT/deployments/$DEPLOY_ENV/.env")
    [[ -n $pw ]] || die "password DB tidak ditemukan di deployments/$DEPLOY_ENV/.env"
    say "Role $DB_USER & database $DB_NAME"
    ssh_run "sudo -u postgres psql -v ON_ERROR_STOP=1 -q" <<SQL
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '$DB_USER') THEN CREATE ROLE $DB_USER LOGIN PASSWORD '$pw';
  ELSE ALTER ROLE $DB_USER LOGIN PASSWORD '$pw'; END IF;
END \$\$;
SQL
    if [[ -n $dump ]]; then
      say "Restore $(basename "$dump") → $DB_NAME (database lama di-drop)"
      ssh_run "cat > /tmp/provio-restore.dump" < "$dump"
      ssh_run "set -e; systemctl stop provio-worker provio-api 2>/dev/null || true
        sudo -u postgres dropdb --if-exists --force '$DB_NAME'
        sudo -u postgres createdb -O $DB_USER '$DB_NAME'
        sudo -u postgres psql -q -d '$DB_NAME' -c 'CREATE EXTENSION IF NOT EXISTS pgcrypto'
        chmod 644 /tmp/provio-restore.dump
        sudo -u postgres pg_restore --no-owner --no-acl --role=$DB_USER -d '$DB_NAME' /tmp/provio-restore.dump 2>&1 | grep -v 'already exists' | tail -20 || true
        rm -f /tmp/provio-restore.dump
        sudo -u postgres psql -Atq -d '$DB_NAME' -c \"select 'tabel: '||count(*) from information_schema.tables where table_schema not in ('pg_catalog','information_schema')\""
    else
      ssh_run "sudo -u postgres psql -Atq -c \"select 1 from pg_database where datname='$DB_NAME'\" | grep -q 1 || sudo -u postgres createdb -O $DB_USER '$DB_NAME'"
    fi
    say "✓ database siap" ;;
  preview) for s in "${SITES[@]}"; do IFS='|' read -r d p n <<<"$s"; vhost "$d" "$p" $n; done ;;
  nginx)
    for s in "${SITES[@]}"; do
      IFS='|' read -r d p n <<<"$s"
      vhost "$d" "$p" $n | ssh_run "f=/etc/nginx/sites-available/$d; [ -f \$f ] && ! grep -q 'Managed by provio' \$f && cp \$f /etc/nginx/sites-available/.$d.legacy-\$(date +%Y%m%d%H%M%S); cat > \$f && ln -sfn \$f /etc/nginx/sites-enabled/$d"
    done
    ssh_run "nginx -t && systemctl reload nginx"
    say "✓ nginx: ${SITES[*]}" ;;
  ssl) ssh_run "certbot certonly --nginx --non-interactive --agree-tos --keep-until-expiring -d $WEB_DOMAIN -d $API_DOMAIN --cert-name $WEB_DOMAIN --expand 2>&1 | tail -5" ;;
  legacy-stop)
    say "Menghentikan aplikasi provio lama (:3000 next, :8080 provio-etl) — file tidak dihapus"
    # root's PM2: provio-lp → :3000 app lama, provio-etl → :8080, provio → :3001 landing lama
    ssh_run 'export PATH=$(ls -d /root/.nvm/versions/node/*/bin | tail -1):$PATH; pm2 stop provio provio-lp provio-etl && pm2 save; ss -ltnH "( sport = :3000 or sport = :8080 )" || true' ;;
  *) sed -n '2,8p' "$0"; exit 1 ;;
esac
