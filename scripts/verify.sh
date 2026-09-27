#!/bin/sh
# The gate, for Linux and macOS.
#
# The rules live in Go (tools/checks), so Linux, macOS and Windows run the same
# implementation instead of three copies that drift apart. This script exists
# only so that "verify" is one obvious command on every platform; its Windows
# twin is scripts/verify.ps1 and it does exactly the same thing.
#
#   ./scripts/verify.sh            build, vet, test, then the architecture checks
#   ./scripts/verify.sh contract   just the API contract check
#
# Runnable from anywhere in the checkout.
set -eu

if ! command -v go >/dev/null 2>&1; then
	echo "verify: go is not on PATH - see AGENTS.md for the toolchain requirement" >&2
	exit 127
fi

cd "$(dirname "$0")/.."
exec go run ./tools/checks "$@"
