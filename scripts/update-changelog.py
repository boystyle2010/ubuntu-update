#!/usr/bin/env python3
"""Tự động update CHANGELOG.md khi phát hành (dùng trong release.yml).

- `python3 scripts/update-changelog.py --version v1.1.0`
  Chuyển mục [Unreleased] thành [v1.1.0] - YYYY-MM-DD.
  Nếu [Unreleased] trống/không có nội dung, tự sinh mục mới từ git log
  kể từ tag gần nhất (nhóm theo feat/fix/chore).
- `python3 scripts/update-changelog.py --extract v1.1.0`
  In ra đúng mục của version đó (để làm release notes qua GitHub API).

Định dạng CHANGELOG theo Keep a Changelog: # Changelog, ## [Unreleased], ## [vX.Y.Z] - date.
"""
import argparse
import datetime
import re
import subprocess
import sys
from pathlib import Path

CHANGELOG = Path(__file__).resolve().parent.parent / "CHANGELOG.md"


def git_log_since_last_tag() -> list[str]:
    try:
        last = subprocess.check_output(
            ["git", "describe", "--tags", "--abbrev=0"], text=True
        ).strip()
    except subprocess.CalledProcessError:
        last = ""
    rng = f"{last}..HEAD" if last else "HEAD"
    try:
        out = subprocess.check_output(
            ["git", "log", rng, "--pretty=format:%s"], text=True
        ).strip()
    except subprocess.CalledProcessError:
        return []
    entries = []
    for line in out.splitlines():
        line = line.strip()
        if not line or line.startswith(("chore(release):", "Merge ")):
            continue
        entries.append(line)
    return entries[:30]


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--version", help="Version mới, vd: v1.1.0 (để update CHANGELOG)")
    ap.add_argument("--extract", help="Version cần lấy notes, vd: v1.1.0")
    args = ap.parse_args()

    if args.extract:
        text = CHANGELOG.read_text(encoding="utf-8")
        m = re.search(
            rf"## \[{re.escape(args.extract)}\][^\n]*\n(.*?)(?=\n## \[|\Z)",
            text, re.S,
        )
        if not m:
            print(f"Không tìm thấy mục [{args.extract}] trong CHANGELOG.md", file=sys.stderr)
            return 1
        print(m.group(1).strip())
        return 0

    if not args.version:
        ap.error("--version hoặc --extract là bắt buộc")
    version = args.version
    if not re.match(r"^v\d+\.\d+\.\d+$", version):
        print("Version phải đúng dạng vX.Y.Z", file=sys.stderr)
        return 1
    if not CHANGELOG.exists():
        print("Không tìm thấy CHANGELOG.md", file=sys.stderr)
        return 1

    text = CHANGELOG.read_text(encoding="utf-8")
    today = datetime.date.today().isoformat()
    m = re.search(r"## \[Unreleased\]\n(.*?)(?=\n## \[|\Z)", text, re.S)
    body = m.group(1).strip() if m else ""
    if not body:
        entries = git_log_since_last_tag()
        body = "### Changed\n\n" + "".join(f"- {e}\n" for e in entries) if entries else "### Changed\n\n- (Xem git log)\n"
    new_section = f"## [{version}] - {today}\n\n{body}\n"
    if m:
        # Thay [Unreleased] bằng version mới, rồi chèn lại [Unreleased] trống
        # ngay TRƯỚC version mới (sau phần intro), không phải sau tiêu đề.
        text = text[: m.start()] + "## [Unreleased]\n\n" + new_section + text[m.end():]
    else:
        text = text.rstrip() + f"\n\n{new_section}"
    CHANGELOG.write_text(text, encoding="utf-8")
    print(f"Đã update CHANGELOG: [{version}] - {today}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
