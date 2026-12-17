#!/usr/bin/env python3
"""Exercise the app's Docker build context without pulling an image or using secrets."""

from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[2]
REQUIRED = (
    "backend/cmd/server/VERSION",
    "backend/resources/model-pricing/model_prices_and_context_window.json",
    "frontend/package.json",
    "frontend/src/App.vue",
    "docs/legal/admin-compliance.zh.md",
    "third_party/infinite-canvas/web/bun.lock",
    "third_party/infinite-canvas/VERSION",
    "third_party/infinite-canvas/CHANGELOG.md",
    "deploy/docker-entrypoint.sh",
)
EXCLUDED = (
    ".tmp/profile.bin",
    ".playwright-mcp/screenshot.png",
    "outputs/rehearsal.json",
    "deploy/loadtest/results/audit.ndjson",
    "deploy/monitoring/secrets/local-key.pem",
    "backend/privatefile-linux.test.exe",
    "backend/data/pgdata/PG_VERSION",
    "docs/ui-acceptance/workspace/evidence.zip",
    "frontend/node_modules/tool/index.js",
    "frontend/.site-concurrency-build/assets/old.js",
    "frontend/.env.local",
    "third_party/infinite-canvas/web/node_modules/tool/index.js",
    "third_party/infinite-canvas/docs/local.log",
)


def main() -> None:
    with tempfile.TemporaryDirectory(prefix="modurelay-context-") as tmp:
        base = Path(tmp)
        context = base / "context"
        context.mkdir()
        for name in REQUIRED + EXCLUDED:
            path = context / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text("fixture\n", encoding="utf-8")
        shutil.copyfile(ROOT / ".dockerignore", context / ".dockerignore")
        out = base / "out"
        subprocess.run(
            ["docker", "buildx", "build", "--network=none", "--pull=false", "--progress=plain",
             "--output", f"type=local,dest={out}", "-f", "-", str(context)],
            input="FROM scratch\nCOPY . /payload/\n", text=True, check=True, timeout=90,
        )
        missing = [name for name in REQUIRED if not (out / "payload" / name).is_file()]
        leaked = [name for name in EXCLUDED if (out / "payload" / name).exists()]
        if missing or leaked:
            raise SystemExit(f"build context contract failed: missing={missing}, leaked={leaked}")
        print("Docker context keeps runtime sources and excludes local artifacts")


if __name__ == "__main__":
    main()
