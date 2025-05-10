# URL shortener

**English** | [Português](README.pt-BR.md)

A URL shortener written in Go, backed by Postgres, deployed to the EKS cluster of the
[kubernetesAwsTerraform](../kubernetesAwsTerraform) project through GitOps (Argo CD) with canary
releases (Argo Rollouts).

The app takes a URL, returns a short link and counts how many times it was opened. A web page
shows the form and a ranking of the most visited links.

## Architecture

```
GitHub Actions ──(image)──▶ ECR
      │
      └──(commit with the new tag in deploy/k8s)──▶ GitHub ◀──(syncs)── Argo CD
                                                                        │
Internet ─▶ ALB ─▶ Traefik (Gateway) ─▶ HTTPRoute ─┬─▶ shortener-stable ─┤ Rollout
                                                   └─▶ shortener-canary ─┘ (Argo Rollouts)
                                                                        │
                                                             Postgres (StatefulSet + EBS gp3)
```

- **Why GitOps:** the cluster public API endpoint only accepts `admin_cidrs`, so GitHub Actions
  cannot run `kubectl apply`. The pipeline only pushes the image and commits the new tag. Argo CD,
  running inside the cluster, applies the change.
- **Canary:** Argo Rollouts changes the HTTPRoute weights (Gateway API plugin). The new version
  gets 10% of the traffic and goes through a smoke test. Then it moves to 30%, 60% and 100%, with
  2-minute pauses. If the smoke test fails, the rollout is aborted and all traffic goes back to the
  stable version.

## API

| Method and path | Description |
|---|---|
| `GET /` | Web page |
| `POST /api/links` | Creates a link. Body: `{"url": "https://..."}`. Returns 201 with `code` and `short_url` |
| `GET /api/links?limit=N` | Most clicked links (default 10, maximum 100) |
| `GET /api/links/{code}` | One link and its click count |
| `GET /r/{code}` | Redirects (302) and counts one click |
| `GET /healthz` | Liveness: the process answers |
| `GET /readyz` | Readiness: schema ready and database reachable |
| `GET /version` | Running version (commit hash) |

Every response carries the `X-App-Version` header, handy to watch the canary split traffic.

## Layout

```
cmd/shortener/          entry point (configuration, HTTP server, graceful shutdown)
internal/shortener/     handlers, storage (Postgres and memory), web page and tests
Dockerfile              distroless, non-root image
deploy/k8s/             what Argo CD syncs: Postgres, Rollout, services, HTTPRoute, HPA, PDB
deploy/platform/        installed once: StorageClass, Argo Rollouts, plugin RBAC, Argo CD Application
infra/                  Terraform: ECR, GitHub Actions role (OIDC), EBS CSI and metrics-server add-ons
.github/workflows/      CI/CD pipeline
```

## Running locally

Without a database (data stays in memory):

```sh
STORAGE=memory go run ./cmd/shortener
# http://localhost:8080
```

With Postgres:

```sh
docker run -d --name pg -p 5432:5432 -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=shortener postgres:17.12-alpine
DATABASE_URL=postgres://postgres:dev@localhost:5432/shortener?sslmode=disable go run ./cmd/shortener
```

Tests (the integration test only runs when `TEST_DATABASE_URL` is set):

```sh
go test ./...
TEST_DATABASE_URL=postgres://postgres:dev@localhost:5432/shortener?sslmode=disable go test ./...
```

## Setup (once)

Prerequisite: the cluster from the `kubernetesAwsTerraform` project, with Karpenter, AWS Load
Balancer Controller, Gateway API and Traefik already installed. You also need `kubectl` and
`helm` with access to the cluster.

**1. AWS infrastructure**

```sh
cd infra
cp terraform.tfvars.example terraform.tfvars   # set region and cluster_name
terraform init
terraform apply
```

This creates the ECR repository, the role GitHub Actions assumes through OIDC, and the
`aws-ebs-csi-driver` and `metrics-server` add-ons. If the account already has the GitHub OIDC
provider, set `create_github_oidc_provider = false`.

**2. GitHub repository**

Under *Settings > Secrets and variables > Actions > Variables*, create `AWS_REGION` and
`AWS_ROLE_ARN` with the values from the `github_actions_variables` output. The release job pushes
to `main`. If the branch is protected, allow `github-actions[bot]`.

**3. Cluster platform**

```sh
kubectl apply -f deploy/platform/storageclass-gp3.yaml

helm upgrade --install argo-rollouts argo-rollouts --repo https://argoproj.github.io/argo-helm \
  --version 2.43.12 --namespace argo-rollouts --create-namespace \
  --values deploy/platform/argo-rollouts-values.yaml --wait
kubectl apply -f deploy/platform/gatewayapi-rbac.yaml

helm upgrade --install argocd argo-cd --repo https://argoproj.github.io/argo-helm \
  --version 10.20.4 --namespace argocd --create-namespace --wait
```

**4. Database password** (kept only in the cluster, never in Git)

```sh
kubectl create namespace shortener
kubectl -n shortener create secret generic shortener-db \
  --from-literal=password="$(openssl rand -base64 24 | tr -d '/+=')"
```

**5. First image:** push to `main` (or run the pipeline). It pushes the image and writes the real
ECR URL into `deploy/k8s/kustomization.yaml`.

**6. Connect Argo CD to the repository**

```sh
kubectl apply -f deploy/platform/argocd-application.yaml
```

The app is served at `http://<ALB DNS>/`. The ALB DNS name is shown by
`kubectl -n traefik get ingress traefik`.

## Canary releases day to day

Every push to `main` that changes the code builds a new image and starts a canary. To follow it:

```sh
kubectl argo rollouts get rollout shortener -n shortener --watch
```

That command uses the Argo Rollouts kubectl plugin. You can also use the dashboard:
`kubectl -n argo-rollouts port-forward svc/argo-rollouts-dashboard 3100:3100`.

To see the traffic split:

```sh
while true; do curl -s http://<ALB DNS>/version; echo; sleep 0.5; done
```

Useful commands:

```sh
kubectl argo rollouts promote shortener -n shortener   # skips the current pause
kubectl argo rollouts abort shortener -n shortener     # sends all traffic back to the stable version
```

To open the Argo CD UI:

```sh
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
kubectl -n argocd port-forward svc/argocd-server 8080:443   # https://localhost:8080, user admin
```

## Caveats

- **Nightly shutdown:** with [eksNodeScheduler](../eksNodeScheduler) enabled, the app is down from
  22:00 to 08:00 on weekdays and over the weekend. Data lives on the Postgres EBS volume and comes
  back with the cluster.
- **Single Postgres replica:** there is no high availability. When its node is drained (by
  Karpenter or by the nightly shutdown), the database is down for a few seconds and the app
  readiness takes the pods out of traffic until it returns. For production, consider RDS.
- **Smoke test:** each canary creates a test link to `https://example.com/smoke-test`.
- **No HTTPS:** the ALB from the cluster project only listens on port 80.
- **Database password:** created by hand in step 4. If the namespace is deleted, create the Secret
  again before Argo CD syncs.
