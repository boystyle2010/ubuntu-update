#!/usr/bin/env python3
"""Check + update base images mà app đang dùng (golang, ubuntu) qua Docker Hub API.

Dùng trong: release.yml (trước khi phát hành) và check-base-images.yml (hàng tuần).

Quy tắc:
- golang: giữ suffix `-bookworm`, chỉ lên bản patch/minor mới trong cùng dòng 1.x
  (ví dụ 1.23-bookworm -> 1.23.5-bookworm). Không tự nhảy major (1.x -> 2.x).
- ubuntu: giữ LTS 24.04, chỉ lên bản 24.04.x mới nếu có (không tự nhảy 25.04/26.04).
- go.mod: đồng bộ `go 1.x` theo golang image (chỉ phần minor, ví dụ go 1.23).
- Nếu có thay đổi: sửa Dockerfile (+ go.mod) và ghi vào CHANGELOG [Unreleased].

Chạy tay:  python3 scripts/check-base-images.py --update
Xem thử:   python3 scripts/check-base-images.py --dry-run
"""
import argparse
import json
import re
import sys
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DOCKERFILE = ROOT / "Dockerfile"
GOMOD = ROOT / "go.mod"
CHANGELOG = ROOT / "CHANGELOG.md"


def hub_tags(repo: str, name_filter: str, page_size: int = 20):
    """Lấy danh sách tag từ Docker Hub API (không cần auth)."""
    url = (
        f"https://hub.docker.com/v2/repositories/library/{repo}/tags"
        f"?page_size={page_size}&name={name_filter}"
    )
    req = urllib.request.Request(url, headers={"User-Agent": "ubuntu-update-check"})
    with urllib.request.urlopen(req, timeout=30) as r:
        data = json.load(r)
    return [t["name"] for t in data.get("results", [])]


def ver_key(tag: str):
    nums = re.findall(r"\d+", tag)
    return tuple(int(n) for n in nums)


def latest_golang_bookworm(current: str) -> str:
    """current vd: 1.23-bookworm -> chỉ tìm 1.23.x-bookworm mới nhất (patch update).
    KHÔNG tự nhảy minor (1.23 -> 1.27) hay major — nhảy minor/major có thể đổi
    hành vi build, phải làm tay và test riêng. Muốn lên minor mới, sửa tay
    `FROM golang:1.27-bookworm` trong Dockerfile rồi chạy lại script."""
    m = re.match(r"(\d+)\.(\d+)(?:\.\d+)?-bookworm$", current)
    if not m:
        return current
    major, minor = int(m.group(1)), int(m.group(2))
    tags = hub_tags("golang", f"{major}.{minor}.")
    cands = [t for t in tags if re.match(rf"{major}\.{minor}(?:\.\d+)?-bookworm$", t)]
    if not cands:
        return current
    return max(cands, key=ver_key)


def latest_ubuntu_lts(current: str) -> str:
    """current vd: 24.04 -> tìm 24.04.x mới nhất, không nhảy sang 25.x/26.x."""
    tags = hub_tags("ubuntu", "24.04")
    cands = [t for t in tags if re.match(r"24\.04(?:\.\d+)?$", t)]
    if not cands:
        return current
    # "24.04" coi như 24.04.0 để so sánh
    return max(cands, key=lambda t: ver_key(t + ".0" if t == "24.04" else t))


def add_changelog_line(entry: str) -> None:
    text = CHANGELOG.read_text(encoding="utf-8") if CHANGELOG.exists() else "# Changelog\n\n## [Unreleased]\n"
    if entry in text:
        return
    if "## [Unreleased]" not in text:
        text = "# Changelog\n\n## [Unreleased]\n\n" + text
    # Chèn ngay sau dòng "## [Unreleased]"
    lines = text.splitlines(keepends=True)
    for i, line in enumerate(lines):
        if line.startswith("## [Unreleased]"):
            # Tìm chỗ chèn: sau dòng trống đầu tiên, hoặc tạo mục ### Changed
            insert_at = i + 1
            # Nếu đã có "### Base images" thì chèn sau nó
            for j in range(i + 1, len(lines)):
                if lines[j].startswith("### Base images"):
                    insert_at = j + 1
                    break
                if lines[j].startswith("## ["):
                    break
            else:
                insert_at = i + 1
            if insert_at == i + 1:
                lines.insert(insert_at, "\n### Base images\n\n")
                insert_at += 2
            lines.insert(insert_at, f"- {entry}\n")
            break
    CHANGELOG.write_text("".join(lines), encoding="utf-8")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--update", action="store_true", help="Ghi thay đổi vào Dockerfile/go.mod/CHANGELOG")
    ap.add_argument("--dry-run", action="store_true", help="Chỉ in ra, không ghi file")
    args = ap.parse_args()
    do_write = args.update and not args.dry_run

    dockerfile = DOCKERFILE.read_text(encoding="utf-8")
    changes: list[str] = []

    m_go = re.search(r"FROM golang:([^\s]+) AS build", dockerfile)
    m_ub = re.search(r"FROM ubuntu:([^\s]+)", dockerfile)
    if not m_go or not m_ub:
        print("Không tìm thấy FROM golang / FROM ubuntu trong Dockerfile", file=sys.stderr)
        return 1

    cur_go, cur_ub = m_go.group(1), m_ub.group(1)
    print(f"Hiện tại: golang:{cur_go}, ubuntu:{cur_ub}")
    try:
        new_go = latest_golang_bookworm(cur_go)
        new_ub = latest_ubuntu_lts(cur_ub)
    except Exception as e:
        print(f"Cảnh báo: không gọi được Docker Hub API ({e}) — giữ nguyên base.", file=sys.stderr)
        return 0
    print(f"Mới nhất: golang:{new_go}, ubuntu:{new_ub}")

    if new_go != cur_go:
        changes.append(f"Update golang base image {cur_go} -> {new_go}")
        dockerfile = dockerfile.replace(f"FROM golang:{cur_go} AS build", f"FROM golang:{new_go} AS build")
        # Đồng bộ go.mod: go 1.<minor> theo golang image
        gm = re.match(r"(\d+)\.(\d+)", new_go)
        if gm and GOMOD.exists():
            gomod = GOMOD.read_text(encoding="utf-8")
            new_gomod = re.sub(r"^go \d+\.\d+$", f"go {gm.group(1)}.{gm.group(2)}", gomod, flags=re.M)
            if new_gomod != gomod:
                changes.append(f"Update go.mod: go {gm.group(1)}.{gm.group(2)}")
                if do_write:
                    GOMOD.write_text(new_gomod, encoding="utf-8")
    if new_ub != cur_ub:
        changes.append(f"Update ubuntu base image {cur_ub} -> {new_ub}")
        dockerfile = dockerfile.replace(f"FROM ubuntu:{cur_ub}", f"FROM ubuntu:{new_ub}")

    if not changes:
        print("Base images đã mới nhất, không cần update.")
        return 0

    for c in changes:
        print(f" - {c}")
    if do_write:
        DOCKERFILE.write_text(dockerfile, encoding="utf-8")
        for c in changes:
            add_changelog_line(c)
        print("Đã ghi Dockerfile (+ go.mod) và CHANGELOG [Unreleased].")
    else:
        print("(dry-run: chưa ghi file, chạy với --update để ghi.)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
