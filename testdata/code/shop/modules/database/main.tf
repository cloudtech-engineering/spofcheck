variable "name" {
  type = string
}

variable "multi_az" {
  type    = bool
  default = false
}

variable "backup_days" {
  type = number
}

variable "subnet_ids" {
  type = list(string)
}

resource "aws_db_subnet_group" "this" {
  name       = var.name
  subnet_ids = var.subnet_ids
}

resource "aws_db_instance" "this" {
  identifier              = var.name
  engine                  = "postgres"
  instance_class          = "db.m6g.large"
  allocated_storage       = 100
  multi_az                = var.multi_az
  backup_retention_period = var.backup_days
  deletion_protection     = true
  db_subnet_group_name    = aws_db_subnet_group.this.name
}
