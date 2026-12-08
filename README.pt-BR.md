# URL shortener

[English](README.md) | **Português**

Encurtador de links em Go, com Postgres, publicado no cluster EKS do projeto
[kubernetes-aws-opentofu](https://github.com/lucas-siqueira-chagas/kubernetes-aws-opentofu) com deploy canary (Argo Rollouts). A pipeline usa os workflows
reutilizáveis e o chart genérico do [go-app-pipelines](https://github.com/lucas-siqueira-chagas/go-app-pipelines).

A aplicação recebe uma URL, devolve um link curto e conta quantas vezes ele foi aberto. Uma
página web mostra o formulário e o ranking dos links mais acessados.

## Arquitetura

```
GitHub Actions (go-app-pipelines) ──(imagem :<sha>)──▶ ECR
      │
      └──(helm upgrade + canary, IP do runner liberado na API só durante o job)──▶ EKS
                                                                                  │
Internet ─▶ ALB ─▶ Traefik (Gateway) ─▶ HTTPRoute ─┬─▶ shortener-stable ─┐ Rollout
                                                   └─▶ shortener-canary ─┘ (Argo Rollouts)
                                                                         │
                                                              Postgres (StatefulSet + EBS gp3)
```

- **Deploy:** a pipeline roda num runner hospedado pelo GitHub. Ela libera o IP do próprio runner
  no endpoint público do cluster, aplica o `deploy/manifests` e o chart go-app com o
  `deploy/values.yaml` e acompanha o canary até o fim. Depois, remove o IP. Os detalhes estão no
  go-app-pipelines.
- **Canary:** o Argo Rollouts muda os pesos do HTTPRoute (plugin de Gateway API). A versão nova
  recebe 10% do tráfego e passa por um smoke test. Depois vai para 30%, 60% e 100%, com pausas
  de 2 minutos. Se o smoke test falhar, o rollout é abortado, todo o tráfego volta para a versão
  estável e a pipeline falha.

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
deploy/values.yaml      values do chart go-app: variáveis de ambiente, smoke test
deploy/manifests/       objetos fora do chart, aplicados antes dele: Postgres (StatefulSet + EBS gp3)
infra/                  Terraform: módulo go-app (ECR, role do GitHub Actions, acesso ao cluster)
.github/workflows/      pipeline montada com os workflows reutilizáveis do go-app-pipelines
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

Pré-requisitos:
- O cluster do [kubernetes-aws-opentofu](https://github.com/lucas-siqueira-chagas/kubernetes-aws-opentofu), com Karpenter, AWS Load Balancer Controller,
  Gateway API e Traefik instalados.
- A instalação única do [go-app-pipelines](https://github.com/lucas-siqueira-chagas/go-app-pipelines) nesse cluster: provider OIDC, add-ons e Argo Rollouts.
- `kubectl` com acesso ao cluster.

**1. Infraestrutura AWS**

```sh
cd infra
cp terraform.tfvars.example terraform.tfvars   # ajuste region e cluster_name
terraform init
terraform apply
terraform output -raw deployer_rbac_manifest | kubectl apply -f -
```

Isso cria o repositório ECR e a role que o GitHub Actions assume via OIDC, com acesso ao cluster.
O último comando cria o namespace `shortener` e o RBAC dessa role.

**2. Senha do banco** (fica só no cluster, nunca no Git)

```sh
kubectl -n shortener create secret generic shortener-db \
  --from-literal=password="$(openssl rand -base64 24 | tr -d '/+=')"
```

**3. Repositório no GitHub**

Em *Settings > Secrets and variables > Actions > Variables*, crie `AWS_REGION`, `AWS_ROLE_ARN`,
`ECR_REPOSITORY` e `CLUSTER_NAME` com os valores da saída `github_actions_variables`. O próximo
push na `main`, ou uma execução manual da pipeline, publica a aplicação.

A aplicação fica em `http://<DNS do ALB>/`. O DNS do ALB aparece em
`kubectl -n traefik get ingress traefik`.

## Deploy canary no dia a dia

Cada push na `main` que mude algo além da documentação gera uma imagem nova e inicia um canary.
O log do job de deploy mostra o resultado. Para acompanhar ao vivo:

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

## Cuidados

- **Desligamento noturno:** com o [eks-node-scheduler](https://github.com/lucas-siqueira-chagas/eks-node-scheduler) ativo, a aplicação fica fora do ar
  das 22h às 8h em dias úteis e no fim de semana. Os dados ficam no volume EBS do Postgres e
  voltam com o cluster. Um deploy nesse horário esgota o tempo e é abortado.
- **Postgres com uma réplica:** não há alta disponibilidade. Quando o node dele é drenado (pelo
  Karpenter ou no desligamento), o banco fica alguns segundos fora e a readiness da aplicação tira
  os pods do tráfego até ele voltar. Para produção, considere o RDS.
- **Smoke test:** cada canary cria um link de teste para `https://example.com/smoke-test`.
- **Sem HTTPS:** o ALB do projeto do cluster só escuta na porta 80.
- **Senha do banco:** criada à mão no passo 2. Se o namespace for apagado, aplique de novo o
  manifest de RBAC e recrie o Secret antes do próximo deploy.
