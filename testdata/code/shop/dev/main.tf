provider "aws" {
  region = "eu-west-1"
}

variable "with_cache" {
  type = bool
}

module "orders" {
  source      = "../modules/database"
  name        = "shop-dev-orders"
  multi_az    = true
  backup_days = 0
  subnet_ids  = ["subnet-0a1", "subnet-0b2"]
}

module "network" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "6.0.0"

  flow_log_destination_arn = aws_s3_bucket.scratch.arn
}

resource "aws_elasticache_replication_group" "cache" {
  count                      = var.with_cache ? 1 : 0
  replication_group_id       = "cache"
  description                = "Sessions"
  automatic_failover_enabled = false
}

resource "aws_s3_bucket" "scratch" {
  bucket = "shop-dev-scratch"
}
