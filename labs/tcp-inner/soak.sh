#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export LAB_TLS=1 LAB_ACK=batch
for case in none loss; do
 LAB_SECONDS=60 bash full.sh "repair $case 5"
done
bash full.sh 'repair cut 5' 'repair all 5' 'repair silent 5'
