#!/usr/bin/env bash
# Runs the tests that need a real Garage against a temporary container.
set -euo pipefail

IMAGE="${GARAGE_IMAGE:-dxflrs/garage:v2.6.0}"
TOKEN=test-token
dir=$(mktemp -d)
id=""

cleanup() {
  if [ -n "${id}" ]; then docker rm -f "${id}" >/dev/null; fi
  rm -rf "${dir}"
}
trap cleanup EXIT

cat >"${dir}/garage.toml" <<EOF
metadata_dir = "/tmp/meta"
data_dir = "/tmp/data"
db_engine = "sqlite"
replication_factor = 1
rpc_bind_addr = "[::]:3901"
rpc_public_addr = "127.0.0.1:3901"
rpc_secret = "0000000000000000000000000000000000000000000000000000000000000001"

[s3_api]
s3_region = "garage"
api_bind_addr = "[::]:3900"

[admin]
api_bind_addr = "[::]:3903"
admin_token = "${TOKEN}"
EOF
chmod 755 "${dir}"

id=$(docker run -d -p 127.0.0.1::3903 -v "${dir}/garage.toml:/etc/garage.toml:ro" "${IMAGE}" /garage server --single-node)
endpoint="http://$(docker port "${id}" 3903/tcp | head -1)"

ready=""
for _ in $(seq 30); do
  if curl -sf -o /dev/null "${endpoint}/health"; then ready=1; break; fi
  sleep 1
done
if [ -z "${ready}" ]; then
  docker logs "${id}"
  echo "Garage did not become healthy" >&2
  exit 1
fi

GARAGE_TEST_ENDPOINT="${endpoint}" GARAGE_TEST_TOKEN="${TOKEN}" \
  go test -count=1 -run '^TestGarage' "$@" ./internal/controller/...
