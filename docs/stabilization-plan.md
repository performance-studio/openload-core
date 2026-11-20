# OpenLoad: Stabilize the Two-Repository Architecture

## Context

OpenLoad now has two active repositories:

- `openload-core`: backend, API contract, deployment, and integration checks.
- `openload-ui-reflex`: the Reflex UI and its HTTP clients.

The repository split is complete. The original `openload` monorepo contains no newer source changes.

The backend has sound package boundaries and useful verification. The UI has a narrow HTTP boundary. The remaining risks are release reproducibility, API drift, deployment security, and missing cross-repository tests.

The goal is a Twelve-Factor deployment without another repository split. Each release must produce immutable images. Each deployment must run those images without compiling source.

## Approach

Work in small phases. Keep each phase mergeable and reversible.

Use GitHub Container Registry (GHCR) for both application images. Keep the OpenAPI contract in `openload-core`. Use a pinned contract revision in the UI. Use a pinned UI revision in the core integration workflow.

Do not create an umbrella repository. Do not split the backend into more repositories. Do not replace Reflex, Fiber, PostgreSQL, or ClickHouse.

## Key changes

### Phase 1: Establish the current baseline

1. Add a short architecture decision record in `openload-core/docs/`.
   - Record the two-repository boundary.
   - Record GHCR as the image registry.
   - Record API compatibility rules.
   - Record the rejected microservice and additional-repository splits.
2. Correct stale contributor instructions.
   - Fix the Compose commands in `openload-ui-reflex/README.md` and `Makefile`.
   - Remove settled debts from `openload-core/docs/ARCHITECTURE.md`.
   - Mark `openload-core/HANDOVER.md` as a historical migration record.
3. Add a root `verify` target to the UI Makefile.
   - Run generated-model checks once they exist.
   - Run Ruff checks, import checks, and pytest.
4. Document the required sibling checkout layout for development.

Exit criteria:

- A new contributor can identify the authoritative repositories.
- Every documented local command references existing files.
- No product behavior changes in this phase.

### Phase 2: Produce immutable release images

#### Backend image

Update `openload-core/deployment/Dockerfile.backend`:

- Download modules without running `go mod tidy` during the image build.
- Build `./cmd/openload` from the locked module files.
- Keep the final image free of Go, Git, and SSH clients.
- Preserve the existing healthcheck dependency and runtime certificates.
- Add image labels for source repository and revision.

Extend `openload-core/.github/workflows/ci.yaml`:

- Build the backend image for every pull request.
- Publish `ghcr.io/performance-studio/openload-core` from `main` and version tags.
- Tag main builds with the full commit hash.
- Tag releases with the semantic version.
- Update `latest` only from `main`.
- Grant only the token permissions required for each job.

#### UI image and Python environment

Update `openload-ui-reflex`:

- Select Python 3.14 for local development, CI, and containers.
- Add `.python-version` and update Actions and contributor documentation.
- Move direct runtime requirements into `requirements.in`.
- Generate a fully locked `requirements.txt` with hashes.
- Generate a fully locked development requirements file.
- Pin the model generation tool with the other development tools.
- Make the Reflex log level configurable through `REFLEX_LOGLEVEL`.
- Use `info` as the production default.
- Preserve `exec` behavior for container signal handling.
- Build the image for every pull request.
- Publish `ghcr.io/performance-studio/openload-ui-reflex` from `main` and version tags.

Use `pip-tools` for reproducible requirements generation. Document the regeneration command in the Makefile.

Exit criteria:

- Both image builds pass from clean checkouts.
- Main builds publish immutable commit tags.
- Release tags publish matching semantic version tags.
- The backend final image contains no source build toolchain.
- The UI container starts without downloading Python packages or JavaScript tools.

### Phase 2A: Upgrade Reflex and Fiber with regression coverage

Upgrade `openload-ui-reflex` to Reflex 0.11.0:

