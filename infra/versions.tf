# EN-US: Declares the Terraform and AWS provider requirements.
# PT-BR: Declara os requisitos de Terraform e do provider AWS.
terraform {
  required_version = ">= 1.6.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.40, < 7.0"
    }
  }
}

# EN-US: Configures the AWS provider in the same region as the EKS cluster.
# PT-BR: Configura o provider AWS na mesma região do cluster EKS.
provider "aws" {
  region = var.region
}
