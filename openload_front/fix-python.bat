@echo off
REM Python code quality fixer using Ruff
REM Usage: fix-python.bat [--check]
REM   (no args): Fix all Python issues automatically
REM   --check:   Only check issues without fixing

echo.
echo Analyzing Python code with Ruff...
echo.

if "%1"=="--check" (
    echo Check mode (no changes will be made)
    ruff check openload\ --config ruff.toml
    echo.
    echo OK - No issues found!
) else (
    echo Fix mode (auto-fixing issues)
    ruff check openload\ --config ruff.toml --fix --show-fixes
    ruff format openload\ --config ruff.toml
    echo.
    echo OK - Python code fixed!
)
