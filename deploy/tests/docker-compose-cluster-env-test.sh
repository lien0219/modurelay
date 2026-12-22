#!/bin/sh
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$repo_root"

python3 - <<'PY'
import json
import os
from pathlib import Path
import subprocess
import tempfile

expected = {
    "REDIS_MODE": "cluster",
    "REDIS_CLUSTER_ADDRS": "redis-0:6379,redis-1:6379,redis-2:6379",
    "DATABASE_READ_REPLICA_ENABLED": "true",
    "DATABASE_READ_REPLICA_HOST": "postgres-read",
    "DATABASE_READ_REPLICA_PORT": "5433",
    "DATABASE_READ_REPLICA_USER": "reporter",
    "DATABASE_READ_REPLICA_PASSWORD": "test-read-password",
    "DATABASE_READ_REPLICA_DBNAME": "sub2api",
    "DATABASE_READ_REPLICA_SSLMODE": "require",
    "DATABASE_READ_REPLICA_MAX_OPEN_CONNS": "20",
    "DATABASE_READ_REPLICA_MAX_IDLE_CONNS": "5",
    "DATABASE_READ_REPLICA_CONNECT_TIMEOUT_SECONDS": "4",
    "OPS_METRICS_ENABLED": "true",
    "OPS_METRICS_TOKEN": "test-metrics-token",
}
cluster_profile = dict(
    line.split("=", 1)
    for line in Path("deploy/kubernetes/app/cluster/cluster.env.example").read_text(encoding="utf-8").splitlines()
    if line and not line.startswith("#")
)
adaptive = {
    "GATEWAY_REQUEST_BODY_MEMORY_BUDGET_BYTES": "2147483648",
    "GATEWAY_ADMISSION_DISPATCH_POLICY": "fixed",
    "GATEWAY_ADMISSION_DISPATCH_MAX_OUTSTANDING": "480",
    "GATEWAY_ADMISSION_DISPATCH_TARGET_MS": "125",
    "BILLING_INFLIGHT_RESERVATION_ADMISSION_POOL_MAX_OPEN_CONNS": "6",
    "GATEWAY_ADMISSION_DISPATCH_QUEUE_WAIT_MS": "499",
    "GATEWAY_ADMISSION_USER_SLOT_QUEUE_WAIT_MS": "299",
    "BILLING_INFLIGHT_RESERVATION_ELIGIBILITY_QUEUE_WAIT_MS": "499",
    "BILLING_INFLIGHT_RESERVATION_HOLD_QUEUE_WAIT_MS": "499",
    "BILLING_INFLIGHT_RESERVATION_ADMISSION_QUEUE_BUDGET_MS": "999",
    "GATEWAY_ADMISSION_ADAPTIVE_USER_SLOT_BATCH_ENABLED": "true",
    "BILLING_INFLIGHT_RESERVATION_ADAPTIVE_BATCH_ENABLED": "true",
    "GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT": "256",
    "GATEWAY_ADMISSION_BURST_USER_INSTANCE_LIMIT": "192",
}
for path in sorted(Path("deploy").glob("docker-compose*.yml")):
    env = dict(os.environ, POSTGRES_PASSWORD="test-password", DATABASE_HOST="postgres-write",
               DATABASE_PASSWORD="test-password", JWT_SECRET="test-jwt-secret",
               TOTP_ENCRYPTION_KEY="test-totp-key", SERVER_FRONTEND_URL="https://example.com",
               SECURITY_URL_ALLOWLIST_UPSTREAM_HOSTS="api.openai.com", **expected)
    # Cluster bootstrap addresses must suffice without a standalone REDIS_HOST.
    env.pop("REDIS_HOST", None)
    check = dict(expected)
    standalone = path.name == "docker-compose.standalone.yml"
    prod = path.name == "docker-compose.prod.yml"
    if standalone:
        check.update(cluster_profile, SKIP_SETUP="true", MODURELAY_IMAGE="example.invalid/modurelay:test")
        check.update(adaptive)
        env.update(check)
    elif prod:
        check.update(adaptive)
    # Use an isolated fixture instead of an operator's .env. The production
    # service's env_file (not CLI interpolation) supplies the new switches.
    with tempfile.TemporaryDirectory(prefix="modurelay-compose-test-") as directory:
        config = Path(directory) / path.name
        config.write_text(path.read_text(encoding="utf-8"), encoding="utf-8")
        (Path(directory) / ".env").write_text("".join(f"{k}={v}\n" for k, v in adaptive.items()) if prod else "")
        cli_env = Path(directory) / "compose-cli.env"
        cli_env.write_text("")
        rendered = subprocess.run(
            ["docker", "compose", "--env-file", str(cli_env), "-f", str(config),
             "config", "--format", "json"],
            env=env, capture_output=True, text=True,
        )
    assert rendered.returncode == 0, f"{path}: {rendered.stderr}"
    services = json.loads(rendered.stdout)["services"]
    app = services.get("sub2api", services.get("modurelay"))
    if standalone:
        assert app["image"] == check.pop("MODURELAY_IMAGE")
    actual = app["environment"]
    for key, value in check.items():
        assert actual.get(key) == value, f"{path}: {key} not passed to application"
print("docker compose cluster environment test passed")
PY
