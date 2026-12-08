#!/bin/bash

# Round-trip test of kem-helper: genkeys -> encpsk -> decpsk; both secrets must be equal.
# Usage: ./test.sh <kem_algorithm_name> <path-to-kem-helper> [<path-to-server-kem-helper>]
#   <path-to-server-kem-helper> - optional binary used for 'encpsk' (e.g. another liboqs version)

# Examples:
# ./test.sh ML-KEM-1024 ../../../macOS/_deps/arm64/kem-helper/kem-helper-bin/kem-helper
# ./test.sh Classic-McEliece-348864 ../../../macOS/_deps/arm64/kem-helper/kem-helper-bin/kem-helper ../../../macOS/_deps/arm64/kem-helper/kem-helper-bin/kem-helper_svr

set -e

if [ $# -lt 2 ] || [ $# -gt 3 ]; then
    echo "Usage: $0 <kem_algorithm_name> <path-to-kem-helper> [<path-to-server-kem-helper>]"
    exit 1
fi
_ALG="$1"
_BIN="$2"
_SERVER_BIN="${3:-$_BIN}"

# Print value of JSON field '$1' from stdin (kem-helper prints one '"name":"value"' per line)
get_field() { grep "^\"$1\":" | cut -d '"' -f 4; }
# Save command output '$2' to file '$1' in the '_tmp' subfolder (next to this script) for later review
_OUT_DIR="$(dirname "$0")/_tmp"
mkdir -p "$_OUT_DIR"
save() { echo "$2" > "$_OUT_DIR/$1"; echo "Created: $_OUT_DIR/$1"; }

# genkeys
_KEYS="$("$_BIN" genkeys "$_ALG")"
save genkeys.txt "$_KEYS"
_PUB="$(get_field pub <<< "$_KEYS")"
_PRIV="$(get_field priv <<< "$_KEYS")"

# encpsk
_ENC="$(printf '{"pub":"%s"}' "$_PUB" | "$_SERVER_BIN" encpsk "$_ALG")"
save encpsk.txt "$_ENC"
_CIPHER="$(get_field cipher <<< "$_ENC")"
_ENC_SECRET="$(get_field secret <<< "$_ENC")"

# decpsk
_DEC="$(printf '{"cipher":"%s","priv":"%s"}' "$_CIPHER" "$_PRIV" | "$_BIN" decpsk "$_ALG")"
save decpsk.txt "$_DEC"
_DEC_SECRET="$(get_field secret <<< "$_DEC")"

echo "encpsk secret: $_ENC_SECRET"
echo "decpsk secret: $_DEC_SECRET"

if [ -n "$_ENC_SECRET" ] && [ "$_ENC_SECRET" == "$_DEC_SECRET" ]; then
    echo "OK (equal)"
else
    echo "FAILED (not equal)"
    exit 1
fi
