---
name: helm-chart
description: deploy services with the helm service chart
---

# Helm Service Chart

Deploy, inspect, and uninstall Mini-Forge services using the Helm chart.

- **Chart path**: `backend/charts/service/`
- **Values file**: `backend/charts/service/values.yaml`
- **Overrides vs defaults**: The deployer overrides `name`, `image`, and `tag` with `--set` on every deploy, so the values in `values.yaml` are only defaults.
- **Required keys**: `values.yaml` must keep `name`, `image`, `tag`, `replicas`, and `port` — the template reads all of them.
- **Image pull policy**: `imagePullPolicy` is `IfNotPresent`, so `k3s` pulls only if the node does not already have that tag.
- **Immutability rule**: Never edit the rendered deployment directly with `kubectl`; change the chart or the `--set` values instead.

## Commands

- **Deploy**:
  ```bash
  helm upgrade --install <name> backend/charts/service/ --set name=<name> --set image=<YOUR-VM-IP-ADDRESS>:5000/<team>/<name> --set tag=<version> --set replicas=1
  ```

- **Check status**:
  ```bash
  helm list
  helm status <name>
  kubectl rollout status deployment/<name>
  ```

- **Uninstall**:
  ```bash
  helm uninstall <name>
  ```
