# URL shortener

**English** | [Português](README.pt-BR.md)

A URL shortener written in Go, backed by Postgres, deployed to the EKS cluster of the
[kubernetes-aws-opentofu](https://github.com/lucas-siqueira-chagas/kubernetes-aws-opentofu) project with canary releases (Argo Rollouts). The pipeline uses
the reusable workflows and the generic chart of [go-app-pipelines](https://github.com/lucas-siqueira-chagas/go-app-pipelines).

The app takes a URL, returns a short link and counts how many times it was opened. A web page
shows the form and a ranking of the most visited links.

## Architecture

```
GitHub Actions (go-app-pipelines) ──(image :<sha>)──▶ ECR
      │
      └──(helm upgrade + canary, runner IP allowed on the API only during the job)──▶ EKS
                                                                                      │
Internet ─▶ ALB ─▶ Traefik (Gateway) ─▶ HTTPRoute ─┬─▶ shortener-stable ─┐ Rollout
                                                   └─▶ shortener-canary ─┘ (Argo Rollouts)
                                                                         │
                                                              Postgres (StatefulSet + EBS gp3)
```

- **Deploy:** the pipeline runs on a GitHub-hosted runner. It adds the runner's own IP to the
  cluster public endpoint, applies `deploy/manifests` and the go-app chart with `deploy/values.yaml`,
  and follows the canary until it ends. Then it removes the IP. See go-app-pipelines for details.
- **Canary:** Argo Rollouts changes the HTTPRoute weights (Gateway API plugin). The new version
  gets 10% of the traffic and goes through a smoke test. Then it moves to 30%, 60% and 100%, with
  2-minute pauses. If the smoke test fails, the rollout is aborted, all traffic goes back to the
  stable version and the pipeline fails.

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
deploy/values.yaml      values for the go-app chart: env, smoke test
deploy/manifests/       objects outside the chart, applied before it: Postgres (StatefulSet + EBS gp3)
infra/                  Terraform: go-app module (ECR, GitHub Actions role, cluster access)
.github/workflows/      pipeline built from the go-app-pipelines reusable workflows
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

Prerequisites:
- The cluster from [kubernetes-aws-opentofu](https://github.com/lucas-siqueira-chagas/kubernetes-aws-opentofu), with Karpenter, AWS Load Balancer Controller,
  Gateway API and Traefik installed.
- The one-time setup of [go-app-pipelines](https://github.com/lucas-siqueira-chagas/go-app-pipelines) for that cluster: OIDC provider, add-ons and Argo Rollouts.
- `kubectl` with access to the cluster.

**1. AWS infrastructure**

```sh
cd infra
cp terraform.tfvars.example terraform.tfvars   # set region and cluster_name
terraform init
terraform apply
terraform output -raw deployer_rbac_manifest | kubectl apply -f -
```

This creates the ECR repository and the role GitHub Actions assumes through OIDC, with access to
the cluster. The last command creates the `shortener` namespace and the RBAC of that role.

**2. Database password** (kept only in the cluster, never in Git)

```sh
kubectl -n shortener create secret generic shortener-db \
  --from-literal=password="$(openssl rand -base64 24 | tr -d '/+=')"
```

**3. GitHub repository**

Under *Settings > Secrets and variables > Actions > Variables*, create `AWS_REGION`,
`AWS_ROLE_ARN`, `ECR_REPOSITORY` and `CLUSTER_NAME` with the values from the
`github_actions_variables` output. The next push to `main`, or a manual run of the pipeline,
deploys the app.

The app is served at `http://<ALB DNS>/`. The ALB DNS name is shown by
`kubectl -n traefik get ingress traefik`.

## Canary releases day to day

Every push to `main` that changes more than docs builds a new image and starts a canary. The
deploy job log shows the result. To watch it live:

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

## Caveats

- **Nightly shutdown:** with [eks-node-scheduler](https://github.com/lucas-siqueira-chagas/eks-node-scheduler) enabled, the app is down from 22:00 to
  08:00 on weekdays and over the weekend. Data lives on the Postgres EBS volume and comes back
  with the cluster. A deploy in that window times out and is aborted.
- **Single Postgres replica:** there is no high availability. When its node is drained (by
  Karpenter or by the nightly shutdown), the database is down for a few seconds and the app
  readiness takes the pods out of traffic until it returns. For production, consider RDS.
- **Smoke test:** each canary creates a test link to `https://example.com/smoke-test`.
- **No HTTPS:** the ALB from the cluster project only listens on port 80.
- **Database password:** created by hand in step 2. If the namespace is deleted, apply the RBAC
  manifest and create the Secret again before the next deploy.
