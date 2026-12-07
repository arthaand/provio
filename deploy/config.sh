# Deploy settings for PROViO / SENTRIX (mirrors loopa/deploy). Read by deploy.sh & server-setup.sh.
# Local overrides: deploy/config.local.sh

SERVER="root@168.231.118.73"
SSH_PORT=22
BACKEND_ROOT="/opt/backend/provio-sentrix"   # <root>/<service>/{releases,shared,current}
FRONTEND_ROOT="/opt/frontend/provio-sentrix"
SERVICE_USER="provio"
KEEP_RELEASES=5
HEALTH_TIMEOUT=90
BUILD_NODE_OPTIONS="--max-old-space-size=3072"

# Backend services: name|module dir|main package|port (- = no port probe)
BACKEND_SERVICES=(
  "api|services/api|./cmd/api|API_PORT"
  "worker|services/api|./cmd/worker|WORKER_HEALTH_PORT"
)
# Frontend apps: name|dir|port
FRONTEND_APPS=(
  "web|apps/web|WEB_PORT"
)
FRONTEND_EXCLUDES=(node_modules .next .env '.env.*' '*.tsbuildinfo' .DS_Store)

_REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_ENV="${DEPLOY_ENV:-staging}"
if [[ ! -f "$_REPO_ROOT/deployments/$DEPLOY_ENV/config.sh" ]]; then
  echo "ERROR: profil environment '$DEPLOY_ENV' tidak ditemukan di deployments/$DEPLOY_ENV/config.sh" >&2
  exit 1
fi
# shellcheck source=/dev/null
source "$_REPO_ROOT/deployments/$DEPLOY_ENV/config.sh"
[[ -f "$_REPO_ROOT/deployments/$DEPLOY_ENV/config.local.sh" ]] && source "$_REPO_ROOT/deployments/$DEPLOY_ENV/config.local.sh"
[[ -f "$(dirname "${BASH_SOURCE[0]}")/config.local.sh" ]] && source "$(dirname "${BASH_SOURCE[0]}")/config.local.sh"
unset _REPO_ROOT

# Resolve symbolic ports from the environment profile
_resolve() { local out=() e n d p port; for e in "$@"; do IFS='|' read -r n d p port <<<"$e"; out+=("$n|$d|$p|${!port:-$port}"); done; printf '%s\n' "${out[@]}"; }
_tmp=(); while IFS= read -r l; do _tmp+=("$l"); done < <(_resolve "${BACKEND_SERVICES[@]}"); BACKEND_SERVICES=("${_tmp[@]}")
_tmp=(); for e in "${FRONTEND_APPS[@]}"; do IFS='|' read -r n d port <<<"$e"; _tmp+=("$n|$d|${!port:-$port}"); done; FRONTEND_APPS=("${_tmp[@]}")
unset _tmp l e n d port
