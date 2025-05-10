# EN-US: Account data and shared tags.
# PT-BR: Dados da conta e tags compartilhadas.
data "aws_partition" "current" {}
data "aws_caller_identity" "current" {}

locals {
  partition = data.aws_partition.current.partition
  tags = merge(var.tags, {
    ManagedBy = "Terraform"
    Project   = "url-shortener"
  })
}

# ---------------------------------------------------------------------------
# EN-US: ECR repository. Immutable tags: a commit hash always means the same image.
# PT-BR: Repositório ECR. Tags imutáveis: um hash de commit sempre aponta para a mesma imagem.
# ---------------------------------------------------------------------------
resource "aws_ecr_repository" "app" {
  name                 = var.ecr_repository_name
  image_tag_mutability = "IMMUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  encryption_configuration {
    encryption_type = "AES256"
  }

  tags = local.tags
}

# EN-US: Keeps only the newest images so the repository does not grow forever.
# PT-BR: Mantém só as imagens mais recentes para o repositório não crescer sem limite.
resource "aws_ecr_lifecycle_policy" "app" {
  repository = aws_ecr_repository.app.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Mantem as ${var.ecr_keep_images} imagens mais recentes"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = var.ecr_keep_images
      }
      action = { type = "expire" }
    }]
  })
}

# ---------------------------------------------------------------------------
# EN-US: GitHub Actions access through OIDC: no AWS access keys stored in GitHub.
# PT-BR: Acesso do GitHub Actions via OIDC: nenhuma chave de acesso da AWS guardada no GitHub.
# ---------------------------------------------------------------------------
resource "aws_iam_openid_connect_provider" "github" {
  count = var.create_github_oidc_provider ? 1 : 0

  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
  # EN-US: AWS no longer checks these for GitHub, but older providers require the field.
  # PT-BR: A AWS não confere mais esses valores para o GitHub, mas providers antigos exigem o campo.
  thumbprint_list = [
    "6938fd4d98bab03faadb97b34396831e3780aea1",
    "1c58a3a8518e8759bf075b76b750d4f2df264fcd",
  ]
  tags = local.tags
}

# EN-US: Reuses the provider that already exists in the account.
# PT-BR: Reaproveita o provider que já existe na conta.
data "aws_iam_openid_connect_provider" "github" {
  count = var.create_github_oidc_provider ? 0 : 1
  url   = "https://token.actions.githubusercontent.com"
}

locals {
  github_oidc_provider_arn = var.create_github_oidc_provider ? aws_iam_openid_connect_provider.github[0].arn : data.aws_iam_openid_connect_provider.github[0].arn
}

# EN-US: Only workflows from this repository and branch can assume the role.
# PT-BR: Só workflows deste repositório e desta branch podem assumir a role.
data "aws_iam_policy_document" "github_assume" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [local.github_oidc_provider_arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.github_repository}:ref:refs/heads/${var.github_branch}"]
    }
  }
}

resource "aws_iam_role" "github_actions" {
  name               = "${var.ecr_repository_name}-github-actions"
  assume_role_policy = data.aws_iam_policy_document.github_assume.json
  tags               = local.tags
}

# EN-US: Push permissions on this ECR repository only. The login token has no resource scope.
# PT-BR: Permissão de envio somente para este repositório ECR. O token de login não tem escopo de recurso.
data "aws_iam_policy_document" "github_push" {
  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }

  statement {
    sid = "PushImages"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:BatchGetImage",
      "ecr:CompleteLayerUpload",
      "ecr:GetDownloadUrlForLayer",
      "ecr:InitiateLayerUpload",
      "ecr:PutImage",
      "ecr:UploadLayerPart",
    ]
    resources = [aws_ecr_repository.app.arn]
  }
}

resource "aws_iam_role_policy" "github_push" {
  name   = "ecr-push"
  role   = aws_iam_role.github_actions.id
  policy = data.aws_iam_policy_document.github_push.json
}

# ---------------------------------------------------------------------------
# EN-US: Cluster add-ons. EBS CSI gets AWS credentials through EKS Pod Identity (the
# eks-pod-identity-agent add-on is already installed by the EKS module).
# PT-BR: Add-ons do cluster. O EBS CSI recebe credenciais da AWS pelo EKS Pod Identity (o
# add-on eks-pod-identity-agent já é instalado pelo módulo do EKS).
# ---------------------------------------------------------------------------
data "aws_iam_policy_document" "pod_identity_assume" {
  statement {
    actions = ["sts:AssumeRole", "sts:TagSession"]
    principals {
      type        = "Service"
      identifiers = ["pods.eks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "ebs_csi" {
  count = var.install_cluster_addons ? 1 : 0

  name               = "${var.cluster_name}-ebs-csi"
  assume_role_policy = data.aws_iam_policy_document.pod_identity_assume.json
  tags               = local.tags
}

# EN-US: AWS managed policy for creating, attaching and deleting EBS volumes.
# PT-BR: Política gerenciada da AWS para criar, anexar e apagar volumes EBS.
resource "aws_iam_role_policy_attachment" "ebs_csi" {
  count = var.install_cluster_addons ? 1 : 0

  role       = aws_iam_role.ebs_csi[0].name
  policy_arn = "arn:${local.partition}:iam::aws:policy/service-role/AmazonEBSCSIDriverPolicy"
}

# EN-US: Ties the role to the driver controller service account before the add-on starts.
# PT-BR: Liga a role à service account do controller do driver antes de o add-on subir.
resource "aws_eks_pod_identity_association" "ebs_csi" {
  count = var.install_cluster_addons ? 1 : 0

  cluster_name    = var.cluster_name
  namespace       = "kube-system"
  service_account = "ebs-csi-controller-sa"
  role_arn        = aws_iam_role.ebs_csi[0].arn
  tags            = local.tags
}

resource "aws_eks_addon" "ebs_csi" {
  count = var.install_cluster_addons ? 1 : 0

  cluster_name                = var.cluster_name
  addon_name                  = "aws-ebs-csi-driver"
  resolve_conflicts_on_create = "OVERWRITE"
  resolve_conflicts_on_update = "OVERWRITE"
  tags                        = local.tags

  depends_on = [
    aws_eks_pod_identity_association.ebs_csi,
    aws_iam_role_policy_attachment.ebs_csi,
  ]
}

# EN-US: CPU and memory metrics for the HPA (EKS community add-on).
# PT-BR: Métricas de CPU e memória para o HPA (add-on da comunidade no EKS).
resource "aws_eks_addon" "metrics_server" {
  count = var.install_cluster_addons ? 1 : 0

  cluster_name                = var.cluster_name
  addon_name                  = "metrics-server"
  resolve_conflicts_on_create = "OVERWRITE"
  resolve_conflicts_on_update = "OVERWRITE"
  tags                        = local.tags
}
