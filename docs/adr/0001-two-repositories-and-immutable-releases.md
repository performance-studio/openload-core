# ADR 0001: Two repositories and immutable releases

- Status: accepted
- Date: 2026-11-19

## Context

OpenLoad began as a monorepo. The backend and Reflex UI now have independent repositories and histories. The backend already has enforced package boundaries. The UI communicates with the backend only through its HTTP API.

The current deployments still compile source at container startup. The UI also maintains backend transport models manually. These practices prevent reproducible releases and allow contract drift.

## Decision

Keep exactly two source repositories:

- `openload-core` owns the backend, OpenAPI contract, deployment, and integration checks.
- `openload-ui-reflex` owns the UI, UI state, and generated HTTP transport models.

Publish both application images to GitHub Container Registry (GHCR). Tag images with immutable commit hashes and semantic release versions. Deployments must run published images without downloading source or compiling applications.

Keep the OpenAPI contract in `openload-core`. Pin the contract revision used by the UI. Generate UI transport models from that revision. Test each compatible backend and UI image pair before deployment.

Require backward-compatible API changes within `/api/v1`. Use a new API version or an explicit migration window for breaking changes.

## Consequences

- Compose release mode no longer requires a UI source checkout.
- A Compose development override builds sibling source checkouts.
- Kubernetes pods contain no source build tools or repository credentials.
- Coordinated changes require updates to contract and integration revision pins.
- CI must test real HTTP communication between the selected images.

## Rejected alternatives

Do not split backend packages into more repositories. The current worker fleet already provides the required runtime boundary. More repositories would increase release coordination without improving isolation.

Do not create an umbrella repository. Committed revision pins and release documentation provide enough coordination for two repositories.

Do not create a separate contract repository. The backend owns and enforces the contract.

Do not replace Reflex, Fiber, PostgreSQL, or ClickHouse as part of this work.
