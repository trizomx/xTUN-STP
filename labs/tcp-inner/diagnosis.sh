#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
args=()
for sequence in 'tuned repair hold' 'hold tuned repair' 'repair hold tuned'; do
  for mode in $sequence; do
    args+=("$mode loss 5" "$mode none 5")
  done
done
bash run.sh "${args[@]}"
