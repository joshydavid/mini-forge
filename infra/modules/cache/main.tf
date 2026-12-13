terraform {
  required_providers {
    docker = {
      source = "kreuzwerker/docker"
    }
  }
}

resource "docker_image" "redis" {
  name         = "redis:8"
  keep_locally = true
}

resource "docker_volume" "redis" {
  name = "mini-forge-redis"
}

resource "docker_container" "redis" {
  name    = "redis"
  image   = docker_image.redis.image_id
  restart = "always"

  ports {
    internal = 6379
    external = 6379
  }

  volumes {
    volume_name    = docker_volume.redis.name
    container_path = "/data"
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