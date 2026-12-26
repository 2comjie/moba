#!/usr/bin/env bash
set -euo pipefail

export PATH="$HOME/.local/share/mise/shims:$HOME/.local/bin:/opt/homebrew/bin:$PATH"

cd "$(dirname "${BASH_SOURCE[0]}")"

rm -rf moba-server/pb
mkdir -p moba-server/pb

find proto -type f -name '*.proto' -print0 | xargs -0 protoc \
    --proto_path=proto \
    --go_out=moba-server/pb \
    --go_opt=paths=source_relative \
    --go-grpc_out=moba-server/pb \
    --go-grpc_opt=paths=source_relative
