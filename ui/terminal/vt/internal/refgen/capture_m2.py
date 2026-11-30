#!/usr/bin/env python3
"""Record the seven M2 applications over a private Linux PTY."""

import base64
import errno
import fcntl
import json
import os
from pathlib import Path
import pty
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time


def record(args, actions, dest, cwd, label="M2 reference shell", overrides=None):
    env = dict(os.environ, TERM="xterm-256color", LC_ALL="C.UTF-8",
               MANPAGER="less", MANWIDTH="80", LESSHISTFILE="-",
               XDG_CONFIG_HOME=str(cwd), TMPDIR=str(cwd))
    env.update(overrides or {})
    operations = [{"write": label + "\r\n"}]
    bridge = subprocess.Popen(
        ["node", str(Path(__file__).with_name("reply.mjs"))],
        text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=env)

    def ask(command):
        bridge.stdin.write(json.dumps(command) + "\n")
        bridge.stdin.flush()
        return base64.b64decode(json.loads(bridge.stdout.readline()))

    ask(operations[0])
    gate_in, gate_out = os.pipe()
    pid, fd = pty.fork()
    if pid == 0:
        os.close(gate_out)
        os.read(gate_in, 1)
        os.close(gate_in)
        os.chdir(cwd)
        os.execvpe(args[0], args, env)
    os.close(gate_in)

    def winsize(width, height):
        fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", height, width, 0, 0))

    def drain():
        end = time.monotonic() + 2
        while time.monotonic() < end and select.select([fd], [], [], 0.25)[0]:
            try:
                data = os.read(fd, 16384)
            except OSError as error:
                if error.errno == errno.EIO:
                    return
                raise
            if not data:
                return
            op = {"writeBase64": base64.b64encode(data).decode()}
            operations.append(op)
            if reply := ask(op):
                try:
                    os.write(fd, reply)
                except OSError as error:
                    if error.errno != errno.EIO:
                        raise

    try:
        winsize(80, 24)
        os.write(gate_out, b"1")
        os.close(gate_out)
        drain()
        operations.append({"checkpoint": "ready"})
        for name, action in actions:
            if isinstance(action, tuple):
                winsize(*action)
                op = {"resize": list(action)}
                ask(op)
                operations.append(op)
            else:
                if action:
                    os.write(fd, action)
                else:
                    time.sleep(0.4)
                operations.append({"inputBase64": base64.b64encode(action).decode()})
            drain()
            operations.append({"checkpoint": name})
        deadline = time.monotonic() + 2
        while time.monotonic() < deadline:
            result, status = os.waitpid(pid, os.WNOHANG)
            if result:
                pid = None
                if status != 0:
                    tail = b"".join(base64.b64decode(op["writeBase64"]) for op in operations
                                    if "writeBase64" in op)[-1024:]
                    raise RuntimeError(f"{args[0]} exited with status {status}: {tail!r}")
                break
            time.sleep(0.05)
        if pid is not None:
            raise RuntimeError(args[0] + " did not exit")
    finally:
        if pid is not None:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)
        os.close(fd)
        bridge.stdin.close()
        bridge.wait(timeout=3)
    dest.write_text(json.dumps(operations, indent=2) + "\n")


def main():
    dest = Path(sys.argv[1]).resolve()
    dest.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="tango-m2-") as root:
        cwd = Path(root)
        (cwd / "sample.txt").write_text("".join(
            f"Line {n:02d} · Tango terminal compatibility\n" for n in range(1, 69)))
        (cwd / "tango.1").write_text(
            ".TH TANGO 1\n.SH NAME\ntango \\- terminal compatibility fixture\n"
            + "".join(f".PP\nLine {n:02d} Tango terminal text.\n" for n in range(1, 55)))
        (cwd / "tmux.conf").write_text(
            "set -g default-command 'exec cat'\nset -g status off\n")
        jobs = {
            "vim": (["vim", "-Nu", "NONE", "-i", "NONE", "-n", "sample.txt"],
                    [("edit", b"jA edit\x1bu"), ("resize", (72, 24)), ("exit", b":q!\r")]),
            "htop": (["htop", "--readonly", "-d", "3"],
                     [("sort", b"P"), ("refresh", b""), ("exit", b"q")]),
            "tmux": (["tmux", "-L", "tango-m2", "-f", "tmux.conf", "new", "-n", "capture", "exec cat"],
                     [("split", b"\x02%"), ("resize", (72, 24)), ("exit", b"\x02d")]),
            "less": (["less", "-N", "sample.txt"],
                     [("page", b" "), ("search", b"/Line 42\r"), ("exit", b"q")]),
            "man": (["man", "-l", "tango.1"], [("page", b" "), ("exit", b"q")]),
            "nano": (["nano", "-I", "sample.txt"],
                     [("edit", b"edit"), ("position", b"\x03"), ("exit", b"\x18n")]),
            "top": (["top", "-d", "1"], [("toggle", b"1"), ("refresh", b""), ("exit", b"q")]),
        }
        only = set(sys.argv[2:])
        for name, (args, actions) in jobs.items():
            if not only or name in only:
                print(name, flush=True)
                try:
                    record(args, actions, dest / f"m2_{name}.ops", cwd)
                finally:
                    if name == "tmux":
                        subprocess.run(["tmux", "-L", "tango-m2", "kill-server"],
                                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


if __name__ == "__main__":
    main()
