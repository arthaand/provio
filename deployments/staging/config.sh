# PROViO / SENTRIX Environment Profile: STAGING (provio.co.id / api.provio.co.id)
# Loaded by `./deploy/deploy.sh --env staging` & `./deploy/server-setup.sh --env staging`.
# Override host/SSH per machine in deployments/staging/config.local.sh (gitignored).

DEPLOY_ENV="staging"
APP_ENV="staging"
ROOT_DOMAIN="provio.co.id"

SERVER="${STAGING_SERVER:-root@168.231.118.73}"
SSH_PORT="${STAGING_SSH_PORT:-22}"
BACKEND_ROOT="/opt/backend/provio-sentrix"
FRONTEND_ROOT="/opt/frontend/provio-sentrix"
SERVICE_USER="provio"

KEEP_RELEASES=5
HEALTH_TIMEOUT=90
BUILD_NODE_OPTIONS="--max-old-space-size=3072"

# Ports on the shared server (Loopa uses 13000+/18000+/19000+, legacy provio 3000/3001/8080)
API_PORT=15001
WORKER_HEALTH_PORT=15002
WEB_PORT=15000

WEB_DOMAIN="provio.co.id"
API_DOMAIN="api.provio.co.id"
# Nginx sites: cert-name/domain|port|extra server names
SITES=(
  "provio.co.id|$WEB_PORT|www.provio.co.id"
  "api.provio.co.id|$API_PORT"
)

DB_NAME="provio-stg-db"
DB_USER="provio_stg"
