---
name: forge-cli-build
description: build and install the forge cli binary for mini-forge
---

# Forge CLI Build

Build, install, and verify the `forge` CLI binary for Mini-Forge.

- **Source location**: `backend/cli` (Go module `github.com/joshydavid/mini-forge/backend`)
- **Binary name**: `forge` (not `mini-forge`)
- **Target environment**: VM-only, `linux/arm64` — do not build a `darwin` binary and do not commit the binary to git.

## Steps

1. From `backend/`, build the binary:

   ```bash
   go build -o forge ./cli
   ```

   If the build fails, run `go vet ./...` and `go build ./...` in `backend/` first and fix the error.

2. Install the binary:

   ```bash
   cp forge ~/go/bin/forge
   ```

3. After building, verify with:

   ```bash
   forge services
   ```

   If `forge` is not found, check `~/go/bin` is in `PATH`.
