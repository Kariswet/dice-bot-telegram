#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="$ROOT_DIR/source/.env"
IMAGE_NAME="${BOT_IMAGE_NAME:-dice-bot-telegram:latest}"
CONTAINER_NAME="${BOT_CONTAINER_NAME:-dice-bot-telegram}"

if ! command -v docker >/dev/null 2>&1; then
    echo "Error: Docker is not installed or not in PATH." >&2
    exit 1
fi

if [[ ! -f "$ENV_FILE" ]]; then
    echo "Error: $ENV_FILE is missing. Copy source/.env.example to source/.env and configure it." >&2
    exit 1
fi

if ! docker info >/dev/null 2>&1; then
    echo "Error: cannot access the Docker daemon. Start Docker and check access to its socket." >&2
    exit 1
fi

echo "Building $IMAGE_NAME..."
docker build --pull --file "$ROOT_DIR/Dockerfile" --tag "$IMAGE_NAME" "$ROOT_DIR"

if docker container inspect "$CONTAINER_NAME" >/dev/null 2>&1; then
    echo "Replacing existing container $CONTAINER_NAME..."
    docker rm --force "$CONTAINER_NAME" >/dev/null
fi

echo "Starting $CONTAINER_NAME..."
docker run --detach \
    --name "$CONTAINER_NAME" \
    --restart unless-stopped \
    --add-host=host.docker.internal:host-gateway \
    --env-file "$ENV_FILE" \
    "$IMAGE_NAME"

sleep 2
if [[ "$(docker inspect --format '{{.State.Running}}' "$CONTAINER_NAME")" != "true" ]]; then
    echo "Error: the bot container exited during startup. Recent logs:" >&2
    docker logs --tail 50 "$CONTAINER_NAME" >&2 || true
    exit 1
fi

echo "Bot is running. View logs with: docker logs --follow $CONTAINER_NAME"
