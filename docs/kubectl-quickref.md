# OpenLoad Kubectl Quickref

Namespace: whatever namespace you deploy into — the manifests hardcode none.
Set it for the context (`kubectl config set-context --current --namespace=<ns>`) or
pass `-n <ns>` to every `kubectl` command.

## UI Address
- Browser URL: `https://openload-frontend-perf.k8s.2gis.dev/`
- In-cluster service URL: `http://openload-frontend` (short name, same namespace)
- Pod IPs are temporary; do not use them as a stable address.

## One-Time Setup
```bash
kubectl config set-context --current --namespace=<namespace>
kubectl port-forward svc/openload-frontend 8180:80
```

## Common Commands
```bash
kubectl get pods -o wide
kubectl rollout status deploy/openload-backend
kubectl rollout status deploy/openload-frontend
kubectl logs -f deploy/openload-frontend
kubectl describe pod <pod-name>
kubectl exec -it <pod-name> -- sh
kubectl delete pod <pod-name>
kubectl port-forward svc/openload-frontend 8180:80
```

## Troubleshooting

### Frontend stuck in `PodInitializing` / `wait-for-backend` init container loops
The frontend has an init container that blocks until the backend is reachable on port 8182.
It will stay in `PodInitializing` for as long as the backend is down or still building.

**Check what's blocking:**
```bash
kubectl get pods -l app=openload-frontend
kubectl logs -l app=openload-frontend -c wait-for-backend --tail=10
```

**Fix — wait for backend to come up:**
```bash
kubectl rollout status deploy/openload-backend --timeout=600s
```

**Fix — force a fresh frontend restart once backend is ready:**
```bash
kubectl rollout restart deploy/openload-frontend
kubectl rollout status deploy/openload-frontend --timeout=600s
```

**Note:** The frontend image startup (python + reflex compile + bun) takes 5–10 minutes after the pod goes `Running`. The pod shows `1/1` immediately because there is no readiness probe — the UI may not be accessible yet.

### UI is unreachable
Use port-forward and open `http://127.0.0.1:8180`:
```bash
kubectl port-forward svc/openload-frontend 8180:80
```

### Backend / ClickHouse / Postgres issues
```bash
kubectl get endpoints openload-backend
kubectl logs -f deploy/openload-backend
kubectl logs -f deploy/openload-clickhouse
kubectl logs -f deploy/openload-postgres
```