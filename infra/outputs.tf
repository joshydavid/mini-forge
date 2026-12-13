output "registry" {
  value = module.registry.address
}

output "database" {
  value = module.database.address
}

output "cache" {
  value = module.cache.address
}

output "prometheus" {
  value = module.observability.prometheus_address
}

output "grafana" {
  value = module.observability.grafana_address
}