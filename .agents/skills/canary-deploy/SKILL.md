---
name: canary-deploy
description: deploy a new service version safely with a 1-replica canary
---

# Canary Deploy

Manually run the canary deployment workflow for Mini-Forge services.

> **Note**: The deployer in `backend/internal/deployer/deploy.go` does this automatically. Use these manual steps only to debug it.

- **Registry**: `<YOUR-VM-IP-ADDRESS>:5000`
- **Image format**: `<registry>/<team>/<name>:<version>` (team is lowercased with spaces as dashes)

## Steps

1. **Build**:
   ```bash
   podman build -t <YOUR-VM-IP-ADDRESS>:5000/<team>/<name>:<version> backend/services/<name>/
   ```

2. **Push**:
   ```bash
   podman push --tls-verify=false <YOUR-VM-IP-ADDRESS>:5000/<team>/<name>:<version>
   ```

3. **Canary**:
   ```bash
   helm install <name>-canary backend/charts/service/ --set name=<name>-canary --set image=<YOUR-VM-IP-ADDRESS>:5000/<team>/<name> --set tag=<version> --set replicas=1
   ```

4. **Health gate** — only promote if this succeeds:
   ```bash
   kubectl rollout status deployment/<name>-canary --timeout=120s
   ```
   If the canary fails, delete the canary and leave the stable deployment untouched — do not promote:
   ```bash
   helm uninstall <name>-canary
   ```

5. **Promote** (only after the health gate succeeds):
   ```bash
   helm upgrade --install <name> backend/charts/service/ --set name=<name> --set image=<YOUR-VM-IP-ADDRESS>:5000/<team>/<name> --set tag=<version>
   ```

6. **Cleanup**:
   ```bash
   helm uninstall <name>-canary
   ```
