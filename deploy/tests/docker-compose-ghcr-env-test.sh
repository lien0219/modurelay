#!/bin/sh
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$repo_root"

python3 - <<'PY'
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

keys = ("UPDATE_GHCR_USERNAME", "UPDATE_GHCR_TOKEN")
fixtures = {
    "POSTGRES_PASSWORD": "compose-test-password",
    "DATABASE_HOST": "postgres",
    "DATABASE_PASSWORD": "compose-test-password",
    "REDIS_HOST": "redis",
    "SERVER_FRONTEND_URL": "https://example.test",
    "JWT_SECRET": "compose-test-jwt-secret",
    "TOTP_ENCRYPTION_KEY": "compose-test-totp-key",
    "SECURITY_URL_ALLOWLIST_UPSTREAM_HOSTS": "api.example.test",
}

for sample in (".env.example", "production.env.example"):
    lines = (Path("deploy") / sample).read_text().splitlines()
    for key in keys:
        assert [line for line in lines if line.startswith(key + "=")] == [key + "="], \
            f"{sample} must leave {key} empty by default"

with tempfile.TemporaryDirectory(prefix="modurelay-ghcr-compose-") as directory:
    temp = Path(directory)
    for filename in (
        "docker-compose.yml",
        "docker-compose.local.yml",
        "docker-compose.standalone.yml",
        "docker-compose.dev.yml",
        "docker-compose.prod.yml",
    ):
        compose = temp / filename
        shutil.copyfile(Path("deploy") / filename, compose)
        for username, token in ((None, None), ("", ""), ("fixture-user", "fixture-token"),
                                ("fixture-user", ""), ("", "fixture-token")):
            values = dict(fixtures)
            for key, value in zip(keys, (username, token)):
                if value is not None:
                    values[key] = value
            # Copying the Compose file isolates its env_file from the real deploy/.env.
            env_file = temp / ".env"
            env_file.write_text("".join(f"{key}={value}\n" for key, value in values.items()))
            env = dict(os.environ)
            for key in (*fixtures, *keys):
                env.pop(key, None)
            result = subprocess.run(
                ["docker", "compose", "--env-file", str(env_file), "-f", str(compose),
                 "config", "--format", "json"],
                env=env, check=True, capture_output=True, text=True,
            )
            services = json.loads(result.stdout)["services"]
            app = "modurelay" if filename == "docker-compose.prod.yml" else "sub2api"
            for key, value in zip(keys, (username, token)):
                actual = services[app]["environment"].get(key, "")
                assert actual == (value or ""), f"{filename}: incorrect {key} forwarding"
                for name, service in services.items():
                    if name != app:
                        assert key not in service.get("environment", {}), \
                            f"{filename}: {key} must only reach the application"

print("docker compose GHCR environment test passed (5 templates, 5 credential cases)")
PY
