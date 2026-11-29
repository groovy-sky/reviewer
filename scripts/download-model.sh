#!/usr/bin/env bash
set -euo pipefail

model="${REVIEWER_MODEL:-nemotron}"
model_dir="${REVIEWER_MODEL_DIR:-models}"
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

# shellcheck source=./model-config.sh
source "${script_dir}/model-config.sh"
load_reviewer_model_config "${model}"

model_repo="${REVIEWER_MODEL_REPOSITORY:-${MODEL_CONFIG_REPOSITORY}}"
revision="${REVIEWER_MODEL_REVISION:-${MODEL_CONFIG_REVISION}}"
source_file="${REVIEWER_MODEL_SOURCE_FILENAME:-${REVIEWER_MODEL_FILENAME:-${MODEL_CONFIG_SOURCE_FILENAME}}}"
model_file="${REVIEWER_MODEL_FILENAME:-${MODEL_CONFIG_FILENAME}}"
model_sha256="${REVIEWER_MODEL_SHA256:-${MODEL_CONFIG_SHA256}}"
target="${model_dir}/${model_file}"
partial="${target}.part"

mkdir -p "${model_dir}"

file_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    printf 'No sha256 tool is available; unable to verify %s\n' "$1" >&2
    return 1
  fi
}

verify_model() {
  local actual_sha256
  actual_sha256="$(file_sha256 "${target}")"
  if [[ "${actual_sha256}" == "${model_sha256}" ]]; then
    return 0
  fi
  printf 'Checksum mismatch for %s\nExpected: %s\nActual:   %s\n' \
    "${target}" "${model_sha256}" "${actual_sha256}" >&2
  return 1
}

if [[ -n "${model_sha256}" && ! "${model_sha256}" =~ ^[[:xdigit:]]{64}$ ]]; then
  printf 'Invalid SHA-256 checksum: %s\n' "${model_sha256}" >&2
  exit 1
fi

if [[ -f "${target}" && -n "${model_sha256}" ]] && ! verify_model; then
  printf 'Removing invalid cached model and downloading it again.\n' >&2
  rm -f "${target}"
fi

if [[ ! -f "${target}" ]]; then
  url="${REVIEWER_MODEL_URL:-https://huggingface.co/${model_repo}/resolve/${revision}/${source_file}?download=true}"
  printf 'Downloading %s from %s at %s...\n' "${source_file}" "${model_repo}" "${revision}"
  curl_args=(
    --fail
    --location
    --retry 3
    --retry-all-errors
    --continue-at -
    --output "${partial}"
  )
  if [[ -n "${HF_TOKEN:-}" ]]; then
    curl_args+=(--header "Authorization: Bearer ${HF_TOKEN}")
  fi
  curl "${curl_args[@]}" "${url}"
  mv "${partial}" "${target}"
fi

if [[ -n "${model_sha256}" ]] && ! verify_model; then
    rm -f "${target}"
    exit 1
fi

printf 'Model ready: %s\n' "${target}"
