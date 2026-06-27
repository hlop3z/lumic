#!/usr/bin/env bash
#
# build.sh — build (and optionally run) the lumic Docker image.
#
# Usage:
#   ./build.sh                  Build image tagged lumic:latest
#   ./build.sh -t v1.2.3        Build image tagged lumic:v1.2.3
#   ./build.sh --run            Build, then run on port 8080
#   ./build.sh --run -p 9090    Build, then run on host port 9090
#   ./build.sh --push           Build, then push (requires -t with a registry)
#
set -euo pipefail

# ---- Defaults -------------------------------------------------------------
IMAGE="${IMAGE:-lumic}"
TAG="latest"
PORT="8080"
RUN=false
PUSH=false

usage() {
    grep '^#' "$0" | sed 's/^# \{0,1\}//'
    exit "${1:-0}"
}

# ---- Parse args -----------------------------------------------------------
while [[ $# -gt 0 ]]; do
    case "$1" in
        -t|--tag)    TAG="$2"; shift 2 ;;
        -i|--image)  IMAGE="$2"; shift 2 ;;
        -p|--port)   PORT="$2"; shift 2 ;;
        --run)       RUN=true; shift ;;
        --push)      PUSH=true; shift ;;
        -h|--help)   usage 0 ;;
        *) echo "Unknown option: $1" >&2; usage 1 ;;
    esac
done

REF="${IMAGE}:${TAG}"
cd "$(dirname "$0")"

# ---- Build ----------------------------------------------------------------
echo ">> Building ${REF}"
docker build -t "${REF}" .
echo ">> Built ${REF}"

# ---- Push (optional) ------------------------------------------------------
if [[ "${PUSH}" == true ]]; then
    echo ">> Pushing ${REF}"
    docker push "${REF}"
fi

# ---- Run (optional) -------------------------------------------------------
if [[ "${RUN}" == true ]]; then
    echo ">> Running ${REF} on http://localhost:${PORT}"
    exec docker run --rm -p "${PORT}:8080" "${REF}"
fi
