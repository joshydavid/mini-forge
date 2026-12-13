terraform {
  required_providers {
    docker = {
      source = "kreuzwerker/docker"
    }
  }
}

resource "docker_image" "registry" {
  name         = "registry:2"
  keep_locally = true
}

resource "docker_volume" "registry" {
  name = "mini-forge-registry"
}

resource "docker_container" "registry" {
  name    = "registry"
  image   = docker_image.registry.image_id
  restart = "always"

  ports {
    internal = 5000
    external = 5000
  }

  volumes {
    volume_name    = docker_volume.registry.name
    container_path = "/var/lib/registry"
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