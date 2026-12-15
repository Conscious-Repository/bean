"""Synthetic, offline regression test for announcements and their signed links."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
PACK = HERE.parent / "pool/vector/SYNTHETIC-survey.pack"
DIGEST = hashlib.sha256(PACK.read_bytes()).hexdigest()
TOOL = [sys.executable, "-I", "-B", HERE / "announcement.py"]
# First is Courier's example, then two events issued one second apart by
# the same throwaway key, then a minimal event with Unicode and escapes.
OTHER, ONE, TWO, MINIMAL = (json.loads(r) for r in (HERE / "events.jsonl").read_bytes().splitlines())


def encode(obj):
    return json.dumps(obj, ensure_ascii=True, separators=(",", ":")).encode() + b"\n"


def run(cmd, data=b"", refuse=False):
    p = subprocess.run(cmd, capture_output=True, input=data, timeout=30)
    if refuse:
        assert p.returncode == 1 and not p.stdout, "unexpected success or partial output"
        assert b"Traceback" not in p.stderr and any(
            line.startswith((b"refused: ", b"announcement refused: ")) for line in p.stderr.splitlines()), p.stderr
    else:
        assert p.returncode == 0, p.stderr
    return p.stdout


def preflight(root):
    tool = [sys.executable, "-I", "-B", HERE.parents[1] / "examples/pack-host/announcements.py"]
    data = PACK.read_bytes()
    (root / DIGEST).write_bytes(data)
    row = {"sha256": DIGEST, "bytes": len(data), "title": json.loads(data)["title"],
           "format": "pack/0", "download": "./" + DIGEST}
    catalog, events = root / "catalog.json", root / "events.jsonl"
    catalog.write_bytes(encode({"format": "stele-catalog/1", "packs": [row]}))
    cmd = tool + [catalog, root, "-origin", "https://a.invalid"]
    draft = json.loads(run(cmd + ["-draft", str(ONE["created_at"])]))
    assert draft == {k: ONE[k] for k in ("kind", "tags", "content", "created_at")}
    reviewed = root / "reviewed.jsonl"
    reviewed.write_bytes(encode(draft))
    check = cmd + ["-publisher", ONE["pubkey"], "-reviewed", reviewed, "-events", events]
    for bad in (b"", encode(TWO), encode(ONE)*2, encode(ONE)+encode(TWO), encode(ONE)+encode(OTHER),
                encode(MINIMAL), encode(dict(ONE, sig="0"*128))):
        events.write_bytes(bad)
        run(check, refuse=True)
    events.write_bytes(encode(ONE))
    run(check)
    run(cmd + ["-publisher", OTHER["pubkey"]] + check[len(cmd):], refuse=True)
    run([OTHER["pubkey"] if v == ONE["pubkey"] else v for v in check], refuse=True)
    reviewed.write_bytes(encode(dict(draft, tags=list(reversed(draft["tags"])))))
    run(check, refuse=True)
    reviewed.write_bytes(encode(draft))
    run([s if s != "https://a.invalid" else "https://b.invalid" for s in check], refuse=True)
    for dup in (row, dict(row, archived=True)):
        catalog.write_bytes(encode({"format": "stele-catalog/1", "packs": [row, dup]}))
        run(check, refuse=True)
    catalog.write_bytes(encode({"format": "stele-catalog/1", "packs": [row]}))
    (root / DIGEST).write_bytes(data + b" ")
    run(check, refuse=True)


def trial(root, binary, reader=None):
    def bean(*args, data=b""):
        return run([binary, "-dir", root / "log", *args], data)

    def records(typ):
        return bean("ls", "-json", "-type", typ)

    bean("init")
    for value in ("61", "65"):
        bean("add", "lab.hdl-cholesterol", value, "-unit", "mg/dL")
    bean("compare", "-pack", PACK, "-accept-pack", DIGEST, "-cohort", "female-20-29",
         "-type", "lab.hdl-cholesterol", "-save")
    comparisons = records("comparison.percentile")
    first, second = [json.loads(r)["id"] for r in comparisons.splitlines()]

    def command(mode, item, cid=first, selected=ONE):
        return TOOL + [mode, item, "-comparison", cid, "-publisher", selected["pubkey"], "-event", selected["id"]]

    def draft(event=ONE, cid=first, selected=None, refuse=False):
        path = root / "event"
        path.write_bytes(event if isinstance(event, bytes) else encode(event))
        return run(command("draft", path, cid, selected or event), comparisons, refuse)

    for bad in (dict(ONE, sig="0"*128), dict(ONE, content="changed"), dict(ONE, kind=1063.0),
                dict(ONE, created_at=True), dict(ONE, tags=ONE["tags"] + [["x", DIGEST]]),
                encode(ONE).replace(b'{"', b'{"kind":1063,"', 1), encode(ONE)*2, b" "*65537):
        draft(bad, selected=ONE, refuse=True)
    draft(dict(ONE, pubkey=OTHER["pubkey"]), selected=ONE, refuse=True)
    draft(dict(ONE, id=TWO["id"]), selected=TWO, refuse=True)
    draft(TWO, selected=ONE, refuse=True)
    draft(OTHER, selected=dict(OTHER, pubkey=ONE["pubkey"]), refuse=True)
    # The event and this other signed comparison are each valid in isolation.
    unsigned = json.loads(comparisons.splitlines()[0])
    for key in ("id", "v", "author", "nonce", "kid", "sig"):
        del unsigned[key]
    unsigned["context"]["reference"]["pack"] = "a"*64
    bean("append", data=encode(unsigned))
    wrong, = set(records("comparison.percentile").splitlines()) - set(comparisons.splitlines())
    (root / "event").write_bytes(encode(ONE))
    run(command("draft", root / "event", json.loads(wrong)["id"]), wrong, True)
    unsigned["context"]["reference"]["pack"] = DIGEST
    del unsigned["context"]["cohort"]
    bean("append", data=encode(unsigned))
    incomplete, = set(records("comparison.percentile").splitlines()) - set(comparisons.splitlines()) - {wrong}
    run(command("draft", root / "event", json.loads(incomplete)["id"]), incomplete, True)
    # With a second binary, use the actual files saved by Courier. No relay,
    # host or personal choices are involved. The same fixtures run in Bean CI.
    def kept(event):
        if reader is None:
            return draft(event)
        folder = root / "reader"
        folder.mkdir(mode=0o700, exist_ok=True)
        (folder / "choices").write_text("publisher " + event["pubkey"] + " fixture\n")
        run([reader, "-dir", folder, "find", "-file", HERE / "events.jsonl", "-keep", event["id"]])
        saved = folder / "announcements" / event["id"]
        assert json.loads(saved.read_bytes()) == event
        return run(command("draft", saved, selected=event), comparisons)

    body = kept(ONE)
    for row in (body, body, draft(ONE, second), kept(TWO), kept(MINIMAL)):
        bean("append", data=row)
    links = records("reference.announcement")
    by_pair = {}
    for line in links.splitlines():
        link = json.loads(line)
        by_pair[link["refs"][0]["id"], link["value"]["s"]] = link["id"]
    assert len(by_pair) == len(links.splitlines()) == 4
    for cid, ev in ((first, ONE), (second, ONE), (first, TWO), (first, MINIMAL)):
        output = run(command("check", by_pair[cid, ev["id"]], cid, ev), comparisons + links)
        assert b"authority" in output and b"unchecked" in output
    lid = by_pair[first, ONE["id"]]
    check = command("check", lid)
    for option, value in (("-event", TWO["id"]), ("-publisher", OTHER["pubkey"]), ("-comparison", second)):
        run(TOOL + [option, value] + check[len(TOOL):], comparisons + links, True)
    run(check, links, True)
    run(check, comparisons, True)
    run(check, comparisons + links.replace(b'bean-pack', b'bean-pick'), True)
    run(command("check", lid, second), comparisons + links, True)
    run(command("check", lid, first, TWO), comparisons + links, True)
    run(command("check", lid, first, dict(ONE, pubkey=OTHER["pubkey"])), comparisons + links, True)
    # Even an owner signature cannot make an extra target unambiguous.
    extra = json.loads(body)
    extra["refs"].append({"rel": "about", "id": second})
    extra["source"]["ref_input"][3] += "-bad"
    bean("append", data=encode(extra))
    all_links = records("reference.announcement")
    added, = set(all_links.splitlines()) - set(links.splitlines())
    run(command("check", json.loads(added)["id"]), comparisons + all_links, True)
    # Authorization cannot follow from a signature alone. A different
    # personal key signing for a different identity must not pass.
    foreign = [binary, "-dir", root / "foreign"]
    run(foreign + ["init"])
    run(foreign + ["append"], body)
    theirs = run(foreign + ["ls", "-all", "-json", "-type", "reference.announcement"])
    run(command("check", json.loads(theirs)["id"]), comparisons + theirs, True)
    bean("verify")

    def shared(name, *ids):
        dest = root / name
        bean("share", "-out", dest, "-yes", *ids)
        return {json.loads(p.read_bytes()).get("type") for p in dest.rglob("*.json")}

    assert "reference.announcement" not in shared("comparison", first)
    types = shared("link", lid)
    assert {"reference.announcement", "comparison.percentile"} <= types and "lab.hdl-cholesterol" not in types
    assert "lab.hdl-cholesterol" in shared("both", lid, first)
    bundle = root / "link"
    bean("check-bundle", bundle)
    files = [bundle / "objects" / rid[7:9] / (rid[9:] + ".json") for rid in (first, lid)]
    run(check, b"".join(f.read_bytes() + b"\n" for f in files))

    # A recipient can verify the link without the reading. Reproducing the
    # number additionally needs the reading and the pack the publisher named.
    replay = [sys.executable, "-I", "-B", HERE / "reproduce.py", "-accept-pack", DIGEST, PACK]
    missing = subprocess.run(replay + [bundle], capture_output=True, timeout=30)
    assert missing.returncode == 1 and b"is not among the records given" in missing.stdout
    bean("check-bundle", root / "both")
    assert run(replay + [root / "both"]).startswith(b"reproduced " + first[7:19].encode())


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3):
        sys.exit("usage: test_announcement.py <bean> [<bean-packs>]")
    reader = Path(sys.argv[2]).resolve() if len(sys.argv) == 3 else None
    with tempfile.TemporaryDirectory() as root:
        preflight(Path(root))
        trial(Path(root), Path(sys.argv[1]).resolve(), reader)
    if reader:
        print("Checked three Courier files, including two events for the same pack and a Unicode title.")
    print("Signed announcement, exact comparison, retry and share checks passed.")
