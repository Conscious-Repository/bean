#!/usr/bin/env python3
"""Prepare unsigned events or check a local Stele catalog before publication.
No signing key, relay, network request or default publisher is involved.
"""
import argparse
import json
from pathlib import Path
import re
import sys

TOOLS = Path(__file__).resolve().parents[2] / "tools"
sys.path[:0] = [str(TOOLS / "compare"), str(TOOLS / "pack")]
from announcement import HEX, MAX_EVENT, Once, Refused, decode, members, require, verify_event  # noqa: E402
import check as pack  # noqa: E402

LIMIT = 16 << 20
LABEL = r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?"


def prepare(catalog, folder, origin):
    match = re.fullmatch(rf"https://{LABEL}(?:\.{LABEL})*(?::([1-9][0-9]{{0,4}}))?", origin)
    require(match and int(match[1] or 443) <= 65535, "expected a lower-case HTTPS origin without a path")
    require(catalog["format"] == "stele-catalog/1" and isinstance(catalog["packs"], list), "bad catalog")
    expected = {}
    all_digests = set()
    for row in catalog["packs"]:
        d = row["sha256"]
        require(HEX.fullmatch(d) and d not in all_digests, "invalid or duplicate catalog digest")
        all_digests.add(d)
        if "archived" in row:
            require(type(row["archived"]) is bool, "bad archive flag")
            if row["archived"]:
                continue
        title, size = row["title"], row["bytes"]
        require(row["download"] == "./" + d, "wrong download path")
        require(re.fullmatch("[ -~]{1,120}", title) and title == title.strip() and type(size) is int,
                "expected a short ASCII title and a byte count")
        with (folder / d).open("rb") as f:
            data = f.read(pack.MAX_BYTES + 1)
        p = pack.parse_pack(data)
        require((p.sha256, len(data), p["title"], p["bean"]) == (d, size, title, row["format"]),
                "catalog and pack disagree")
        tags = [["url", origin + "/" + d], ["m", "application/json"], ["x", d],
                ["ox", d], ["size", str(size)], ["t", "bean-pack"]]
        expected[d] = {"kind": 1063, "content": title, "tags": tags}
    require(0 < len(expected) <= 1000, "expected one to 1000 active packs")
    return expected


def preflight(expected, reviewed, events, publisher):
    # Validate the exact unsigned inputs independently of the signed file.
    drafts = {}
    lines = reviewed.splitlines()
    require(len(lines) == len(expected), "incomplete or duplicate draft")
    for d, raw in zip(expected, lines):
        draft = decode(raw)
        at = draft["created_at"]
        require(type(at) is int and 0 < at <= 1 << 32, "invalid draft timestamp")
        require(draft == dict(expected[d], created_at=at),
                "draft differs from the operator's catalog and origin")
        drafts[d] = draft
    # Check every line before declaring coverage. No filtering or deduplication.
    seen = set()
    for line in events.split(b"\n"):
        if not line:
            continue
        require(len(line) <= MAX_EVENT, "event exceeds 64 KiB")
        event = decode(line)
        digest = verify_event(event, publisher)
        require(digest in expected and digest not in seen, "unexpected or duplicate announcement")
        require(all(event[k] == v for k, v in drafts[digest].items()), "signed event differs from the reviewed draft")
        seen.add(digest)
    require(seen == set(expected), "missing announcement")


def read(path):
    with path.open("rb") as f:
        raw = f.read(LIMIT + 1)
    require(len(raw) <= LIMIT, "file exceeds 16 MiB")
    return raw


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("catalog", type=Path)
    parser.add_argument("folder", type=Path, help="local directory containing the files named by digest")
    parser.add_argument("-origin", action=Once, required=True)
    parser.add_argument("-publisher", action=Once, help="operator's independently confirmed public key")
    parser.add_argument("-reviewed", action=Once, type=Path, help="exact unsigned file reviewed by the operator")
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("-draft", action=Once, type=int, metavar="UNIX_TIME")
    mode.add_argument("-events", action=Once, type=Path)
    args = parser.parse_args()
    catalog = json.loads(read(args.catalog).decode("utf-8"), object_pairs_hook=members)
    expected = prepare(catalog, args.folder, args.origin)
    if args.events:
        require(args.publisher and HEX.fullmatch(args.publisher), "supply the operator's expected key")
        require(args.reviewed, "supply the reviewed draft")
        preflight(expected, read(args.reviewed), read(args.events), args.publisher)
        print("Checked %d signed announcements by %s for %s." % (len(expected), args.publisher, args.origin))
        print("Key ownership, public availability and scientific quality remain unchecked.")
    else:
        require(args.publisher is None and args.reviewed is None and 0 < args.draft <= 1 << 32, "draft takes only a timestamp")
        for event in expected.values():
            print(json.dumps(dict(event, created_at=args.draft), separators=(",", ":")))


if __name__ == "__main__":
    try:
        main()
    except Refused as err:
        sys.exit("refused: " + str(err))
    except (OSError, ValueError, TypeError, KeyError, IndexError, RecursionError, pack.Refused):
        sys.exit("refused: invalid catalog, pack or signed file")
