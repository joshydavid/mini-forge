---
name: k8s-ops
description: check and debug services running in k3s with kubectl
---

# Kubernetes Operations (`k3s` on VM)

Check and debug Mini-Forge services running in Kubernetes.

- **Cluster**: Single-node `k3s` running on the VM, with local image registry at `<YOUR-VM-IP-ADDRESS>:5000`.
- **Execution environment**: `kubectl` runs on the VM, **not** on the Mac.
- **Output rule**: After any `kubectl` command, explain what the output means in one line.

## Common Commands

- **List pods**:
  ```bash
  kubectl get pods
  ```
- **Watch a pod**:
  ```bash
  kubectl get pods -w
  ```
- **Describe a pod**:
  ```bash
  kubectl describe pod <pod-name>
  ```
- **Logs**:
  ```bash
  kubectl logs <pod-name>
  ```
- **Deployments**:
  ```bash
  kubectl get deployments
  kubectl rollout status deployment/<name>
  ```
- **Services & endpoints**:
  ```bash
  kubectl get services
  kubectl get endpoints <service>
  ```
- **Port-forward** (use `--address 0.0.0.0` to reach it from the Mac):
  ```bash
  kubectl port-forward deployment/<name> 8081:8080
  ```
  Reachable from the Mac:
  ```bash
  kubectl port-forward --address 0.0.0.0 deployment/<name> 8081:8080
  ```

## Troubleshooting

- **`Pending`**: Scheduling or resources issue.
- **`CrashLoopBackOff`**: The app crashes on start.
- **`ImagePullBackOff`**: The image or tag is wrong.
- **`Error` on a terminating pod**: Usually just shutdown, not the new version failing.
- **Never delete a pod to fix it** — delete the deployment if it must go for good:
  ```bash
  kubectl delete deployment <name>
  ```
