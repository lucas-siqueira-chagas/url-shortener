# EN-US: Target region and cluster.
# PT-BR: Região e cluster alvo.
variable "region" {
  description = "Região AWS do cluster EKS e do repositório ECR."
  type        = string
}

variable "cluster_name" {
  description = "Nome do cluster EKS (saída cluster_name do projeto kubernetes-aws-opentofu)."
  type        = string
}

# EN-US: GitHub repository allowed to push images and deploy (owner/name); only its main branch can.
# PT-BR: Repositório do GitHub autorizado a enviar imagens e fazer deploy (dono/nome); só a branch main dele pode.
variable "github_repository" {
  description = "Repositório GitHub no formato dono/nome."
  type        = string
  default     = "lucas-siqueira-chagas/url-shortener"
}

# EN-US: This repository uses immutable OIDC subjects, which carry the numeric owner and
# repository IDs (gh api repos/lucas-siqueira-chagas/url-shortener -q '.owner.id, .id').
# PT-BR: Este repositório usa subject OIDC imutável, que traz os IDs numéricos do dono e do
# repositório (gh api repos/lucas-siqueira-chagas/url-shortener -q '.owner.id, .id').
variable "github_owner_id" {
  description = "ID numérico do dono do repositório GitHub."
  type        = number
  default     = 167838009
}

variable "github_repository_id" {
  description = "ID numérico do repositório GitHub."
  type        = number
  default     = 1487888860
}

variable "github_branch" {
  description = "Branch do GitHub autorizada a enviar imagens e fazer deploy."
  type        = string
  default     = "main"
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

# EN-US: Extra tags merged into every resource.
# PT-BR: Tags extras aplicadas a todos os recursos.
variable "tags" {
  description = "Tags adicionais aplicadas aos recursos."
  type        = map(string)
  default     = {}
}
