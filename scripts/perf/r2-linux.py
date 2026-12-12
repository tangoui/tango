#!/usr/bin/env python3
"""Run this worktree's tracked files and survey tests on tango-linux over SSH."""
import io
from pathlib import Path
import shlex
import subprocess
import sys
import tarfile

ROOT = Path(__file__).resolve().parents[2]
REMOTE = """set -eu
d=$(mktemp -d /tmp/tango-r2.XXXXXX)
trap 'python3 -c "import shutil, sys; shutil.rmtree(sys.argv[1])" "$d"' EXIT
tar -xf - -C "$d"
cd "$d/src"
export GOWORK=off GOPROXY="file://$d/modules,https://proxy.golang.org" GOMODCACHE="$d/cache"
export TANGO_LAUNCH_BACKGROUND=1 GOFLAGS=-modcacherw
go version
uptime
"""


def module_files():
    for sums in ("go.sum", "go.work.sum", "cmd/tan/go.sum"):
        yield from paths_from_sums(ROOT / sums)


def paths_from_sums(sums):
    for line in sums.read_text().splitlines():
        module, version, _ = line.split()
        escaped = "".join("!" + c.lower() if c.isupper() else c for c in module)
        for suffix in ("mod", "info", "zip"):
            yield Path(escaped) / "@v" / (version.removesuffix("/go.mod") + "." + suffix)


def snapshot():
    source = subprocess.check_output(["git", "archive", "HEAD"], cwd=ROOT)
    cache = Path(subprocess.check_output(["go", "env", "GOMODCACHE"], text=True, cwd=ROOT).strip())
    cache /= "cache/download"
    data = io.BytesIO()
    with tarfile.open(fileobj=data, mode="w") as output, tarfile.open(fileobj=io.BytesIO(source)) as archive:
        pending_files = set((ROOT / "ui").glob("perf_survey*_test.go"))
        pending_files.update((ROOT / "examples/ui-gallery").glob("perf_survey*_test.go"))
        pending_files.update((ROOT / "scripts/perf").glob("r2-*.py"))
        pending_files.update((ROOT / "scripts/perf/surveyclock").glob("*.go"))
        for item in archive:
            if item.isfile():
                path = ROOT / item.name
                if path in pending_files:
                    continue
                contents = archive.extractfile(item)
                item.name = "src/" + item.name
                output.addfile(item, contents)
        for test in sorted(pending_files):
            output.add(test, "src/" + test.relative_to(ROOT).as_posix())
        for path in sorted(set(module_files())):
            if (cache / path).is_file():
                output.add(cache / path, "modules/" + path.as_posix())
    return data.getvalue()


def main():
    if len(sys.argv) < 2:
        sys.exit("usage: r2-linux.py command [args ...]")
    command = REMOTE + shlex.join(sys.argv[1:]) + "\n"
    result = subprocess.run(
        ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=10",
         "-o", "ServerAliveCountMax=3", "tango-linux", command],
        cwd=ROOT, input=snapshot(),
    )
    sys.exit(result.returncode)


if __name__ == "__main__":
    main()
