#!/usr/bin/env python3
"""Run a macOS timing command only while 1-minute load stays under six."""
import argparse
from datetime import datetime, timezone
import os
from pathlib import Path
import platform
import signal
import subprocess
import tempfile
import time


def wait_for_load(deadline):
    while time.monotonic() < deadline:
        load = os.getloadavg()[0]
        print(datetime.now(timezone.utc).isoformat(), f"load1={load:.2f}", flush=True)
        if load < 6:
            return True
        time.sleep(5)
    return False


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--wait", type=float, default=1200)
    parser.add_argument("output", type=Path)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    opts = parser.parse_args()
    if platform.system() != "Darwin" or not opts.command:
        parser.error("run on macOS with an output filename and command")
    deadline = time.monotonic() + opts.wait
    with tempfile.TemporaryFile() as log:
        if not wait_for_load(deadline):
            return 75
        env = dict(os.environ, TANGO_LAUNCH_BACKGROUND="1")
        with subprocess.Popen(opts.command, stdout=log, stderr=subprocess.STDOUT,
                              env=env, start_new_session=True) as command:
            while command.poll() is None:
                if os.getloadavg()[0] >= 6:
                    os.killpg(command.pid, signal.SIGTERM)
                    command.wait()
                    print("discarded because macOS load reached six", flush=True)
                    return 75
                time.sleep(.25)
        if os.getloadavg()[0] >= 6:
            print("discarded because macOS load reached six at completion", flush=True)
            return 75
        log.seek(0)
        with opts.output.open("ab") as output:
            while chunk := log.read(65536):
                output.write(chunk)
        return command.returncode


if __name__ == "__main__":
    raise SystemExit(main())
