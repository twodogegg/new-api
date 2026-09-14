#!/usr/bin/env bash
# Deploy local new-api (darl branch) to LAN host darl via local amd64 image build + scp.
# See ../references/deploy-doc.md for full context.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../../.." && pwd)"
# Prefer detecting repo root via git when available
if git -C "$SCRIPT_DIR" rev-parse --show-toplevel >/dev/null 2>&1; then
  REPO_ROOT="$(git -C "$SCRIPT_DIR" rev-parse --show-toplevel)"
fi

BRANCH="${DEPLOY_BRANCH:-darl}"
SSH_HOST="${DEPLOY_SSH_HOST:-darl}"
REMOTE_DIR="${DEPLOY_REMOTE_DIR:-/home/darl/services/new-api}"
HEALTH_URL="${DEPLOY_HEALTH_URL:-http://192.168.0.8:3000/api/status}"
IMAGE_NAME="${DEPLOY_IMAGE_NAME:-new-api}"
IMAGE_TAG_BASE="${DEPLOY_IMAGE_TAG_BASE:-darl}"

SRC_DIR="${DEPLOY_SRC_DIR:-/tmp/new-api-darl-src}"
IMAGE_WORKDIR="${DEPLOY_IMAGE_WORKDIR:-/tmp/new-api-image}"
BINARY_PATH="${DEPLOY_BINARY_PATH:-/tmp/new-api-linux-amd64}"
TAR_PATH="${DEPLOY_TAR_PATH:-/tmp/new-api-darl.tar.gz}"

SKIP_HEALTH=0
KEEP_ARTIFACTS=0
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: deploy.sh [options]

Build linux/amd64 new-api image on this machine and roll it out to darl.

Options:
  --branch <name>     Git branch/ref to archive (default: darl)
  --skip-health       Skip post-deploy /api/status check
  --keep-artifacts    Keep /tmp build artifacts
  --dry-run           Print steps without building or deploying
  -h, --help          Show this help

Environment overrides:
  DEPLOY_BRANCH, DEPLOY_SSH_HOST, DEPLOY_REMOTE_DIR, DEPLOY_HEALTH_URL
  DEPLOY_IMAGE_NAME, DEPLOY_IMAGE_TAG_BASE
EOF
}

log() { printf '[deploy-darl] %s\n' "$*"; }
die() { printf '[deploy-darl] ERROR: %s\n' "$*" >&2; exit 1; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --branch)
      BRANCH="${2:-}"; [[ -n "$BRANCH" ]] || die "--branch requires a value"
      shift 2
      ;;
    --skip-health) SKIP_HEALTH=1; shift ;;
    --keep-artifacts) KEEP_ARTIFACTS=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
done

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

need_cmd git
need_cmd bun
need_cmd go
need_cmd docker
need_cmd ssh
need_cmd scp
need_cmd curl
need_cmd gzip

[[ -d "$REPO_ROOT" ]] || die "repo root not found: $REPO_ROOT"
[[ -f "$REPO_ROOT/go.mod" ]] || die "not a new-api repo: $REPO_ROOT"
git -C "$REPO_ROOT" rev-parse --verify "$BRANCH" >/dev/null 2>&1 \
  || die "git ref not found: $BRANCH"

COMMIT="$(git -C "$REPO_ROOT" rev-parse --short "$BRANCH")"
VERSION="${IMAGE_TAG_BASE}-${COMMIT}"
FULL_IMAGE="${IMAGE_NAME}:${IMAGE_TAG_BASE}"
VERSIONED_IMAGE="${IMAGE_NAME}:${VERSION}"

cleanup() {
  if [[ "$KEEP_ARTIFACTS" -eq 1 ]]; then
    log "keeping artifacts (--keep-artifacts)"
    return
  fi
  rm -rf "$SRC_DIR" "$IMAGE_WORKDIR"
  rm -f "$BINARY_PATH" "$TAR_PATH"
}
trap cleanup EXIT

log "repo=$REPO_ROOT"
log "branch=$BRANCH commit=$COMMIT version=$VERSION"
log "target=$SSH_HOST:$REMOTE_DIR"
log "images=$FULL_IMAGE $VERSIONED_IMAGE"

if [[ "$DRY_RUN" -eq 1 ]]; then
  log "dry-run only; exiting"
  KEEP_ARTIFACTS=1
  exit 0
fi

