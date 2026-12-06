#!/bin/bash
set -e
cd "$(dirname "$0")/.."
go build -o forge ./cli
cp forge ~/go/bin/forge
echo "🪓 forge rebuilt and installed"