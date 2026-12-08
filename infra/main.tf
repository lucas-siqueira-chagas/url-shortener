# EN-US: AWS side of the app through the go-app module of go-app-pipelines: ECR repository,
# GitHub Actions role (OIDC, main branch only) and access to the shortener namespace in the
# cluster. Apply infra/platform of go-app-pipelines first (OIDC provider and add-ons).
# PT-BR: Lado AWS da aplicação pelo módulo go-app do go-app-pipelines: repositório ECR, role do
# GitHub Actions (OIDC, só a branch main) e acesso ao namespace shortener no cluster. Aplique
# antes o infra/platform do go-app-pipelines (provider OIDC e add-ons).
module "app" {
  source = "git::https://github.com/lucas-siqueira-chagas/go-app-pipelines.git//infra/modules/go-app?ref=v1.1.0"

  name                 = "shortener"
  ecr_repository_name  = var.ecr_repository_name
  ecr_keep_images      = var.ecr_keep_images
  cluster_name         = var.cluster_name
  github_repository    = var.github_repository
  github_owner_id      = var.github_owner_id
  github_repository_id = var.github_repository_id
  github_branch        = var.github_branch
  tags                 = merge(var.tags, { Project = "url-shortener" })
}
