#!/usr/bin/env bash
# Prepares a fresh Ubuntu server for deploy.sh: Docker, swap and the firewall.
# Safe to run again:
#   ssh root@SERVER 'bash -s' < deploy/server-setup.sh
set -euo pipefail

if ! command -v docker > /dev/null; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -q
    apt-get install -yq docker.io docker-compose-v2
fi
systemctl enable --now docker

# The embeddings need more memory than a 4 GB server has left.
if [ ! -f /swapfile ]; then
    fallocate -l 4G /swapfile
    chmod 600 /swapfile
    mkswap /swapfile
fi
grep -qx /swapfile <<< "$(swapon --show=NAME --noheadings)" || swapon /swapfile
grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab

# Only SSH. The site is reached through the Cloudflare tunnel, which connects out.
ufw allow OpenSSH
ufw --force enable

install -d -m 700 /opt/kartonko/deploy
