#!/usr/bin/env bash

load_reviewer_model_config() {
  local selected="${1:-${REVIEWER_MODEL:-nemotron}}"

  MODEL_CONFIG_LLAMA_CPP_IMAGE="${LLAMA_CPP_IMAGE:-ghcr.io/ggml-org/llama.cpp:server-b12627@sha256:c2cf6c72d913b6c89a5f0929f2a866e6161e09e7dc187e0f3b0f21e923e26db3}"

  case "${selected}" in
    nemotron)
      MODEL_CONFIG_REPOSITORY="nvidia/NVIDIA-Nemotron-3-Nano-4B-GGUF"
      MODEL_CONFIG_REVISION="ba223d14e45525f7fae81db77ea8cabeb2fc6c25"
      MODEL_CONFIG_SOURCE_FILENAME="NVIDIA-Nemotron3-Nano-4B-Q4_K_M.gguf"
      MODEL_CONFIG_FILENAME="NVIDIA-Nemotron3-Nano-4B-Q4_K_M.gguf"
      MODEL_CONFIG_SHA256="be5d9a656a51922f24f1f09a759cebb694e1f5d9728bf0ef9f8c972c5a0b5ef2"
      MODEL_CONFIG_TAG="nemotron-3-nano-4b"
      MODEL_CONFIG_NAME="nemotron-3-nano-4b"
      ;;
    lfm25)
      MODEL_CONFIG_REPOSITORY="LiquidAI/LFM2.5-2.6B-GGUF"
      MODEL_CONFIG_REVISION="e7caca5d835a3901a8e0d63e94009429bafafdfc"
      MODEL_CONFIG_SOURCE_FILENAME="LFM2.5-2.6B-Q8_0.gguf"
      MODEL_CONFIG_FILENAME="LFM2.5-2.6B-Q8_0.gguf"
      MODEL_CONFIG_SHA256="1e22128dfa128bdfb684da167e74e072d0a056baa7d06d9f280291e2839b0fc9"
      MODEL_CONFIG_TAG="lfm25-2-6b"
      MODEL_CONFIG_NAME="lfm25-2-6b"
      ;;
    laya)
      MODEL_CONFIG_REPOSITORY="ggml-org/Laya-GGUF"
      MODEL_CONFIG_REVISION="6eea79b293eb47ccda50b87f10ae52c1473e566b"
      MODEL_CONFIG_SOURCE_FILENAME="Laya-Q8_0.gguf"
      MODEL_CONFIG_FILENAME="laya.gguf"
      MODEL_CONFIG_SHA256="ac6a51fd7a7907bc9dd61e85f7e6b989f57a635e2232a8f0345f5c51ca6cb3ea"
      MODEL_CONFIG_TAG="laya"
      MODEL_CONFIG_NAME="laya"
      ;;
    *)
      printf 'REVIEWER_MODEL must be nemotron, lfm25, or laya\n' >&2
      return 1
      ;;
  esac

  if [[ ! "${MODEL_CONFIG_REVISION}" =~ ^[[:xdigit:]]{40}$ ]] ||
    [[ ! "${MODEL_CONFIG_SHA256}" =~ ^[[:xdigit:]]{64}$ ]]; then
    printf 'Invalid immutable metadata for model preset %s\n' "${selected}" >&2
    return 1
  fi

  export MODEL_CONFIG_REPOSITORY MODEL_CONFIG_REVISION
  export MODEL_CONFIG_SOURCE_FILENAME MODEL_CONFIG_FILENAME MODEL_CONFIG_SHA256
  export MODEL_CONFIG_TAG MODEL_CONFIG_NAME MODEL_CONFIG_LLAMA_CPP_IMAGE
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  set -euo pipefail
  load_reviewer_model_config "${1:-${REVIEWER_MODEL:-nemotron}}"
  printf 'REVIEWER_MODEL_REPOSITORY=%s\n' "${MODEL_CONFIG_REPOSITORY}"
  printf 'REVIEWER_MODEL_REVISION=%s\n' "${MODEL_CONFIG_REVISION}"
  printf 'REVIEWER_MODEL_SOURCE_FILENAME=%s\n' "${MODEL_CONFIG_SOURCE_FILENAME}"
  printf 'REVIEWER_MODEL_FILENAME=%s\n' "${MODEL_CONFIG_FILENAME}"
  printf 'REVIEWER_MODEL_SHA256=%s\n' "${MODEL_CONFIG_SHA256}"
  printf 'REVIEWER_MODEL_TAG=%s\n' "${MODEL_CONFIG_TAG}"
  printf 'REVIEWER_MODEL_NAME=%s\n' "${MODEL_CONFIG_NAME}"
  printf 'LLAMA_CPP_IMAGE=%s\n' "${MODEL_CONFIG_LLAMA_CPP_IMAGE}"
fi
