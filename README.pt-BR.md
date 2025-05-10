# URL shortener

[English](README.md) | **Português**

Encurtador de links em Go, com Postgres, publicado no cluster EKS do projeto
[kubernetesAwsTerraform](../kubernetesAwsTerraform) por GitOps (Argo CD) com deploy canary
(Argo Rollouts).

A aplicação recebe uma URL, devolve um link curto e conta quantas vezes ele foi aberto. Uma
página web mostra o formulário e o ranking dos links mais acessados.

## Arquitetura

```
GitHub Actions ──(imagem)──▶ ECR
      │
      └──(commit da tag nova em deploy/k8s)──▶ GitHub ◀──(sincroniza)── Argo CD
                                                                         │
Internet ─▶ ALB ─▶ Traefik (Gateway) ─▶ HTTPRoute ─┬─▶ shortener-stable ─┤ Rollout
                                                   └─▶ shortener-canary ─┘ (Argo Rollouts)
                                                                         │
                                                              Postgres (StatefulSet + EBS gp3)
```

- **Por que GitOps:** o endpoint público da API do cluster só aceita os `admin_cidrs`, então o
  GitHub Actions não consegue fazer `kubectl apply`. A pipeline só envia a imagem e faz um commit
  com a tag nova. O Argo CD, de dentro do cluster, aplica a mudança.
- **Canary:** o Argo Rollouts muda os pesos do HTTPRoute (plugin de Gateway API). A versão nova
  recebe 10% do tráfego e passa por um smoke test. Depois vai para 30%, 60% e 100%, com pausas
  de 2 minutos. Se o smoke test falhar, o rollout é abortado e todo o tráfego volta para a versão estável.

## API

| Método e caminho | Descrição |
|---|---|
| `GET /` | Página web |
| `POST /api/links` | Cria um link. Corpo: `{"url": "https://..."}`. Resposta 201 com `code` e `short_url` |
| `GET /api/links?limit=N` | Links mais clicados (padrão 10, máximo 100) |
| `GET /api/links/{code}` | Um link e o número de cliques |
| `GET /r/{code}` | Redireciona (302) e conta um clique |
| `GET /healthz` | Liveness: o processo responde |
| `GET /readyz` | Readiness: schema pronto e banco acessível |
| `GET /version` | Versão em execução (hash do commit) |

Toda resposta traz o header `X-App-Version`, útil para ver o canary dividindo o tráfego.

## Estrutura

```
cmd/shortener/          ponto de entrada (configuração, servidor HTTP, desligamento gracioso)
internal/shortener/     handlers, armazenamento (Postgres e memória), página web e testes
Dockerfile              imagem distroless, não-root
deploy/k8s/             o que o Argo CD sincroniza: Postgres, Rollout, services, HTTPRoute, HPA, PDB
deploy/platform/        instalado uma vez: StorageClass, Argo Rollouts, RBAC do plugin, Application do Argo CD
infra/                  Terraform: ECR, role do GitHub Actions (OIDC), add-ons EBS CSI e metrics-server
.github/workflows/      pipeline de CI/CD
```

## Rodar localmente

Sem banco (os dados ficam em memória):

```sh
STORAGE=memory go run ./cmd/shortener
# http://localhost:8080
```

Com Postgres:

```sh
docker run -d --name pg -p 5432:5432 -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=shortener postgres:17.12-alpine
DATABASE_URL=postgres://postgres:dev@localhost:5432/shortener?sslmode=disable go run ./cmd/shortener
```

Testes (o de integração só roda com `TEST_DATABASE_URL` definida):

```sh
go test ./...
TEST_DATABASE_URL=postgres://postgres:dev@localhost:5432/shortener?sslmode=disable go test ./...
```

## Instalação (uma vez)

Pré-requisito: o cluster do projeto `kubernetesAwsTerraform` criado, com Karpenter, AWS Load
Balancer Controller, Gateway API e Traefik já instalados. Também é preciso `kubectl` e `helm` com
acesso ao cluster.

