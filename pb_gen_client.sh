#!/usr/bin/env bash
set -euo pipefail

export PATH="$HOME/.local/share/mise/shims:$HOME/.local/bin:/opt/homebrew/bin:$PATH"

cd "$(dirname "${BASH_SOURCE[0]}")"

OUT="moba-client/Assets/Scripts/HotUpdate/Pb"
mkdir -p "$OUT"
# 只清理生成的 .g.cs 保留目录结构 避免反复变动文件夹 meta
find "$OUT" -type f -name '*.g.cs' -delete

protoc \
    --proto_path=proto \
    --csharp_out="$OUT" \
    --csharp_opt=file_extension=.g.cs \
    proto/packet/packet.proto \
    proto/client/req.proto
