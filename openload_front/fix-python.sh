#!/bin/bash
# Python code quality fixer using Ruff
# Usage: ./fix-python.sh [--check]
#   (no args): Fix all Python issues automatically
#   --check:   Only check issues without fixing

set -e

echo "🔍 Analyzing Python code with Ruff..."

if [ "$1" = "--check" ]; then
    echo "📋 Check mode (no changes will be made)"
    ruff check openload/ --config ruff.toml
    echo "✅ No issues found!"
else
    echo "🔧 Fix mode (auto-fixing issues)"
    ruff check openload/ --config ruff.toml --fix --show-fixes
    ruff format openload/ --config ruff.toml
    echo "✅ Python code fixed!"
fi
