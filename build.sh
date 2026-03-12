#!/usr/bin/env bash
set -euo pipefail

# Full bootstrap + deploy script for a fresh Ubuntu machine.
# Usage:
#   ./build.sh
#   ./build.sh --prune
#   ./build.sh --force-env

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

PRUNE_FIRST=0
FORCE_ENV=0

for arg in "$@"; do
  case "$arg" in
    --prune)
      PRUNE_FIRST=1
      ;;
    --force-env)
      FORCE_ENV=1
      ;;
    -h|--help)
      cat <<'EOF'
Usage: ./build.sh [options]

Options:
  --prune      Run aggressive Docker cleanup before build.
  --force-env  Overwrite existing .env with fresh values.
  -h, --help   Show this help.
EOF
      exit 0
      ;;
    *)
      echo "Unknown option: $arg"
      exit 1
      ;;
  esac
done

log() {
  printf '\n[%s] %s\n' "$(date +'%Y-%m-%d %H:%M:%S')" "$*"
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1
}

run_sudo() {
  if need_cmd sudo; then
    sudo "$@"
  else
    "$@"
  fi
}

is_ubuntu() {
  [[ -f /etc/os-release ]] && grep -qi 'ubuntu' /etc/os-release
}

ensure_ubuntu() {
  if ! is_ubuntu; then
    echo "This script currently supports Ubuntu only."
    exit 1
  fi
}

install_docker_engine() {
  log "Installing Docker Engine + Compose plugin"
  run_sudo apt-get update -y
  run_sudo apt-get install -y ca-certificates curl gnupg lsb-release

  run_sudo install -m 0755 -d /etc/apt/keyrings
  if [[ ! -f /etc/apt/keyrings/docker.gpg ]]; then
    curl -fsSL https://download.docker.com/linux/ubuntu/gpg | run_sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
    run_sudo chmod a+r /etc/apt/keyrings/docker.gpg
  fi

  local arch codename
  arch="$(dpkg --print-architecture)"
  codename="$(. /etc/os-release && echo "$VERSION_CODENAME")"
  echo "deb [arch=${arch} signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu ${codename} stable" |
    run_sudo tee /etc/apt/sources.list.d/docker.list >/dev/null

  run_sudo apt-get update -y
  run_sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

  # Let the current user run docker without sudo
  run_sudo usermod -aG docker "${USER:-$(whoami)}" || true
}

ensure_docker_running() {
  log "Ensuring Docker daemon is running"
  run_sudo systemctl enable docker >/dev/null 2>&1 || true
  run_sudo systemctl start docker
}

ensure_compose_available() {
  if docker compose version >/dev/null 2>&1; then
    return
  fi

  if need_cmd docker-compose; then
    return
  fi

  log "Docker Compose missing, trying to install plugin"
  run_sudo apt-get update -y
  run_sudo apt-get install -y docker-compose-plugin || true

  if docker compose version >/dev/null 2>&1; then
    return
  fi

  log "Compose plugin unavailable, installing legacy docker-compose"
  run_sudo apt-get install -y docker-compose
}

compose() {
  if docker compose version >/dev/null 2>&1; then
    docker compose "$@"
  else
    docker-compose "$@"
  fi
}

generate_secret() {
  if need_cmd openssl; then
    openssl rand -hex 48
  else
    head -c 48 /dev/urandom | base64 | tr -d '\n' | cut -c1-64
  fi
}

write_env_file() {
  local env_file="${SCRIPT_DIR}/.env"

  if [[ -f "$env_file" && "$FORCE_ENV" -eq 0 ]]; then
    log ".env already exists, keeping current values"
    return
  fi

  log "Creating .env file"
  local jwt_secret
  jwt_secret="$(generate_secret)"

  cat >"$env_file" <<EOF
JWT_SECRET=${jwt_secret}
MONGO_ROOT_USER=admin
MONGO_ROOT_PASS=secret
EOF

  chmod 600 "$env_file"
}

warn_for_port_conflicts() {
  if need_cmd ss; then
    local port
    for port in 27017 6969 6968; do
      if ss -ltn "( sport = :${port} )" | tail -n +2 | grep -q .; then
        log "WARNING: Port ${port} is already in use. Containers binding to it will fail."
      fi
    done
  fi
}

cleanup_if_requested() {
  if [[ "$PRUNE_FIRST" -eq 1 ]]; then
    log "Running Docker cleanup (--prune)"
    docker builder prune -af || true
    docker system prune -af --volumes || true
    run_sudo apt-get clean || true
  fi
}

deploy_stack() {
  log "Building and starting stack"
  compose down --remove-orphans || true
  compose up --build -d
}

show_status() {
  log "Container status"
  compose ps

  log "Waiting for services to become healthy (up to 90s)..."
  local retries=18
  local all_up=0
  while (( retries > 0 )); do
    local go_ok=0 py_ok=0
    curl -fsS --max-time 3 http://localhost:6969/health >/dev/null 2>&1 && go_ok=1
    curl -fsS --max-time 3 http://localhost:6968/health >/dev/null 2>&1 && py_ok=1
    if (( go_ok && py_ok )); then
      all_up=1
      break
    fi
    retries=$((retries - 1))
    sleep 5
  done

  if (( all_up )); then
    echo "Go API:    OK  (http://localhost:6969)"
    echo "Python API: OK  (http://localhost:6968)"
  else
    echo "Some services are not healthy yet. Check logs:"
    echo "  docker compose logs --tail 50"
    compose ps
  fi
}

main() {
  ensure_ubuntu

  # Install basic tools needed by this script
  if ! need_cmd curl || ! need_cmd git; then
    log "Installing basic prerequisites (curl, git)"
    run_sudo apt-get update -y
    run_sudo apt-get install -y curl git
  fi

  if ! need_cmd docker; then
    install_docker_engine
    log "Docker was just installed. If 'docker' fails with permission errors,"
    log "run: newgrp docker   OR log out and log back in, then re-run this script."
  fi

  ensure_docker_running
  ensure_compose_available
  write_env_file
  warn_for_port_conflicts
  cleanup_if_requested
  deploy_stack
  show_status

  log "Deployment completed"
  echo "If Docker was just installed, you may need to re-login for non-sudo docker usage."
}

main
