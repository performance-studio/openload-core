# Release and deployment

## Secrets

Create database and authentication secrets with external values. Do not commit their contents.

```sh
kubectl create secret generic openload-secrets \
  --from-literal=POSTGRES_PASSWORD='<postgres-password>' \
  --from-literal=CLICKHOUSE_PASSWORD='<clickhouse-password>' \
  --from-literal=DATABASE_URL='<postgres-connection-url>' \
  --from-literal=CLICKHOUSE_URL='<clickhouse-connection-url>'

kubectl create secret generic openload-auth \
  --from-literal=api-token='<shared-backend-and-ui-token>' \
  --from-literal=fleet-token='<shared-master-and-worker-token>' \
  --from-literal=mcp-token='<private-mcp-token>'
```

The UI sends `api-token` as a bearer token to the backend. Masters and workers send `fleet-token`
to each other. Health endpoints remain public for probes. `mcp-token` is required only when MCP is enabled.

## MCP and standalone CLI

MCP is disabled by default. The Kubernetes manifest enables the private listener for `sputnik-load-testing`.
The `openload-mcp` ClusterIP service exposes it only within the namespace and cluster network.
Create `mcp-token` in `openload-auth` before rollout. See `docs/mcp.md` for client configuration and agent tools.

`openloadctl` is a standalone load generator for GitLab CI. It uses GitLab runner resources and requires
no backend, database, UI, or worker fleet. See `docs/cli.md` and `examples/cli/`.

Release automation publishes the CLI container as `ghcr.io/performance-studio/openload-cli` and uploads
Linux CLI archives to GitHub releases.

## CI credentials

Configure `OPENLOAD_CROSS_REPO_APP_ID` and `OPENLOAD_CROSS_REPO_APP_PRIVATE_KEY` in both
repositories. The GitHub App needs read access to both repositories. CI uses it only for pinned
cross-repository checkouts. Image publication uses the scoped `GITHUB_TOKEN`.

## Image tags

CI publishes these GitHub Container Registry (GHCR) images:

- `ghcr.io/performance-studio/openload-core`
- `ghcr.io/performance-studio/openload-ui-reflex`
- `ghcr.io/performance-studio/openload-cli`

Every main build has a `sha-<full-commit>` tag. Every `v*` release has its semantic version tag.
The `latest` tag follows main. Use a semantic version or full commit tag for deployment.

The Kubernetes manifests target this tested image pair:

- Core: `sha-3ba437772b030084a89bb5f2449efd692729c066`
- UI: `sha-3a8dbb57c04a22c304b2991888bc730eba9d6689`

Publish both images before rollout. Update the manifests and migration Job together after the integration suite passes for a new pair.

## Compose release

Authenticate once when the GHCR packages are private:

```sh
docker login ghcr.io
```

Set `OPENLOAD_RELEASE_TAG` in `.env`. Then start the release stack:

```sh
docker compose up -d
```

Production requires an explicit release tag. Set `OPENLOAD_RELEASE_TAG`, `OPENLOAD_API_TOKEN`, and
`BACKEND_API_TOKEN` in `.env`. Both API tokens must contain the same external secret. Fleet mode also
requires `OPENLOAD_FLEET_TOKEN`.

```sh
OPENLOAD_RELEASE_TAG=v0.1.0 docker compose \
  -f docker-compose.yaml -f docker-compose.prod.yaml up -d
```

Use `docker-compose.dev.yaml` only for local source builds.

## Kubernetes registry secret

Create the pull secret with an external credential. Do not commit its contents.

```sh
kubectl create secret docker-registry ghcr-pull \
  --docker-server=ghcr.io \
  --docker-username='<github-user>' \
  --docker-password='<read-packages-token>'
```

The backend, UI, and worker pod templates reference `ghcr-pull`. They contain no source repository
credentials. Pods do not clone or compile source.

Validate the manifests without applying them:

```sh
kubectl create --dry-run=client --validate=false -f deployment/kubectl-deploy.yaml -o name
kubectl create --dry-run=client --validate=false -f deployment/kubectl-fleet.yaml -o name
```

Server-side validation and rollout require access to the target cluster.

## Coordinated backend and UI changes

`openload-ui-reflex/OPENLOAD_CORE_REF` pins the contract used for generated transport models.
`openload-core/OPENLOAD_UI_REFLEX_REF` pins the UI used by the integration workflow.

For a backward-compatible change, merge and publish the backend first. Then update the UI contract
pin and generated models. After publishing the UI, update the core integration pin and release pair.
Run `make integration` before deployment. Breaking changes require a new API version or an explicit
migration window.

The integration scenario starts one worker. It rejects an unauthenticated API request, creates a
project and service, runs distributed load, and checks progress, history, statistics, shards, and UI
connectivity.

## Database migration and rollout

Back up PostgreSQL and ClickHouse before a release. Review every schema change for application
rollback compatibility. Prefer expand-and-contract migrations. Application rollback and database
restoration are separate operations.

Compose runs `openload-migrate` once and waits for successful completion before starting the backend.
For Kubernetes, run and await the migration Job before updating the backend Deployment:

A Job's pod template cannot change after creation, so delete the previous release's Job first:

```sh
kubectl delete job openload-migrate --ignore-not-found
kubectl apply -f deployment/kubectl-migrate.yaml
kubectl wait --for=condition=complete job/openload-migrate --timeout=10m
kubectl apply -f deployment/kubectl-deploy.yaml
kubectl apply -f deployment/kubectl-fleet.yaml
```

The Job and all application containers must use the same backend release tag. Server startup never
alters the database schema.

## Rollback

Redeploy the previous compatible image pair. Keep the previous database backup until the release
is accepted. Database restoration is a separate operation from application rollback.
