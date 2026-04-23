# Ruff Python Code Quality Setup

This project uses **Ruff**, a fast Python linter and formatter, to maintain code quality and consistency.

## What is Ruff?

Ruff is a fast, all-in-one Python linter and formatter written in Rust. It combines multiple tools (like Pyflakes, isort, pyupgrade) into a single, extremely fast tool.

- **Fast**: ~100x faster than traditional Python linters
- **Comprehensive**: Checks for ~500+ different rule types
- **Auto-fix**: Automatically fixes most issues
- **Zero config**: Works out-of-the-box, but customizable via `ruff.toml`

## Installation

### Option 1: Using requirements-dev.txt (Recommended)

```bash
cd openload_front
pip install -r requirements-dev.txt
```

### Option 2: Install Ruff standalone

```bash
pip install ruff>=0.4.0
```

## Usage

### Check Python code for issues (no changes)

**Windows**:
```bash
fix-python.bat --check
```

**macOS/Linux**:
```bash
./fix-python.sh --check
```

**Direct Ruff command**:
```bash
ruff check openload/ --config ruff.toml
```

### Automatically fix Python issues

**Windows**:
```bash
fix-python.bat
```

**macOS/Linux**:
```bash
./fix-python.sh
```

**Direct Ruff command**:
```bash
ruff check openload/ --config ruff.toml --fix
ruff format openload/ --config ruff.toml
```

## What Ruff Checks

The `ruff.toml` configuration enables the following rule sets:

| Code | Category | Purpose |
|------|----------|---------|
| E, W | pycodestyle | Style and formatting issues |
| F | Pyflakes | Undefined names, unused imports |
| I | isort | Import ordering and grouping |
| N | pep8-naming | Naming convention violations |
| UP | pyupgrade | Outdated Python syntax patterns |
| B | flake8-bugbear | Common bugs and pitfalls |
| C4 | flake8-comprehensions | Simplify list/dict comprehensions |
| SIM | flake8-simplify | Code simplification suggestions |
| RUF | Ruff-specific | Additional rules by Ruff authors |

## Configuration

The `ruff.toml` file defines:

- **Line length**: 120 characters (allows modern monitors)
- **Quote style**: Double quotes (consistent with Python convention)
- **Excluded files**: `.venv`, `__pycache__`, `.web`, `.states`
- **Ignored rules**: 
  - `E501`: Line too long (handled by formatter)
  - `SIM108`: Ternary operator (conflicts with Reflex's `rx.cond`)
  - `B008`, `B006`: Mutable defaults (common in Reflex/Pydantic)

## Pre-commit Integration (Optional)

To automatically run Ruff checks before each commit:

### Setup

```bash
pip install pre-commit
pre-commit install
```

### Run manually on all files

```bash
pre-commit run --all-files
```

### Disable for a commit (if needed)

```bash
git commit --no-verify
```

## Common Issues & Solutions

**Issue**: "E501: Line too long"
- **Solution**: Run `ruff format` to auto-wrap, or increase business logic clarity

**Issue**: "F401: Unused import"
- **Solution**: Remove unused imports (or add to `__all__` for public APIs)

**Issue**: "N806: Variable name should be lowercase"
- **Solution**: Rename variable to follow Python naming conventions

**Issue**: Ruff wants to change something but you disagree
- **Solution**: Add a `# noqa: RULE_CODE` comment to ignore that specific rule on that line

Example:
```python
def my_var():  # noqa: N802
    """Name convention intentionally different for compatibility."""
    pass
```

## Integration with IDEs

### VS Code

Add to `.vscode/settings.json`:

```json
{
  "[python]": {
    "editor.defaultFormatter": "charliermarsh.ruff",
    "editor.formatOnSave": true,
    "editor.codeActionsOnSave": {
      "source.fixAll": "explicit"
    }
  }
}
```

Install the **Ruff** extension by Astral.

### PyCharm

1. Install Ruff plugin: Settings → Plugins → Search "Ruff" → Install
2. Enable: Settings → Tools → Ruff → Check box "Run ruff on file save"

## For AI-Assisted Development

When working with Claude or other AI code generators:

1. **After AI generates code**: Run `fix-python.bat` (or `.sh`) to automatically fix style issues
2. **Before committing**: Run `ruff check --all-files --fix` to ensure consistency
3. **In pre-commit hooks**: Ruff will catch issues automatically

## Resources

- [Ruff Documentation](https://docs.astral.sh/ruff/)
- [Rules Reference](https://docs.astral.sh/ruff/rules/)
- [Configuration Guide](https://docs.astral.sh/ruff/configuration/)
