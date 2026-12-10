# Toolchain (Windows 11 + WSL2)

All development runs inside **WSL2 Ubuntu**. Docker Desktop stays on Windows and is shared into WSL.
Why: kubebuilder ships no Windows binary and its generated Makefile assumes bash.

| Tool        | Minimum | Installed (2026-12-10) | Used for |
|-------------|---------|---------------------------------------------|----------|
| Go          | 1.24    | 1.27.5 | operator, MCP server, sample app |
| kubebuilder | 4.0     | 4.16.0 | scaffolding the operator (M2) |
| kind        | 0.27    | 0.33.0 | debugging the cluster Terraform creates |
| kubectl     | 1.30    | 1.36.1 (from Docker Desktop) | talking to the cluster |
| helm        | 3.12    | 3.22.2 | inspecting releases (Terraform installs charts itself) |
| terraform   | 1.6     | 1.17.3 | /infra (M1) |
| make        | 4.0     | 4.3 | Makefile targets |
| docker      | 24.0    | 29.10.1 | Docker Desktop, WSL 2 engine |

## 1. Windows side (PowerShell as Administrator)

```powershell
wsl --install -d Ubuntu-24.04   # if it errors, run `wsl --update` first; reboot when asked
```

Then Docker Desktop → Settings → Resources → WSL integration → enable **Ubuntu-24.04** → Apply & restart.

## 2. Inside Ubuntu

```bash
sudo apt-get update && sudo apt-get install -y make git curl wget gnupg lsb-release

# Go: latest stable from go.dev
GO_VERSION=$(curl -s 'https://go.dev/VERSION?m=text' | head -1)
curl -LO "https://go.dev/dl/${GO_VERSION}.linux-amd64.tar.gz"
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf "${GO_VERSION}.linux-amd64.tar.gz" && rm "${GO_VERSION}.linux-amd64.tar.gz"
# ~/.profile, not ~/.bashrc: Ubuntu's .bashrc returns early for non-interactive shells (scripts, make)
echo 'export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin' >> ~/.profile && source ~/.profile

# kubebuilder (official download URL)
curl -L -o kubebuilder "https://go.kubebuilder.io/dl/latest/$(go env GOOS)/$(go env GOARCH)"
chmod +x kubebuilder && sudo mv kubebuilder /usr/local/bin/

# kind
go install sigs.k8s.io/kind@latest

# kubectl: Docker Desktop's WSL integration already links its own into /usr/local/bin.
# Don't install over it: that link points into Docker Desktop and is recreated on restart.

# helm
curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# terraform (HashiCorp apt repo)
wget -O- https://apt.releases.hashicorp.com/gpg | sudo gpg --dearmor -o /usr/share/keyrings/hashicorp-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/hashicorp-archive-keyring.gpg] https://apt.releases.hashicorp.com $(lsb_release -cs) main" \
  | sudo tee /etc/apt/sources.list.d/hashicorp.list
sudo apt-get update && sudo apt-get install -y terraform
```

## 3. Verify

```bash
cd /mnt/c/Users/YASHWANTH/Documents/Workspace/kube-autopilot
make test
```

Every line should start with `ok`.
