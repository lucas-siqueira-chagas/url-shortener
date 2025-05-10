# EN-US: Values to configure in the GitHub repository (Settings > Secrets and variables > Actions > Variables).
# PT-BR: Valores para configurar no repositório do GitHub (Settings > Secrets and variables > Actions > Variables).
output "github_actions_variables" {
  description = "Variáveis do repositório GitHub usadas pela pipeline."
  value = {
    AWS_REGION   = var.region
    AWS_ROLE_ARN = aws_iam_role.github_actions.arn
  }
}

# EN-US: Image repository URL (the pipeline writes it into deploy/k8s/kustomization.yaml).
# PT-BR: URL do repositório de imagens (a pipeline grava no deploy/k8s/kustomization.yaml).
output "ecr_repository_url" {
  description = "URL do repositório ECR."
  value       = aws_ecr_repository.app.repository_url
}
