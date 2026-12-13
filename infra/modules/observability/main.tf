terraform {
  required_providers {
    docker = {
      source = "kreuzwerker/docker"
    }
  }
}

resource "docker_image" "prometheus" {
  name         = "prom/prometheus:latest"
  keep_locally = true
}

resource "docker_image" "grafana" {
  name         = "grafana/grafana:latest"
  keep_locally = true
}

resource "docker_volume" "prometheus" {
  name = "mini-forge-prometheus"
}

resource "docker_volume" "grafana" {
  name = "mini-forge-grafana"
}

resource "docker_container" "prometheus" {
  name         = "prometheus"
  image        = docker_image.prometheus.image_id
  restart      = "always"
  network_mode = "host"

  command = [
    "--config.file=/etc/prometheus/prometheus.yml",
    "--storage.tsdb.path=/prometheus",
  ]

  volumes {
    volume_name    = docker_volume.prometheus.name
    container_path = "/prometheus"
  }

  volumes {
    host_path      = abspath(var.prometheus_config_path)
    container_path = "/etc/prometheus/prometheus.yml"
    read_only      = true
  }

  lifecycle {
    ignore_changes = [
      pid_mode,
      ulimit,
      runtime,
      security_opts,
      shm_size,
      stop_signal,
      stop_timeout,
    ]
  }
}

resource "docker_container" "grafana" {
  name         = "grafana"
  image        = docker_image.grafana.image_id
  restart      = "always"
  network_mode = "host"

  volumes {
    volume_name    = docker_volume.grafana.name
    container_path = "/var/lib/grafana"
  }

  lifecycle {
    ignore_changes = [
      pid_mode,
      ulimit,
      runtime,
      security_opts,
      shm_size,
      stop_signal,
      stop_timeout,
    ]
  }
}