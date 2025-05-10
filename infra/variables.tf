# EN-US: Target region and cluster.
# PT-BR: Região e cluster alvo.
variable "region" {
  description = "Região AWS do cluster EKS e do repositório ECR."
  type        = string
}

variable "cluster_name" {
  description = "Nome do cluster EKS (saída cluster_name do projeto kubernetesAwsTerraform)."
  type        = string
}

# EN-US: GitHub repository allowed to push images (owner/name); only its main branch can.
# PT-BR: Repositório do GitHub autorizado a enviar imagens (dono/nome); só a branch main dele pode.
variable "github_repository" {
  description = "Repositório GitHub no formato dono/nome."
  type        = string
  default     = "lucas-siqueira-chagas/url-shortener"
}

variable "github_branch" {
  description = "Branch do GitHub autorizada a enviar imagens."
  type        = string
  default     = "main"
}

# EN-US: An AWS account has only one GitHub OIDC provider. Set false if it already exists.
# PT-BR: Uma conta AWS tem um único provider OIDC do GitHub. Use false se ele já existir.
variable "create_github_oidc_provider" {
  description = "Cria o provider OIDC do GitHub Actions na conta."
  type        = bool
  default     = true
}

# EN-US: Image repository settings.
# PT-BR: Configurações do repositório de imagens.
variable "ecr_repository_name" {
  description = "Nome do repositório ECR."
  type        = string
  default     = "url-shortener"
}

variable "ecr_keep_images" {
  description = "Quantas imagens manter no ECR; as mais antigas são apagadas."
  type        = number
  default     = 30
}

# EN-US: Cluster add-ons the app needs: EBS CSI (Postgres volume) and metrics-server (HPA).
# PT-BR: Add-ons do cluster de que a aplicação precisa: EBS CSI (volume do Postgres) e metrics-server (HPA).
variable "install_cluster_addons" {
  description = "Instala os add-ons aws-ebs-csi-driver e metrics-server no cluster."
  type        = bool
  default     = true
}

# EN-US: Extra tags merged into every resource.
# PT-BR: Tags extras aplicadas a todos os recursos.
variable "tags" {
  description = "Tags adicionais aplicadas aos recursos."
  type        = map(string)
  default     = {}
}
