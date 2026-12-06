#!/usr/bin/env bash
set -euo pipefail
BIN="${1:-./h0-md}"
python3 -B "$(dirname "$0")/test-md.py" "$BIN"
