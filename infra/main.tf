terraform {
  required_version = ">= 1.5"

  required_providers {
    docker = {
      source  = "kreuzwerker/docker"
      version = "~> 3.0"
    }
  }
}

provider "docker" {
  host = "unix:///run/user/1000/podman/podman.sock"
}

module "registry" {
  source = "./modules/registry"
}

module "database" {
  source = "./modules/database"

  postgres_password = var.postgres_password
}

module "cache" {
  source = "./modules/cache"
}

module "observability" {
  source = "./modules/observability"

  prometheus_config_path = "${path.module}/../backend/prometheus.yml"
}