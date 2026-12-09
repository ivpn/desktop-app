#!/bin/sh

# Builds 'ivpn-update-verify' for macOS.
# The target architecture is taken from ARCH_TARGET ('arm64' or 'x86_64'; default: the host architecture).

SCRIPT_DIR="$( cd "$(dirname "$0")" >/dev/null 2>&1 ; pwd -P )"

_HOST_ARCH="$(uname -m)"
ARCH_TARGET="${ARCH_TARGET:-$_HOST_ARCH}"
case "$ARCH_TARGET" in
  arm64)  _GOARCH="arm64" ;;
  x86_64) _GOARCH="amd64" ;;
  *)
    echo "ERROR: Unsupported ARCH_TARGET='$ARCH_TARGET'. Use 'arm64' or 'x86_64'."
    exit 1
    ;;
esac

OUT_FILE="$SCRIPT_DIR/_out_bin/${ARCH_TARGET}/ivpn-update-verify"

echo "======================================================"
echo "========== Compiling ivpn-update-verify =============="
echo "======================================================"
echo "    ARCH_TARGET: ${ARCH_TARGET}"

set -e

cd "$SCRIPT_DIR/../.."

# CGO_ENABLED=0: the tool needs no native code, and both architectures are
# built the same way regardless of the host.
GOOS=darwin GOARCH=${_GOARCH} CGO_ENABLED=0 go build -o "$OUT_FILE" -trimpath -ldflags "-s -w"

echo "Compiled binary: '$OUT_FILE'"