**1. Infraestrutura AWS**

```sh
cd infra
cp terraform.tfvars.example terraform.tfvars   # ajuste region e cluster_name
terraform init
terraform apply
```

Isso cria o repositório ECR, a role que o GitHub Actions assume via OIDC e os add-ons
`aws-ebs-csi-driver` e `metrics-server`. Se a conta já tiver o provider OIDC do GitHub, use
`create_github_oidc_provider = false`.

**2. Repositório no GitHub**

Em *Settings > Secrets and variables > Actions > Variables*, crie `AWS_REGION` e `AWS_ROLE_ARN`
com os valores da saída `github_actions_variables`. O job de release faz push na `main`. Se a
branch tiver proteção, libere o `github-actions[bot]`.

**3. Plataforma no cluster**

```sh
kubectl apply -f deploy/platform/storageclass-gp3.yaml

helm upgrade --install argo-rollouts argo-rollouts --repo https://argoproj.github.io/argo-helm \
  --version 2.43.12 --namespace argo-rollouts --create-namespace \
  --values deploy/platform/argo-rollouts-values.yaml --wait
kubectl apply -f deploy/platform/gatewayapi-rbac.yaml

helm upgrade --install argocd argo-cd --repo https://argoproj.github.io/argo-helm \
  --version 10.20.4 --namespace argocd --create-namespace --wait
```

**4. Senha do banco** (fica só no cluster, nunca no Git)

```sh
kubectl create namespace shortener
kubectl -n shortener create secret generic shortener-db \
  --from-literal=password="$(openssl rand -base64 24 | tr -d '/+=')"
```

**5. Primeira imagem:** faça um push na `main` (ou rode a pipeline). Ela envia a imagem e grava
a URL real do ECR em `deploy/k8s/kustomization.yaml`.

**6. Ligar o Argo CD ao repositório**

```sh
kubectl apply -f deploy/platform/argocd-application.yaml
```

A aplicação fica em `http://<DNS do ALB>/`. O DNS do ALB aparece em
`kubectl -n traefik get ingress traefik`.

## Deploy canary no dia a dia

Cada push na `main` que mude o código gera uma imagem nova e inicia um canary. Para acompanhar:

```sh
kubectl argo rollouts get rollout shortener -n shortener --watch
```

O comando acima usa o plugin do kubectl para o Argo Rollouts. Outra opção é o dashboard:
`kubectl -n argo-rollouts port-forward svc/argo-rollouts-dashboard 3100:3100`.

Para ver a divisão de tráfego:

```sh
while true; do curl -s http://<DNS do ALB>/version; echo; sleep 0.5; done
```

Comandos úteis:

```sh
kubectl argo rollouts promote shortener -n shortener   # pula a pausa atual
kubectl argo rollouts abort shortener -n shortener     # volta todo o tráfego para a versão estável
```

Para abrir a interface do Argo CD:

```sh
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
kubectl -n argocd port-forward svc/argocd-server 8080:443   # https://localhost:8080, usuário admin
```

## Cuidados

- **Desligamento noturno:** com o [eksNodeScheduler](../eksNodeScheduler) ativo, a aplicação
  fica fora do ar das 22h às 8h em dias úteis e no fim de semana. Os dados ficam no volume EBS do
  Postgres e voltam com o cluster.
- **Postgres com uma réplica:** não há alta disponibilidade. Quando o node dele é drenado (pelo
  Karpenter ou no desligamento), o banco fica alguns segundos fora e a readiness da aplicação tira
  os pods do tráfego até ele voltar. Para produção, considere o RDS.
- **Smoke test:** cada canary cria um link de teste para `https://example.com/smoke-test`.
- **Sem HTTPS:** o ALB do projeto do cluster só escuta na porta 80.
- **Senha do banco:** criada à mão no passo 4. Se o namespace for apagado, crie o Secret de novo
  antes do Argo CD sincronizar.
