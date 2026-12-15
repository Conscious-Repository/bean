#!/usr/bin/env python3
"""Keep or check the link between a saved pack comparison and one signed announcement.

Read signed Bean records as JSON lines from stdin. Draft emits one unsigned
record for review. Only the person signs, separately, with bean append.
Check takes the full id of that signed record. See docs/EXTERNAL-PACKS.md.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE), str(HERE.parent / "second")]
import beanverify  # noqa: E402

HEX = re.compile("[0-9a-f]{64}")
MAX_EVENT = 64 << 10
SYSTEM = "bean-announcement"
TYPE = "reference.announcement"


class Refused(ValueError):
    """Only fixed diagnostics reach the terminal."""


def require(ok, reason):
    if not ok:
        raise Refused(reason)


class Once(argparse.Action):
    """Keep a choice explicit even when arguments came from several places."""
    def __call__(self, parser, namespace, values, option_string=None):
        require(getattr(namespace, self.dest) is None, "repeated option -" + self.dest)
        setattr(namespace, self.dest, values)


def members(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs), "duplicate JSON field")
    return result


def decode(raw):
    # Nostr integers are written as digits. Do not accept floats or -0.
    def integer(text):
        require(text.isascii() and text.isdigit() and len(text) <= 16, "invalid integer")
        return int(text)

    return json.loads(raw.decode("utf-8"), object_pairs_hook=members,
                      parse_int=integer, parse_constant=integer, parse_float=integer)


def verify_event(event, publisher):
    """Return the one pack digest the expected key signed, or refuse."""
    require(isinstance(event, dict) and set(event) == {
        "id", "pubkey", "sig", "kind", "created_at", "tags", "content"
    }, "expected one complete event")
    require(all(isinstance(event[k], str) for k in ("id", "pubkey", "sig", "content"))
            and HEX.fullmatch(publisher) and event["pubkey"] == publisher, "unexpected publisher or event text")
    at, tags = event["created_at"], event["tags"]
    require(type(at) is int and 0 <= at <= 1 << 32 and type(event["kind"]) is int and event["kind"] == 1063,
            "expected kind 1063 and a whole timestamp")
    require(isinstance(tags, list) and all(isinstance(t, list) and all(isinstance(s, str) for s in t)
                                          for t in tags), "invalid tags")
    xs = [t for t in tags if t and t[0] == "x"]
    require(len(xs) == 1 and len(xs[0]) == 2 and HEX.fullmatch(xs[0][1])
            and ["t", "bean-pack"] in tags, "expected one pack digest and the bean-pack tag")
    # NIP-01 commits to an array, independently of Bean's canonical record.
    data = [0, publisher, at, 1063, tags, event["content"]]
    raw = json.dumps(data, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    require(len(json.dumps(event, ensure_ascii=False, separators=(",", ":")).encode("utf-8")) <= MAX_EVENT,
            "event exceeds 64 KiB")
    digest = hashlib.sha256(raw).digest()
    require(event["id"] == digest.hex(), "wrong Nostr event id")
    require(re.fullmatch("[0-9a-f]{128}", event["sig"]) and beanverify.schnorr_verify(
        digest, bytes.fromhex(publisher), bytes.fromhex(event["sig"])), "invalid publisher signature")
    return xs[0][1]


def read_records(stream, wanted):
    """Only the two exact ids can participate. Ignore unrelated records."""
    found = {}
    while raw := stream.readline(beanverify.MIB + 2):
        raw = raw.rstrip(b"\r\n")
        require(len(raw) <= beanverify.MIB, "oversize record")
        row = json.loads(raw)
        rid = row.get("id") if isinstance(row, dict) else None
        if rid not in wanted:
            continue
        require(rid not in found, "duplicate requested record")
        _, unknown = beanverify.check_file("objects/%s/%s.json" % (rid[7:9], rid[9:]), raw)
        require(not unknown, "unsupported record version")
        found[rid] = row
    require(set(found) == wanted, "missing comparison or signed link. Never substitute another record")
    return found


def link_body(claim, event, publisher, event_id):
    # Share the claim format with the independent calculation verifier.
    import reproduce
    require(claim["type"] == "comparison.percentile", "expected a percentile comparison")
    reproduce.check_pack_shape(claim)
    ctx = claim["context"]
    require(ctx["method"]["id"] == "weighted-percentile" and ctx["method"]["version"] in ("1", "2"),
            "expected a pack comparison")
    percentile = ctx["result"]["percentile"]
    require(reproduce.is_number(percentile) and 0 <= percentile <= 100 and isinstance(ctx["caveats"], list)
            and reproduce.is_number(claim["value"]["n"]) and claim["value"] == {"n": percentile, "unit": "{percentile}"},
            "expected a percentile value and comparison caveats")
    require(claim["refs"] == [{"rel": "about", "id": ctx["reading"]}], "comparison must name one reading")
    digest = verify_event(event, publisher)
    require(event["id"] == event_id, "different event from the one chosen")
    require(ctx["reference"]["pack"] == digest, "the announcement names a different pack")
    return {"type": TYPE, "subject": claim["subject"], "times": {"observed": None},
            "value": {"s": event_id}, "context": {"announcement": event},
            "refs": [{"rel": "about", "id": claim["id"]}]}


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("mode", choices=("draft", "check"))
    parser.add_argument("item", help="one event file for draft, or the signed link id for check")
    parser.add_argument("-publisher", action=Once, required=True, help="independently checked public key in hex")
    parser.add_argument("-event", action=Once, required=True, help="full Nostr event id")
    parser.add_argument("-comparison", action=Once, required=True, help="full sha256: id of the comparison")
    args = parser.parse_args()
    checking = args.mode == "check"
    wanted = {args.comparison}
    if checking:
        wanted.add(args.item)
    require(all(beanverify.ID_RE.fullmatch(i) for i in wanted), "expected full Bean record ids")
    rows = read_records(sys.stdin.buffer, wanted)
    claim = rows[args.comparison]
    if checking:
        link = rows[args.item]
        event = link["context"]["announcement"]
    else:
        with open(args.item, "rb") as f:
            raw = f.read(MAX_EVENT + 2)
        require(len(raw.removesuffix(b"\n")) <= MAX_EVENT, "event exceeds 64 KiB")
        event = decode(raw)

    body = link_body(claim, event, args.publisher, args.event)
    print("Publisher key %s\nEvent %s\nPack %s\nComparison %s" %
          (args.publisher, args.event, claim["context"]["reference"]["pack"], args.comparison), file=sys.stderr)
    if checking:
        require(set(link) == set(body) | {"v", "author", "kid", "id", "sig", "nonce", "source"}
                and set(link["times"]) == {"observed", "imported"} and link["times"]["observed"] is None
                and link["author"] == claim["author"]
                and set(link["source"]) == {"system", "adapter", "ref"} and link["source"]["ref"] is not None
                and link["source"]["system"] == SYSTEM and link["source"]["adapter"] == SYSTEM + "@1"
                and all(link.get(k) == v for k, v in body.items() if k != "times"),
                "the signed link does not match this comparison and event")
        print("Signatures and link checked. Identity authority and current status unchecked. Run bean verify on the log.")
        print("This does not check the calculation, key ownership, download history or pack quality.")
    else:
        native = args.comparison + ":" + args.event
        body["source"] = {"system": SYSTEM, "adapter": SYSTEM + "@1",
                          "ref_input": ["bean/v0/ref", "id", SYSTEM, native, 0]}
        print("Unsigned draft. Sharing the link can disclose the measure, cohort, percentile, reading ID and full event. "
              "Check the local log and review before signing.", file=sys.stderr)
        print(json.dumps(body, separators=(",", ":"), ensure_ascii=True))


if __name__ == "__main__":
    try:
        main()
    except Refused as err:
        sys.exit("announcement refused: " + str(err))
    except (OSError, ValueError, TypeError, KeyError, RecursionError, beanverify.Fail):
        sys.exit("announcement refused: invalid input or signature")