- Read the [Reflex 0.11 migration notes](https://reflex.dev/docs/changelog/upgrading/upgrading-to-0-11/) before changing application code.
- Set `reflex==0.11.0` in `requirements.in`.
- Regenerate all runtime and development locks with Python 3.14.
- Update application code for renamed or changed Reflex APIs.
- Run unit tests, import checks, Ruff, and the full Docker compilation.
- Add regression tests for affected page states, API clients, and component construction.
- Add an import test that covers every registered page and state package.

Upgrade `openload-core` to Fiber v3.7.0:

- Read the [Fiber v3.7.0 release notes](https://github.com/gofiber/fiber/releases/tag/v3.7.0) and compatible middleware versions.
- Update `github.com/gofiber/fiber/v3` and required transitive dependencies.
- Keep Fiber contrib middleware on compatible releases.
- Run the complete backend verification and image build.
- Add regression tests for affected routing, middleware, shutdown, and error responses.

Exit criteria:

- Reflex 0.11.0 and Fiber v3.7.0 appear in the resolved dependencies.
- All existing and new regression tests pass.
- The UI image compiles and starts with Reflex 0.11.0.
- The backend image builds and starts with Fiber v3.7.0.
- Public routes and UI component registration remain unchanged unless release notes require a migration.

### Phase 3: Consume release images in Compose and Kubernetes

#### Compose

Change `openload-core/docker-compose.yaml`:

- Use `OPENLOAD_BACKEND_IMAGE` and `OPENLOAD_UI_IMAGE`.
- Use `OPENLOAD_RELEASE_TAG` for both images.
- Remove source build definitions from the base release stack.
- Keep `BACKEND_URL` and all backing service configuration environment-based.

Add `docker-compose.dev.yaml`:

- Restore local source builds for both applications.
- Default `UI_CONTEXT` to `../openload-ui-reflex`.
- Preserve support for another UI build context.

Update `docker-compose.prod.yaml` and `deployment/fleet.yaml`:

- Require an explicit release tag for production use.
- Make workers use the same backend image and tag as the master.
- Remove duplicate backend build definitions.

Update `.env.example` and the README with release and development commands.

#### Kubernetes

Update `deployment/kubectl-deploy.yaml` and `deployment/kubectl-fleet.yaml`:

- Replace Go and Python build images with the published application images.
- Pin backend, worker, and UI containers to the same reviewed release pair.
- Remove clone, build, package installation, and download commands.
- Remove Git SSH keys, build caches, and TLS bypass settings.
- Remove `GOSUMDB=off`, `GOINSECURE`, and insecure package registry flags.
- Add `imagePullSecrets` for private GHCR packages.
- Reference an externally created registry pull secret.
- Preserve resource limits, probes, fleet settings, and performance tuning.

Document registry secret creation without storing credentials in Git.

Exit criteria:

- The base Compose stack runs without a UI source checkout.
- The development override still builds both sibling checkouts.
- Pods start without Git, source downloads, or compilation.
- Backend and worker images always have the same tag.
- No deployment manifest disables TLS verification.

### Phase 4: Complete and enforce the API contract

Work resource by resource in `adapters/http/openapi/spec/openapi.yaml`:

1. Define reusable schemas for identifiers, timestamps, pagination, errors, and execution plans.
2. Type every success response.
3. Type every request body.
4. Type every documented error response.
5. Document empty responses where an operation returns no body.
6. Keep explicit unions for the current project and service list responses.
7. Record their normalization as a future versioned API change.

Strengthen backend contract checks:

- Parse the specification as OpenAPI instead of using only line matching.
- Keep the existing method-and-path drift check.
- Reject undocumented generic success bodies unless explicitly exempted.
- Validate representative handler responses against their operation schemas.
- Add test fixtures for create, list, detail, progress, history, and error responses.
- Add `kin-openapi` as a direct test dependency for request and response validation.

Preserve existing behavior during schema completion. Schema corrections must follow actual handler output.

Exit criteria:

- All 51 documented operations have typed success responses or documented empty responses.
- All request bodies and common errors have schemas.
- Representative real handler responses pass schema validation.
- The contract check fails for missing routes, bodies, or invalid specifications.

### Phase 5: Generate UI transport models

Add `datamodel-code-generator` as a pinned UI development tool.

Create a generation command that:

- Reads the pinned `openload-core` OpenAPI file.
- Generates Pydantic v2 models into `openload/core/api/generated/`.
- Records the source contract revision in a generated metadata file.
- Uses stable formatting and deterministic output.

Add a UI root file named `OPENLOAD_CORE_REF`:

- Store the exact core commit hash used for generation.
- Allow local generation from `../openload-core`.
- Allow CI generation from the pinned core checkout.

Refactor UI HTTP clients incrementally:

- Use generated models for backend request and response transport.
- Keep UI-only state and presentation models outside the generated package.
- Preserve UI-only fields such as client error messages through adapters.
- Remove hand-written backend DTO mirrors after their callers migrate.
- Do not edit generated files manually.

Add a CI drift gate:

- Check out `openload-core` at `OPENLOAD_CORE_REF`.
- Regenerate the models.
- Fail when generated files differ.
- Run the full UI verification suite.

Exit criteria:

- Backend transport models have one generated source.
- Generated files are reproducible.
- UI-only models remain separate.
- UI tests cover generated response parsing and existing error behavior.

### Phase 6: Add cross-repository integration checks

Add integration checks under `openload-core/integration/` and a `make integration` target.

The integration scenario must:

1. Start the selected backend and UI images with PostgreSQL and ClickHouse.
2. Wait for backend and UI readiness.
3. Create a project and service through the public API.
4. Start a small HTTP load run against a local controlled target.
5. Poll progress until the run reaches a terminal state.
6. Verify run details, history, and request statistics.
7. Verify that the UI serves its application and can reach the backend.
8. Print container logs when any step fails.
9. Remove test containers and volumes during cleanup.

Add an integration workflow in `openload-core`:

- Check out the UI at a pinned revision stored in `OPENLOAD_UI_REFLEX_REF`.
- Build or pull the exact image pair under test.
- Run the integration scenario for release candidates and coordinated changes.
- Run a scheduled compatibility check for current `main` revisions.

Use a read-only GitHub App for cross-repository checkouts. Store only its credentials in Actions secrets.

Document the coordinated change order:

1. Make a backward-compatible backend and contract change.
2. Merge and publish the backend revision.
3. Update `OPENLOAD_CORE_REF` and generated UI models.
4. Merge and publish the UI revision.
5. Update the core integration pin and deployment release pair.
6. Run the complete integration scenario before release.

Breaking changes require a new API version or an explicit migration window.

Exit criteria:

- CI tests real HTTP communication between the selected images.
- A backend response change without a UI update fails compatibility checks.
- A failed integration run provides useful logs.
- The release pair is reproducible from committed revision pins.

### Phase 7: Add authentication and configuration hardening

#### Fleet authentication

Add `OPENLOAD_FLEET_TOKEN` to backend configuration.

- Require it when fleet coordination is enabled.
- Send it as a bearer token from master to worker and worker to master.
- Validate it with constant-time comparison.
- Keep the fleet listener on its private port.
- Return unauthorized responses for missing or invalid tokens.
- Add master and worker handler and transport tests.
- Read the token from deployment secrets in Compose and Kubernetes.

#### Public API authentication

Add `OPENLOAD_API_TOKEN` and `BACKEND_API_TOKEN`.

- Protect `/api/v1` when `OPENLOAD_API_TOKEN` is configured.
- Keep `/health` unauthenticated for probes.
- Add the bearer token to the shared UI HTTP client.
- Protect or disable Swagger and the monitor when authentication is enabled.
- Require API authentication in the production deployment example.
- Document that an empty token preserves isolated local development behavior.

#### CORS and configuration

Add `OPENLOAD_CORS_ORIGINS`:

- Accept an explicit comma-separated origin list.
- Default local development to the local UI origin.
- Replace the wildcard CORS configuration.
- Test allowed and rejected origins.

Validate critical configuration during startup:

- Reject incomplete Simple Storage Service (S3) configuration when archival is requested.
- Reject missing fleet authentication when fleet mode is enabled.
- Reject invalid listener addresses and malformed backing service URLs.
- Keep documented clamping for noncritical performance tuning.
- Centralize remaining server feature flags in `platform/config`.

Exit criteria:

- Unauthorized fleet and public API requests fail.
- Authorized master, worker, and UI requests pass.
- Production examples contain no committed usable secrets.
- CORS permits only configured origins.
- Invalid critical configuration stops startup with a clear error.

### Phase 8: Separate migrations from serving

Add an explicit `migrate` command to the existing backend binary.

- Run PostgreSQL, ClickHouse, and API metrics migrations from that command.
- Keep migration implementation ownership unchanged.
- Remove automatic migrations from normal server startup.
- Add a one-shot Compose migration service.
- Make the backend depend on successful migration completion.
- Add a Kubernetes migration Job using the same release image.
- Document the required Job completion before backend rollout.
- Update local development instructions to run migrations explicitly.

Add a release runbook section for database changes:

- Require a backup before deployment.
- Prefer backward-compatible expand-and-contract migrations.
- Document application rollback and database restore separately.
- Do not claim automatic database rollback support.

Exit criteria:

- Server startup does not alter the schema.
- Compose and Kubernetes use the same migration command.
- A fresh environment initializes successfully.
- An existing environment upgrades without duplicate migration execution.

### Phase 9: Final release and monorepo retirement

1. Run all backend, UI, image, contract, security, and integration checks.
2. Create matching backend and UI release tags.
3. Record the compatible image pair in the deployment documentation.
4. Deploy the pair through the documented release process.
5. Verify health, UI access, authentication, a small load run, and worker coordination.
6. Add a migration notice to the original monorepo README.
7. Point readers to both active repositories and the release runbook.
8. Archive the original repository after the successful final verification.
9. Keep all original history. Delete no repository and rewrite no history.

Rollback:

- Redeploy the previous compatible image pair.
- Restore the database backup only when the migration requires it.
- Keep both image versions available in GHCR.
- Unarchive the original repository only for historical reference, not parallel development.

## Verification

Run checks after every phase. Run the complete gate before release.

### Backend

```sh
make verify
docker build -f deployment/Dockerfile.backend -t openload-core:verify .
docker compose config --quiet
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml config --quiet
docker compose -f docker-compose.yaml -f docker-compose.prod.yaml config --quiet
make integration
```

### UI

```sh
make verify
make check-generated
docker build -t openload-ui-reflex:verify .
```

### Kubernetes

```sh
kubectl apply --dry-run=client -f deployment/kubectl-deploy.yaml
kubectl apply --dry-run=client -f deployment/kubectl-fleet.yaml
```

Inspect the rendered manifests for image tags, secrets, probes, and removed startup build commands.

### Final acceptance criteria

- Both repositories publish immutable images.
- Every runtime uses a reviewed image pair.
- No pod clones source or disables TLS verification.
- Backend and UI use the same release process.
- Python versions and locked dependencies match across environments.
- The OpenAPI specification describes the real API bodies.
- Generated UI transport models cannot drift silently.
- Real cross-repository integration checks pass.
- Fleet and public API authentication tests pass.
- CORS and critical configuration checks pass.
- Migrations run separately from serving.
- The original monorepo has one clear historical role.

## Assumptions

- GitHub remains the source control and CI platform.
- GHCR is available to the `performance-studio` organization.
- GitHub Actions can publish packages with scoped credentials.
- Private images use a Kubernetes registry pull secret.
- A read-only GitHub App can access both repositories for integration checkout.
- The required GitHub App and registry secrets will be configured outside Git.
- Python 3.14 is the standard UI runtime.
- The OpenAPI contract remains in `openload-core`.
- The two current repositories remain the complete source boundary.
- Production rollout uses the existing target environment and its normal secret process.
- No production deployment or remote archival will occur before its release checks pass.

## Status on 2026-11-20

Both repositories have the branch `feat/immutable-release-pipeline` on GitHub. The branches are not merged.

Done in code:

- Phases 1 through 8 are implemented. Each commit passes `./scripts/verify.sh` (core) or `make verify` (UI).
- `make integration` passes. A distributed run completed with 2 shards after the deadline grace fix.
- The OpenAPI contract documents a 401 response for every protected operation, and the contract check enforces it.
- In the UI, phases 2 and 2A share one commit, because the hash locks cannot be split.

Remaining steps, in order:

1. Create a GitHub App in `performance-studio` with `Contents: Read-only`. Install it only on both repositories.
2. Add `OPENLOAD_CROSS_REPO_APP_ID` and `OPENLOAD_CROSS_REPO_APP_PRIVATE_KEY` to both repositories.
3. Make sure Actions workflows can get `packages: write`, and allow private packages.
4. Open the core pull request. Merge it after CI passes.
5. In the UI, set `OPENLOAD_CORE_REF` to the merged core commit, run `make generate`, and open the UI pull request.
6. After the UI merge, set `OPENLOAD_UI_REFLEX_REF` in core to the merged UI commit.
7. Tag `v0.1.0` in both repositories. Create the `ghcr-pull` pull secret and a read-packages token.
8. Deploy through `docs/release.md`. Cluster access failed earlier with an OIDC `EOF` error, so fix access first.
9. Add the migration notice to the original `openload` monorepo and archive it (phase 9).

Steps 4, 7, 8 and 9 are hard to reverse. Get explicit approval before each one.
