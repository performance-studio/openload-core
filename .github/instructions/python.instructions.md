---
description: "Use when writing, editing, or reviewing Python code in openload_front/. Covers Reflex state patterns, API client conventions, Pydantic model usage, component structure, and common pitfalls."
applyTo: "openload_front/**/*.py"
---

# Python / Reflex Conventions — openload-frontend

## Project Layout

```
core/api/        ← BaseAPIClient subclasses (one per domain)
core/services/   ← thin wrappers that call API clients
core/protocols/  ← ProtocolPlugin ABC subclasses for each load-test protocol
shared/models/   ← Pydantic v2 BaseModel classes for all API types
shared/constants/← class-based constant namespaces (FilterValue, Protocol, …)
shared/components/← reusable rx.Component factory functions
states/          ← one rx.State subclass per feature
pages/           ← @rx.page routing, one sub-dir per route
```

## State Classes (`states/`)

One `rx.State` subclass per feature. State vars are typed class attributes:

```python
class AnalyticsState(rx.State):
    runs: list[dict] = []           # display-only list — dict is fine
    is_loading: bool = False
    current_page: int = 1
```

States may inherit from other states to compose shared fields:
```python
class LoadTestState(GrpcRouteState):  # inherits all GrpcRouteState vars
    ...
```

**`rx.Base` for editable nested lists.** Any `list` state var whose items are
iterated with `rx.foreach` AND mutated individually **must** use a `rx.Base`
subclass — plain `dict` raises `UntypedVarError`:

```python
# ✗ breaks nested foreach with mutation
routes: list[dict] = []

# ✓ correct
class HTTPRouteConfig(rx.Base):
    method: str = "GET"
    path: str = ""

routes: list[HTTPRouteConfig] = []
```

`list[dict]` is fine for display-only iteration (no per-item editing/mutation).

**Mutable defaults** (`list`, `dict`) are allowed in state vars — ruff rule `RUF012` is suppressed.

**Event handlers** are plain methods (no `async`). Convention: internal helpers prefixed with `_` are synchronous, not decorated.

## API Clients (`core/api/`)

Subclass `BaseAPIClient`. Each subclass gets its own `_client` and `_base_url` class vars (ClassVar shadowing — intentional):

```python
class ProjectAPIClient(BaseAPIClient):
    @classmethod
    def list_projects(cls) -> list[ProjectEntity]:
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/projects")
            response.raise_for_status()
            return [ProjectEntity.model_validate(p) for p in response.json()]
        except httpx.HTTPError:
            return []
```

- Always catch `httpx.HTTPError`; return an empty model / empty list on failure — never propagate HTTP exceptions to state.
- Base URL: `BACKEND_URL` env var (default `http://openload-backend:8182`).
- Pool limits: 40 max connections / 20 keepalive per client — **do not** create ad-hoc `httpx.Client` instances.

## Pydantic Models (`shared/models/`)

Use Pydantic v2 `BaseModel`. Always set `model_config = ConfigDict(extra="ignore")` on response models so unknown backend fields don't break parsing. Use `model_validate()` to deserialise:

```python
class RunEntity(BaseModel):
    run_id: str
    status: str = ""
    model_config = ConfigDict(extra="ignore")

    @field_validator("status", mode="before")
    @classmethod
    def normalise_status(cls, v: object) -> str:
        return (str(v) if v is not None else "").lower()
```

Provide default values for all optional fields so partial API responses never crash.

## Constants (`shared/constants/`)

Use class-based namespaces, not module-level variables:

```python
class Protocol:
    HTTP = "http"
    GRPC = "grpc"
    WEBSOCKET = "websocket"
```

Import from `shared/constants/` — never hard-code string literals for protocol names, status values, or filter options.

## Components (`shared/components/` and `pages/`)

- Helper component factories: `snake_case` functions returning `rx.Component`.
- Major reusable components: `PascalCase` (e.g., `Sidebar()`, `base_page()`).
- Always wrap page content with `base_page(...)` to get the sidebar + layout.
- Page functions decorated with `@rx.page(route=..., title=...)`.

```python
@rx.page(route="/projects", title="Projects — OpenLoad")
def projects_page() -> rx.Component:
    return base_page(
        rx.vstack(...)
    )
```

## Reflex UI Patterns

**Conditionals** — use `rx.cond`, not Python ternary (ruff `SIM108` is suppressed project-wide):
```python
# ✓
rx.cond(SidebarState.sidebar_open, rx.icon("panel-left-close"), rx.icon("menu"))
# ✗ (suppressed but unidiomatic)
rx.icon("panel-left-close") if SidebarState.sidebar_open else rx.icon("menu")
```

**Icon names** — Lucide convention, underscores only:
```python
rx.icon("message_circle_check")   # ✓
rx.icon("check-circle")           # ✗
```

**Callout** — always named params:
```python
rx.callout(text="Error occurred", icon="alert_circle", color_scheme="red")
```

**State var access in components** — use dict key access on `rx.Var[dict]` items from foreach:
```python
def _project_card(project: rx.Var) -> rx.Component:
    return rx.text(project["name"])
```

## Linting (Ruff)

Line length: 120. Suppressions in effect:
- `SIM108` — ternary; use `rx.cond` instead
- `N802`, `N818` — Reflex event handler naming exceptions
- `RUF012` — mutable class-var defaults in state classes
- `B008`, `B006` — function call defaults
- `E501` — long lines

Run: `ruff check .` from `openload_front/`.
