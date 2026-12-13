terraform {
  required_providers {
    docker = {
      source = "kreuzwerker/docker"
    }
  }
}

resource "docker_image" "postgres" {
  name         = "postgres:18"
  keep_locally = true
}

resource "docker_volume" "postgres" {
  name = "mini-forge-postgres"
}

resource "docker_container" "postgres" {
  name    = "postgres"
  image   = docker_image.postgres.image_id
  restart = "always"

  env = [
    "POSTGRES_USER=joshydavid",
    "POSTGRES_PASSWORD=${var.postgres_password}",
    "POSTGRES_DB=miniforge",
  ]

  ports {
    internal = 5432
    external = 5432
  }

  volumes {
    volume_name    = docker_volume.postgres.name
    container_path = "/var/lib/postgresql"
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