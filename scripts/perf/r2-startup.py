#!/usr/bin/env python3
"""Pair fresh process launches of the generated UI template and editor demo."""
import argparse
import os
from pathlib import Path
import platform
import re
import selectors
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]
FIRST_PRESENT = re.compile(rb"stage=uihost.first_present .*end_unix_ns=(\d+)")


def run(binary, env, case, arm, pair):
    start = time.time_ns()
    with subprocess.Popen([binary], cwd=binary.parent, env=env, stdout=subprocess.DEVNULL,
                          stderr=subprocess.PIPE) as process:
        try:
            print(f"STARTUP case={case} arm={arm} pair={pair} parent_ns={start}", flush=True)
            with selectors.DefaultSelector() as ready:
                ready.register(process.stderr, selectors.EVENT_READ)
                deadline = time.monotonic() + 20
                output = bytearray()
                while time.monotonic() < deadline and ready.select(deadline - time.monotonic()):
                    chunk = os.read(process.stderr.fileno(), 8192)
                    if not chunk:
                        break
                    output.extend(chunk)
                    match = FIRST_PRESENT.search(output)
                    if match:
                        print(output.decode(errors="replace"), end="", flush=True)
                        print(f"STARTUP_TOTAL case={case} arm={arm} pair={pair} ns={int(match[1]) - start}",
                              flush=True)
                        return
            raise RuntimeError(output.decode(errors="replace") or "first presentation trace missing")
        finally:
            if process.poll() is None:
                process.terminate()
                try:
                    process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    process.kill()


def prepare(folder, env):
    build = dict(env, GOWORK=str(ROOT / "go.work"), CGO_ENABLED="0")
    tan, editor, template = (folder / n for n in ("tan", "editor", "template"))
    subprocess.run(["go", "build", "-p", "1", "-o", tan, "./cmd/tan"], cwd=ROOT, env=build, check=True)
    subprocess.run(["go", "build", "-p", "1", "-o", editor, "./examples/editor-demo"], cwd=ROOT, env=build, check=True)
    build["GOWORK"] = "off"
    project = folder / "generated"
    subprocess.run([tan, "init", "-yes", "-template", "ui", "-local", ROOT, project],
                   env=build, check=True)
    subprocess.run(["go", "build", "-p", "1", "-o", template, "."], cwd=project, env=build, check=True)


def measure(folder, env):
    system = platform.system()
    if system == "Windows" or system == "Linux" and os.environ.get("TANGO_SURVEY_ISOLATED_DISPLAY") != "1":
        raise SystemExit("Use macOS or a private Linux display (xvfb-run, TANGO_SURVEY_ISOLATED_DISPLAY=1).")
    if system == "Linux":
        env = dict(env, GDK_BACKEND="x11", WAYLAND_DISPLAY="")
    for case, name in (("tan-init-ui", "template"), ("editor-demo", "editor")):
        for pair in range(1, 6):
            arms = [("default", ""), ("cpu", "cpu")]
            if pair % 2 == 0:
                arms.reverse()
            for arm, renderer in arms:
                run(folder / name, dict(env, TANGO_RENDERER=renderer), case, arm, pair)
                time.sleep(.4)


def main():
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--prepare", type=Path)
    mode.add_argument("--measure", type=Path)
    opts = parser.parse_args()
    env = dict(os.environ, TANGO_STARTUP_TRACE="1", TANGO_LAUNCH_BACKGROUND="1")
    if opts.prepare:
        prepare(opts.prepare.resolve(), env)
    elif opts.measure:
        measure(opts.measure.resolve(), env)
    else:
        with tempfile.TemporaryDirectory(prefix="tango-r2-startup-") as tmp:
            folder = Path(tmp)
            prepare(folder, env)
            measure(folder, env)


if __name__ == "__main__":
    main()
