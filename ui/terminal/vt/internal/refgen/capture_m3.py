#!/usr/bin/env python3
"""Record clean M3 TUI sessions over a private PTY."""

from pathlib import Path
import subprocess
import sys
import tempfile

from capture_m2 import record


def main():
    dest = Path(sys.argv[1]).resolve()
    dest.mkdir(parents=True, exist_ok=True)
    only = set(sys.argv[2:])
    with tempfile.TemporaryDirectory(prefix="tango-m3-") as root:
        cwd = Path(root)
        (cwd / "sample.txt").write_text("First line\nSecond line\nThird line\n")
        git = ["git", "-C", str(cwd)]
        subprocess.run(git + ["init", "-q", "-b", "main"], check=True)
        subprocess.run(git + ["add", "sample.txt"], check=True)
        subprocess.run(git + ["-c", "user.name=Tango", "-c", "user.email=fixture@example.invalid",
                             "commit", "-qm", "Fixture"], check=True)
        (cwd / "sample.txt").write_text("First line\nEdited second line\nThird line\n")
        (cwd / "lazygit").mkdir()
        (cwd / "lazygit" / "config.yml").write_text("disableStartupPopups: true\n")
        jobs = {
            "neovim": (["nvim", "--clean", "-u", "NONE", "-i", "NONE", "-n", "sample.txt"],
                       [("kitty-down", b"\x1b[1;1B"), ("edit", b"A edit\x1b"), ("exit", b":q!\r")],
                       {"TANGO_REFGEN_KITTY": "1"}),
            "lazygit": (["lazygit", "--path", str(cwd)],
                        [("files", b"2"), ("exit", b"q")], {}),
            "btop": (["btop", "--force-utf"],
                     [("updates", b""), ("exit", b"q")], {}),
        }
        for name, (args, actions, env) in jobs.items():
            if not only or name in only:
                print(name, flush=True)
                record(args, actions, dest / f"m3_{name}.ops", cwd,
                       label="M3 reference shell", overrides=env)


if __name__ == "__main__":
    main()
