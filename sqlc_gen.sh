#!/usr/bin/env bash
set -euo pipefail

export PATH="$HOME/.local/share/mise/shims:$HOME/.local/bin:/opt/homebrew/bin:$HOME/go/bin:$PATH"

cd "$(dirname "${BASH_SOURCE[0]}")"

sqlc generate
