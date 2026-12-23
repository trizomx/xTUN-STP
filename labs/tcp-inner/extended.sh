#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
bash run.sh 'burst loss 5' 'burst none 5' 'burst loss 5' 'burst cut 5' 'burst all 5' 'burst loss 5'
