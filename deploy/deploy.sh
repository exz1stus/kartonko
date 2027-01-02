#!/usr/bin/env bash
# Builds the production images on this computer, pushes them to GitHub's registry
# and starts them on the server, which only downloads them.
#   deploy/deploy.sh          build and deploy the current commit
#   deploy/deploy.sh 1a2b3c4  deploy an earlier build again, e.g. to roll back
# The server is prepared once with server-setup.sh.
set -euo pipefail
cd "$(dirname "$0")"

# Not in git, because the tunnel keeps the address of the server hidden.
SERVER=${SERVER:-$(sed -n 's/^DEPLOY_SERVER=//p' .env)}
[ -n "$SERVER" ] || { echo "Set DEPLOY_SERVER in deploy/.env, e.g. root@ADDRESS"; exit 1; }
DIR=/opt/kartonko/deploy
OWN=(backend frontend tgbot embeddings)

TAG=${1:-$(git rev-parse --short=12 HEAD)}
export TAG
[[ $TAG =~ ^[A-Za-z0-9_.-]+$ ]] || { echo "Not a valid tag: $TAG"; exit 1; }

ssh "$SERVER" "test -f $DIR/.env" || { echo "$DIR/.env is missing on the server"; exit 1; }

if [ $# -eq 0 ]; then
    [ -z "$(git status --porcelain --untracked-files=no)" ] ||
        { echo "Commit your changes first: the images are named after the commit."; exit 1; }
    gh auth token | docker login ghcr.io -u "$(gh api user --jq .login)" --password-stdin
    # One at a time, to go easy on memory.
    for service in "${OWN[@]}"; do
        docker compose -f compose.yml build "$service"
    done
    docker compose -f compose.yml push "${OWN[@]}"
fi

scp -q compose.yml nginx.conf garage.toml "$SERVER:$DIR/"
ssh "$SERVER" bash -s -- "$TAG" "$DIR" <<'EOF'
set -euo pipefail
cd "$2"
export TAG=$1
# Download first: the site stays up until the new images are there.
docker compose pull -q
# Kept in .env, so that compose commands by hand use the same images.
sed -i '/^TAG=/d' .env
echo "TAG=$TAG" >> .env
docker compose up -d --no-build --wait --wait-timeout 1200 --remove-orphans
# nginx only reads its settings when it starts.
docker compose restart nginx
docker image prune -af --filter until=336h > /dev/null
docker compose ps
EOF
echo "Deployed $TAG"
