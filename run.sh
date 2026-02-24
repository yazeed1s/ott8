#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

TMP_DIR="$SCRIPT_DIR/tmp"
PIPELINE_OUTPUT_FILE="$TMP_DIR/pipeline-run.json"

REGION="us-east-1"
CHANNEL_ROLE_ARN="${MEDIA_LIVE_ROLE_ARN:-${CHANNEL_ROLE_ARN:-}}"

usage() {
  cat <<'EOF'
Usage:
  ./run.sh run --channel-role-arn <arn> [--region <region>]
  ./run.sh run-strict --channel-role-arn <arn> [--region <region>]
  ./run.sh cleanup [--region <region>]
  ./run.sh cleanup-orphans [--region <region>]
  ./run.sh urls
  ./run.sh serve

Notes:
  - This script is the only intended interface.
  - Only two external knobs are supported: --channel-role-arn and --region.
  - run = quick mode (does not wait for input/playback/CDN deploy).
  - run-strict = waits for input signal, playback readiness, and CDN deploy.
EOF
}

require_value() {
  local name="$1"
  local value="$2"
  if [[ -z "$value" ]]; then
    echo "error: missing value for $name" >&2
    exit 1
  fi
}

parse_common_flags() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --region)
        shift
        require_value "--region" "${1:-}"
        REGION="$1"
        ;;
      --region=*)
        REGION="${1#*=}"
        require_value "--region" "$REGION"
        ;;
      --channel-role-arn)
        shift
        require_value "--channel-role-arn" "${1:-}"
        CHANNEL_ROLE_ARN="$1"
        ;;
      --channel-role-arn=*)
        CHANNEL_ROLE_ARN="${1#*=}"
        require_value "--channel-role-arn" "$CHANNEL_ROLE_ARN"
        ;;
      *)
        echo "error: unknown flag '$1'" >&2
        usage
        exit 1
        ;;
    esac
    shift
  done
}

run_pipeline() {
  local strict_mode="$1"
  shift
  parse_common_flags "$@"

  if [[ -z "$CHANNEL_ROLE_ARN" ]]; then
    echo "error: missing --channel-role-arn" >&2
    exit 1
  fi

  mkdir -p "$TMP_DIR"

  echo "Running full pipeline..."
  local cmd=(
    go run ./cmd/provision pipeline run
    --region "$REGION"
    --channel-role-arn "$CHANNEL_ROLE_ARN"
  )

  if [[ "$strict_mode" == "true" ]]; then
    cmd+=(--strict)
  fi

  "${cmd[@]}" | tee "$PIPELINE_OUTPUT_FILE"

  if command -v jq >/dev/null 2>&1; then
    local player_url
    local open_url
    local stamp
    player_url="$(jq -r '.player_url // ""' "$PIPELINE_OUTPUT_FILE")"
    open_url="http://localhost:8000/$player_url"
    stamp="$(date +%s)"
    if [[ "$open_url" == *"?"* ]]; then
      open_url="$open_url&fresh=1&v=$stamp"
    else
      open_url="$open_url?fresh=1&v=$stamp"
    fi

    echo
    echo "Copy-ready values:"
    echo "OBS URL:    $(jq -r '.obs_url // ""' "$PIPELINE_OUTPUT_FILE")"
    echo "Player URL: $player_url"
    echo "CDN URL:    $(jq -r '.cdn_playback_url // ""' "$PIPELINE_OUTPUT_FILE")"
    echo "Open URL:   $open_url"
  else
    echo "Pipeline output saved to: $PIPELINE_OUTPUT_FILE"
  fi
}

cleanup_pipeline() {
  parse_common_flags "$@"

  if [[ ! -f "$PIPELINE_OUTPUT_FILE" ]]; then
    echo "error: missing $PIPELINE_OUTPUT_FILE" >&2
    exit 1
  fi

  echo "Cleaning up pipeline resources..."
  go run ./cmd/provision pipeline cleanup \
    --region "$REGION"
}

cleanup_orphans() {
  parse_common_flags "$@"

  echo "Cleaning up orphan pipeline resources..."
  go run ./cmd/provision pipeline cleanup-orphans \
    --region "$REGION"
}

show_urls() {
  if [[ ! -f "$PIPELINE_OUTPUT_FILE" ]]; then
    echo "error: missing $PIPELINE_OUTPUT_FILE" >&2
    exit 1
  fi

  if ! command -v jq >/dev/null 2>&1; then
    echo "error: jq is required for ./run.sh urls" >&2
    exit 1
  fi

  local obs_url
  local player_url
  local cdn_url
  local open_url
  local stamp

  obs_url="$(jq -r '.obs_url // ""' "$PIPELINE_OUTPUT_FILE")"
  player_url="$(jq -r '.player_url // ""' "$PIPELINE_OUTPUT_FILE")"
  cdn_url="$(jq -r '.cdn_playback_url // ""' "$PIPELINE_OUTPUT_FILE")"
  open_url="http://localhost:8000/$player_url"
  stamp="$(date +%s)"

  if [[ "$open_url" == *"?"* ]]; then
    open_url="$open_url&fresh=1&v=$stamp"
  else
    open_url="$open_url?fresh=1&v=$stamp"
  fi

  echo "OBS URL:    $obs_url"
  echo "Player URL: $player_url"
  echo "CDN URL:    $cdn_url"
  echo "Open URL:   $open_url"
}

serve_web() {
  go run ./cmd/webserver -addr :8000 -dir .
}

if [[ $# -lt 1 ]]; then
  usage
  exit 1
fi

action="$1"
shift

case "$action" in
  run|up)
    run_pipeline false "$@"
    ;;
  run-strict|up-strict)
    run_pipeline true "$@"
    ;;
  cleanup|down|stop)
    cleanup_pipeline "$@"
    ;;
  cleanup-orphans|orphans|nuke)
    cleanup_orphans "$@"
    ;;
  urls)
    show_urls
    ;;
  serve|web)
    serve_web
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    echo "error: unknown action '$action'" >&2
    usage
    exit 1
    ;;
esac
