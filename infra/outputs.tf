# EN-US: Values to configure in the GitHub repository (Settings > Secrets and variables > Actions > Variables).
# PT-BR: Valores para configurar no repositório do GitHub (Settings > Secrets and variables > Actions > Variables).
output "github_actions_variables" {
  description = "Variáveis do repositório GitHub usadas pela pipeline."
  value = {
    AWS_REGION     = var.region
    AWS_ROLE_ARN   = module.app.role_arn
    ECR_REPOSITORY = module.app.ecr_repository_name
    CLUSTER_NAME   = var.cluster_name
  }
}

# EN-US: Image repository URL.
# PT-BR: URL do repositório de imagens.
output "ecr_repository_url" {
  description = "URL do repositório ECR."
  value       = module.app.ecr_repository_url
}

# EN-US: Namespace and RBAC of the deploy role. Apply once:
# terraform output -raw deployer_rbac_manifest | kubectl apply -f -
# PT-BR: Namespace e RBAC da role de deploy. Aplique uma vez:
# terraform output -raw deployer_rbac_manifest | kubectl apply -f -
output "deployer_rbac_manifest" {
  description = "Namespace shortener e RBAC do grupo de deploy."
  value       = module.app.deployer_rbac_manifest
}