log "checking ssh connectivity"
ssh -o BatchMode=yes -o ConnectTimeout=10 "$SSH_HOST" "test -f '$REMOTE_DIR/docker-compose.yml'" \
  || die "cannot reach $SSH_HOST or missing $REMOTE_DIR/docker-compose.yml"

log "1/7 export source via git archive"
rm -rf "$SRC_DIR"
mkdir -p "$SRC_DIR"
git -C "$REPO_ROOT" archive "$BRANCH" | tar -x -C "$SRC_DIR"
printf '%s\n' "$VERSION" > "$SRC_DIR/VERSION"

log "2/7 build frontend (bun)"
(
  cd "$SRC_DIR/web"
  bun install --frozen-lockfile
  DISABLE_ESLINT_PLUGIN=true VITE_REACT_APP_VERSION="$VERSION" bun run build
)
[[ -f "$SRC_DIR/web/dist/index.html" ]] || die "frontend build missing web/dist/index.html"

log "3/7 build docs (bun)"
(
  cd "$SRC_DIR/docs-new-api"
  bun install --frozen-lockfile
  bun run build
)
[[ -f "$SRC_DIR/docs-new-api/.vitepress/dist/index.html" ]] || die "docs build missing docs-new-api/.vitepress/dist/index.html"

log "4/7 cross-compile linux/amd64 binary"
(
  cd "$SRC_DIR"
  GO111MODULE=on CGO_ENABLED=0 GOWORK=off GOOS=linux GOARCH=amd64 GOEXPERIMENT=greenteagc \
    go build -ldflags "-s -w -X 'github.com/QuantumNous/new-api/common.Version=$VERSION'" \
    -o "$BINARY_PATH" .
)
[[ -f "$BINARY_PATH" ]] || die "binary not produced: $BINARY_PATH"

log "5/7 build docker image (linux/amd64, provenance/sbom off)"
rm -rf "$IMAGE_WORKDIR"
mkdir -p "$IMAGE_WORKDIR"
cp "$BINARY_PATH" "$IMAGE_WORKDIR/new-api"
cp -R "$SRC_DIR/docs-new-api/.vitepress/dist" "$IMAGE_WORKDIR/docs"
cat > "$IMAGE_WORKDIR/Dockerfile" <<'EOF'
FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata wget \
    && rm -rf /var/lib/apt/lists/* \
    && update-ca-certificates
COPY new-api /new-api
COPY docs /docs
ENV DOCS_DIR=/docs
EXPOSE 3000
WORKDIR /data
ENTRYPOINT ["/new-api"]
EOF
docker build --platform linux/amd64 --provenance=false --sbom=false \
  -t "$FULL_IMAGE" -t "$VERSIONED_IMAGE" "$IMAGE_WORKDIR"

log "6/7 export image and scp to $SSH_HOST"
docker save "$FULL_IMAGE" | gzip -1 > "$TAR_PATH"
REMOTE_TAR="$REMOTE_DIR/new-api-darl.tar.gz"
scp "$TAR_PATH" "${SSH_HOST}:${REMOTE_TAR}"

log "7/7 load image and recreate new-api on $SSH_HOST"
ssh "$SSH_HOST" "cd '$REMOTE_DIR' && gzip -dc new-api-darl.tar.gz | docker load && printf 'services:\\n  new-api:\\n    image: %s\\n' '$FULL_IMAGE' > /tmp/new-api-darl-compose.override.yml && docker compose -f docker-compose.yml -f /tmp/new-api-darl-compose.override.yml up -d --force-recreate --no-deps new-api && rm -f /tmp/new-api-darl-compose.override.yml"

if [[ "$SKIP_HEALTH" -eq 0 ]]; then
  log "waiting for health: $HEALTH_URL"
  ok=0
  for i in $(seq 1 30); do
    if body="$(curl -fsS --max-time 5 "$HEALTH_URL" 2>/dev/null)"; then
      if printf '%s' "$body" | grep -q '"success"[[:space:]]*:[[:space:]]*true'; then
        log "health ok (attempt $i): $body"
        ok=1
        break
      fi
    fi
    sleep 2
  done
  [[ "$ok" -eq 1 ]] || die "health check failed after deploy; inspect: ssh $SSH_HOST 'docker logs --tail 200 new-api'"
fi

log "done. version=$VERSION url=$HEALTH_URL"
