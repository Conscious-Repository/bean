#!/usr/bin/env bash
# bundles.sh: makes share bundles with bean, good and damaged, and checks
# that bean check-bundle and the Python checker (checkbundle.py, which follows
# docs/SHARE.md and shares no code with bean) give the same verdict on each:
# both pass, or both refuse. A package that is sealed with words must open
# for bean, for the page and for a Python reader of its format. One that is
# sealed to a hybrid key opens with bean and the pinned age tool. The
# Python reader opens the classical copy. The page that checks a bundle
# (tools/page) is built and asked too, without a browser: it must print what
# bean prints, from a folder and from a zip file. It also computes a shared
# comparison again from its bundle alone.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
PY=${PY:-python3}
NODE=${NODE:-node}
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
(cd "$ROOT" && go build -o "$T/bin/" ./cmd/bean ./cmd/bean-import-nhanes filippo.io/age/cmd/age filippo.io/age/cmd/age-keygen) || { echo "build failed"; exit 1; }
command -v "$NODE" >/dev/null || { echo "node is needed, to run the page's check without a browser"; exit 1; }
(cd "$ROOT" && go run ./tools/page -o "$T/bean-check.html" >/dev/null) || { echo "page build failed"; exit 1; }
export PATH="$T/bin:$PATH" BEAN_NOW=2026-11-09T12:00:00Z
unset BEAN_DIR
DATA=$ROOT/internal/nhanes/testdata
L=$T/log
b() { bean -dir "$L" "$@"; }
mkdir -p "$L"; b init 2>/dev/null >"$T/init"; awk 'NR>1{print $2}' "$T/init" >"$T/words"
for f in TCHOL_J DEMO_J; do b import -yes nhanes "$DATA/$f.XPT" >/dev/null 2>&1 || { echo "import failed"; exit 1; }; done
R1=$(b add lab.cholesterol-total 193 -unit mg/dL -at 2026-11-01)
W1=$(b add weight 81.2 -unit kg -at 2026-11-02)
N1=$(b add note "felt fine" -about "$W1" -at 2026-11-02)
b compare -unknown-files -sex male -age 30-39 -save "$R1" >/dev/null 2>&1 || { echo "compare failed"; exit 1; }
C1=$(b ls -json -type comparison.percentile | "$PY" -I -c 'import sys, json; print(json.loads(sys.stdin.readline())["id"])')
# The records that keep the survey's files. The files of this run are
# synthetic: bean has no record of them, so a share carries one only when
# its record is named.
FR=$(b ls -json -type reference.file | "$PY" -I -c 'import sys, json; print(" ".join(json.loads(line)["id"] for line in sys.stdin))')
# A reading that an agent signed, and a key rotation after the first records.
b agent init -label assistant >/dev/null 2>&1
A1=$(b add -agent symptom.headache 4 -unit '{score}' -at 2026-11-03)
# A thief's copy of the log, with the key that the rotation retires.
cp -R "$L" "$T/stolen"
b rotate -seal-all <"$T/words" >/dev/null 2>&1 || { echo "rotate failed"; exit 1; }
R2=$(b add lab.cholesterol-total 201 -unit mg/dL -at 2026-11-08)

rc=0; n=0
# both <name> <folder> <want: ok|bad>: the two checkers must give that verdict.
both() {
  n=$((n + 1))
  bean -dir "$T/empty" check-bundle "$2" >"$T/go.txt" 2>&1; g=$?
  "$PY" -I "$HERE/checkbundle.py" "$2" >"$T/py.txt" 2>&1; p=$?
  want=0; [ "$3" = ok ] || want=1
  if [ "$g" != "$want" ] || [ "$p" != "$want" ]; then
    echo "DIFFER $1: want $3, bean exit $g, checkbundle.py exit $p"; sed 's/^/    go: /' "$T/go.txt" | tail -4; sed 's/^/    py: /' "$T/py.txt" | tail -4; rc=1
  fi
  # The page that checks a bundle in a browser carries bean's own check, so
  # it must print bean's own lines. A fourth word, disk, marks damage that
  # only a disk can hold, a link or a pipe: a browser hands a page the
  # bytes of plain files and nothing else, so the page is not asked.
  [ "${4:-}" = disk ] && return
  "$NODE" "$ROOT/tools/page/check.mjs" "$T/bean-check.html" "$2" >"$T/js.txt" 2>&1; j=$?
  if [ "$j" != "$g" ] || ! cmp -s "$T/go.txt" "$T/js.txt"; then
    echo "DIFFER $1: the page (exit $j) does not say what bean says (exit $g)"; diff "$T/go.txt" "$T/js.txt" | head -6 | sed 's/^/    /'; rc=1
  fi
  # Both name the signer by the same eight words.
  if [ "$want" = 0 ] && [ "$(grep '^identity words: ' "$T/go.txt")" != "$(grep '^identity words: ' "$T/py.txt")" ]; then
    echo "DIFFER $1: the identity words differ"; grep -h '^identity words: ' "$T/go.txt" "$T/py.txt" | sed 's/^/    /'; rc=1
  fi
  # A failed bundle shows no note of the sender: a note could say "bundle ok".
  if [ "$want" = 1 ] && grep -q '^note: ' "$T/go.txt" "$T/py.txt"; then
    echo "DIFFER $1: a failed bundle shows the sender's note"; rc=1
  fi
  # On a good bundle the two must also count the same records, files and signers.
  if [ "$want" = 0 ] && [ "$(grep -E '^(share|records:|signed:|corrections:) ' "$T/go.txt")" != "$(grep -E '^(share|records:|signed:|corrections:) ' "$T/py.txt")" ]; then
    echo "DIFFER $1: the two count differently"; grep -E '^(records:|signed:) ' "$T/go.txt" "$T/py.txt" | sed 's/^/    /'; rc=1
  fi
}
share() { out=$1; shift; b share -yes -out "$out" "$@" >/dev/null 2>"$T/err" || { echo "share $* failed: $(cat "$T/err")"; exit 1; }; }
obj() { echo "$1/objects/$(echo "$2" | cut -c8-9)/$(echo "$2" | cut -c10-).json"; }

share "$T/plain" "$W1";                     both "one record" "$T/plain" ok
share "$T/about" "$N1";                     both "a note with what it is about" "$T/about" ok
[ -f "$(obj "$T/about" "$W1")" ] || { echo "DIFFER: the record a note is about did not come along"; rc=1; }
share "$T/cmp" "$C1";                       both "a comparison, files named" "$T/cmp" ok
share "$T/cmpf" -files "$C1" $FR;           both "a comparison with its files" "$T/cmpf" ok
[ "$(ls "$T/cmpf/files" 2>/dev/null | wc -l)" -eq 2 ] || { echo "DIFFER: a comparison with its files named did not carry both files"; rc=1; }
# Without their records named, files that are not on record stay home.
share "$T/cmph" -files "$C1"
[ ! -e "$T/cmph/files" ] || { echo "DIFFER: a file that is not on record left, and nobody named its record"; rc=1; }
share "$T/agent" "$A1";                     both "a reading an agent signed" "$T/agent" ok
grep -q '^signed: 0 by the person, 1 by an agent or a peer the person paired, 0 by another key' "$T/go.txt" || { echo "DIFFER: an agent's reading is not counted as one"; rc=1; }
share "$T/rot" "$R1" "$R2";                 both "records from before and after a key rotation" "$T/rot" ok
share "$T/type" -type 'lab.*' -note "for a friend"; both "by type" "$T/type" ok
# As a zip file, which is how a folder travels: the page reads it packed,
# also when it was packed on a Mac, which adds a tree of its own.
"$PY" -I -c 'import sys, zipfile, os
z = zipfile.ZipFile(sys.argv[2], "w", zipfile.ZIP_DEFLATED)
for base, _, names in sorted(os.walk(sys.argv[1])):
    for n in sorted(names):
        full = os.path.join(base, n); rel = "for-ana/" + os.path.relpath(full, sys.argv[1])
        z.write(full, rel); z.writestr("__MACOSX/" + os.path.dirname(rel) + "/._" + n, b"x")
z.writestr("for-ana/.DS_Store", b"x")' "$T/cmpf" "$T/cmpf.zip"
n=$((n + 1)); bean -dir "$T/empty" check-bundle "$T/cmpf" >"$T/go.txt" 2>&1
"$NODE" "$ROOT/tools/page/check.mjs" "$T/bean-check.html" "$T/cmpf.zip" >"$T/js.txt" 2>&1 && cmp -s "$T/go.txt" "$T/js.txt" || { echo "DIFFER: the page reads a zip file differently from its folder"; diff "$T/go.txt" "$T/js.txt" | head -6; rc=1; }
"$PY" -I -c 'import sys; d = bytearray(open(sys.argv[1], "rb").read()); i = d.index(b"objects/") + 200; d[i] ^= 1; open(sys.argv[2], "wb").write(d)' "$T/cmpf.zip" "$T/bad.zip"
n=$((n + 1)); "$NODE" "$ROOT/tools/page/check.mjs" "$T/bean-check.html" "$T/bad.zip" >"$T/js.txt" 2>&1 && { echo "DIFFER: the page passed a zip file with a changed byte"; rc=1; }

# A sealed package: one file that opens with six words. bean, the page and
# a Python reader of the age format that shares no code with either must all
# open it with the words, and none without them or after a change.
b share -yes -seal -files -note "sealed" -out "$T/sealed.bean" "$C1" $FR >"$T/seal.txt" 2>"$T/err" || { echo "share -seal failed: $(cat "$T/err")"; exit 1; }
WORDS=$(sed -n 's/^  //p' "$T/seal.txt" | head -1)
"$PY" -I -c 'import sys; d = bytearray(open(sys.argv[1], "rb").read()); d[-40] ^= 1; open(sys.argv[2], "wb").write(d)' "$T/sealed.bean" "$T/sealed-changed.bean"
# opens <name> <file> <words> <want: ok|bad>
opens() {
  n=$((n + 1)); want=0; [ "$4" = ok ] || want=1
  echo "$3" | bean -dir "$T/empty" check-bundle "$2" >"$T/go.txt" 2>/dev/null; g=$?
  # The page's script shows the box for words only when its check says that
  # the file asks for words: check.mjs exits 3 when the check says otherwise.
  "$NODE" "$ROOT/tools/page/check.mjs" -asks words "$T/bean-check.html" "$2" "$3" >"$T/js.txt" 2>&1; j=$?
  rm -rf "$T/opened"; p=1
  if echo "$3" | "$PY" -I "$HERE/unseal.py" "$2" "$T/opened" >"$T/py.txt" 2>&1; then "$PY" -I "$HERE/checkbundle.py" "$T/opened" >>"$T/py.txt" 2>&1; p=$?; fi
  if [ "$g" != "$want" ] || [ "$j" != "$want" ] || [ "$p" != "$want" ]; then
    echo "DIFFER $1: want $4, bean exit $g, the page exit $j, Python exit $p"; tail -2 "$T/go.txt" "$T/js.txt" "$T/py.txt" | sed 's/^/    /'; rc=1
  fi
  cmp -s "$T/go.txt" "$T/js.txt" || { echo "DIFFER $1: the page does not say what bean says"; diff "$T/go.txt" "$T/js.txt" | head -4 | sed 's/^/    /'; rc=1; }
}
opens "a sealed package, with its words" "$T/sealed.bean" "$WORDS" ok
opens "a sealed package, with other words" "$T/sealed.bean" "abandon ability able about above absent" bad
opens "a sealed package, with no words" "$T/sealed.bean" "" bad
opens "a sealed package, with one byte changed" "$T/sealed-changed.bean" "$WORDS" bad
# A header that was changed on the way, with the right words: the three
# openers read the format strictly, and none takes it.
for change in work-016 work-18 mac-padded trailing-byte cut; do
  "$PY" -I -c 'import sys
d = open(sys.argv[1], "rb").read(); how = sys.argv[3]
mac = d.index(b"\n--- "); end = d.index(b"\n", mac + 1)
if how == "work-016": d = d.replace(b" 16\n", b" 016\n", 1)
if how == "work-18": d = d.replace(b" 16\n", b" 18\n", 1)
if how == "mac-padded": d = d[:end] + b"=" + d[end:]
if how == "trailing-byte": d += b"x"
if how == "cut": d = d[:-100]
open(sys.argv[2], "wb").write(d)' "$T/sealed.bean" "$T/v.bean" "$change"
  opens "a sealed package, changed: $change" "$T/v.bean" "$WORDS" bad
done
# The words as a person may write them, with hyphens and capitals.
opens "a sealed package, its words with hyphens" "$T/sealed.bean" "$(echo "$WORDS" | tr ' a-z' '-A-Z')" ok
grep -aq "$(echo "$R1" | cut -c8-30)" "$T/sealed.bean" && { echo "DIFFER: a sealed package shows a record's id in the clear"; rc=1; }
[ -z "$(ls -A "$T" | grep '^\.bean-share-')" ] || { echo "DIFFER: a sealed share left its working folder behind"; rc=1; }
# A sealed share writes one file and nothing else: no plaintext beside it,
# at any moment. The folder it writes into holds exactly the package.
mkdir "$T/alone"; b share -yes -seal -files -out "$T/alone/p.bean" "$C1" $FR >/dev/null 2>&1
[ "$(ls -A "$T/alone")" = "p.bean" ] || { echo "DIFFER: a sealed share wrote more than the package: $(ls -A "$T/alone" | tr '\n' ' ')"; rc=1; }

# The pinned age program opens a hybrid package from bean. It uses the
# same library. Give the independent Python opener a classical copy of
# those very bytes, including the signed record of the original seal.
bean -dir "$T/empty" address -plain -out "$T/hybrid.key" >"$T/addr.txt" 2>"$T/err" || { echo "bean address failed: $(cat "$T/err")"; exit 1; }
ADDR=$(sed -n 's/^address \(age1.*\)/\1/p' "$T/addr.txt"); AW=$(sed -n 's/^address words //p' "$T/addr.txt")
b share -yes -files -note "to a key" -for "$ADDR" -address-words "$AW" -out "$T/hybrid.bean" "$C1" $FR >"$T/for.txt" 2>"$T/err" || { echo "share -for failed: $(cat "$T/err")"; exit 1; }
grep -q 'six words' "$T/for.txt" && { echo "DIFFER: a share to an address prints a line about six words"; rc=1; }

age -d -i "$T/hybrid.key" -o "$T/hybrid.zip" "$T/hybrid.bean" &&
  bean -dir "$T/empty" check-bundle -key "$T/hybrid.key" "$T/hybrid.bean" | grep -q '^Hybrid seal' &&
  bean -dir "$T/empty" check-bundle "$T/hybrid.zip" >/dev/null &&
  age-keygen -pq=false -o "$T/reader.key" 2>"$T/err" &&
  age-keygen -pq=false -o "$T/other.key" 2>"$T/err" || { echo "hybrid package or key generation failed"; exit 1; }
OLDADDR=$(age-keygen -y "$T/reader.key") || exit 1
age -r "$OLDADDR" -o "$T/forkey.bean" "$T/hybrid.zip" || exit 1
# keyopens <name> <file> <key file, or ""> <want: ok|bad> [what the file asks for: key|other]
keyopens() {
  n=$((n + 1)); want=0; [ "$4" = ok ] || want=1
  rm -rf "$T/opened"; p=1
  if [ -n "$3" ]; then
    bean -dir "$T/empty" check-bundle -key "$3" "$2" >"$T/go.txt" 2>/dev/null </dev/null; g=$?
    if "$PY" -I "$HERE/unseal.py" -key "$3" "$2" "$T/opened" >"$T/py.txt" 2>&1 </dev/null; then "$PY" -I "$HERE/checkbundle.py" "$T/opened" >>"$T/py.txt" 2>&1; p=$?; fi
  else
    bean -dir "$T/empty" check-bundle "$2" >"$T/go.txt" 2>/dev/null </dev/null; g=$?
    if echo "abandon ability able about above absent" | "$PY" -I "$HERE/unseal.py" "$2" "$T/opened" >"$T/py.txt" 2>&1; then "$PY" -I "$HERE/checkbundle.py" "$T/opened" >>"$T/py.txt" 2>&1; p=$?; fi
  fi
  if [ "$g" != "$want" ] || [ "$p" != "$want" ]; then
    echo "DIFFER $1: want $4, bean exit $g, Python exit $p"; tail -2 "$T/go.txt" "$T/py.txt" | sed 's/^/    /'; rc=1
  fi
  if [ "$want" = 0 ] && [ "$(grep -E '^(share|identity words:|records:|signed:|corrections:) ' "$T/go.txt")" != "$(grep -E '^(share|identity words:|records:|signed:|corrections:) ' "$T/py.txt")" ]; then
    echo "DIFFER $1: the two openers do not show the same share"; rc=1
  fi
  # The page: its check gets no key. It says what the file asks for, opens
  # nothing, also when six words are typed, and prints bean's own lines.
  bean -dir "$T/empty" check-bundle "$2" >"$T/nokey.txt" 2>/dev/null </dev/null
  "$NODE" "$ROOT/tools/page/check.mjs" -asks "${5:-key}" "$T/bean-check.html" "$2" "abandon ability able about above absent" >"$T/js.txt" 2>&1; j=$?
  if [ "$j" != 1 ] || ! cmp -s "$T/nokey.txt" "$T/js.txt"; then
    echo "DIFFER $1: the page's check (exit $j) does not refuse it as bean does with no key"; diff "$T/nokey.txt" "$T/js.txt" | head -4 | sed 's/^/    /'; rc=1
  fi
}
keyopens "a package for a key, with its key" "$T/forkey.bean" "$T/reader.key" ok
grep -q '^Classical seal' "$T/go.txt" && grep -lq '"wrap":"mlkem768x25519"' "$T"/opened/objects/*/*.json || { echo "DIFFER: the current seal and the signed wrap"; rc=1; }
grep -q '^The package was sealed to your address' "$T/go.txt" || { echo "DIFFER: the check does not say what a key shows"; rc=1; }
grep -q 'does NOT say' "$T/go.txt" && { echo "DIFFER: a package that bean sealed to a key is marked as sealed again"; rc=1; }
keyopens "a package for a key, with another key" "$T/forkey.bean" "$T/other.key" bad
keyopens "a package for a key, with no key" "$T/forkey.bean" "" bad
grep -q 'is sealed to a key, not with words' "$T/go.txt" || { echo "DIFFER: with no key, bean does not say that the package is sealed to a key"; rc=1; }
# Changed on the way, with the right key. A file for two readers is refused,
# though the age tool opens one: a package names one reader.
for change in byte mac-padded mac-changed trailing-byte cut cut-one two-readers return kind grease; do
  "$PY" -I -c 'import sys
d = open(sys.argv[1], "rb").read(); how = sys.argv[3]
start = d.index(b"\n") + 1; mac = d.index(b"\n--- "); end = d.index(b"\n", mac + 1)
stanza = d[start:mac + 1]
if how == "byte": d = d[:-40] + bytes([d[-40] ^ 1]) + d[-39:]
if how == "mac-padded": d = d[:end] + b"=" + d[end:]
if how == "mac-changed": d = d[:mac + 5] + (b"B" if d[mac + 5:mac + 6] == b"A" else b"A") + d[mac + 6:]
if how == "trailing-byte": d += b"x"
if how == "cut": d = d[:-100]
if how == "cut-one": d = d[:-1]
if how == "two-readers": d = d[:start] + stanza + d[start:]
if how == "return": d = d[:mac] + b"\r" + d[mac:]
if how == "kind":
    assert stanza.startswith(b"-> X25519 ")
    d = d.replace(b"-> X25519 ", b"-> ssh-ed25519 ", 1)
if how == "grease": d = d[:mac + 1] + b"-> grease AAAA\nAAAA\n" + d[mac + 1:]
open(sys.argv[2], "wb").write(d)' "$T/forkey.bean" "$T/v.bean" "$change"
  asks=key; case $change in two-readers|return|kind|grease) asks=other;; esac
  keyopens "a package for a key, changed: $change" "$T/v.bean" "$T/reader.key" bad $asks
  # A file with a reader for a key and one more is sealed to an address:
  # bean says that it names two readers, and not that no address is in it.
  if [ "$change" = grease ] && ! grep -q 'has 2 stanzas' "$T/go.txt"; then echo "DIFFER: a stanza for a key with one more is not said to be two stanzas"; rc=1; fi
done
grep -aq "$(echo "$R1" | cut -c8-30)" "$T/forkey.bean" && { echo "DIFFER: a package for a key shows a record's id in the clear"; rc=1; }
# A package under a standing permission carries context.series, which no
# rule of a bundle reads. bean, the Python opener and checker, and release
# 0.8.9 must each pass it. bean permit make and bean share -permit need a
# terminal: tty.py gives them one and answers each prompt.
cat >"$T/tty.py" <<'PY'
import os, pty, select, sys
# tty.py <prompt> <answer> ... -- <command>: answer each prompt in turn.
i = sys.argv.index("--")
pairs = [(sys.argv[k].encode(), sys.argv[k + 1].encode()) for k in range(1, i, 2)]
pid, fd = pty.fork()
if pid == 0:
    os.execvp(sys.argv[i + 1], sys.argv[i + 1:])
seen = b""
while True:
    if not select.select([fd], [], [], 20)[0]:
        os.kill(pid, 9)
        break
    try:
        got = os.read(fd, 4096)
    except OSError:
        break
    if not got:
        break
    seen += got
    if pairs and pairs[0][0] in seen:
        seen = seen[seen.index(pairs[0][0]) + len(pairs[0][0]):]
        os.write(fd, pairs.pop(0)[1] + b"\n")
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
PY
PL=$T/permitlog; mkdir -p "$PL" "$T/outbox"
bean -dir "$PL" init >/dev/null 2>&1 && bean -dir "$PL" add lab.ldl 120 -unit mg/dL -at 2026-11-08 >/dev/null 2>&1 || { echo "the log for a permission failed"; exit 1; }
"$PY" -I "$T/tty.py" "reader gave you, then Enter:" "$AW" "? [y/N] " y -- bean -dir "$PL" permit make -for "$ADDR" -label Ana -type 'lab.*' -since 2026-11-01 -out "$T/outbox" >"$T/err" 2>&1 || { echo "permit make failed: $(cat "$T/err")"; exit 1; }
"$PY" -I "$T/tty.py" "? [y/N] " y -- bean -dir "$PL" share -permit Ana >"$T/err" 2>&1 || { echo "share -permit failed: $(cat "$T/err")"; exit 1; }
PK=$(ls "$T/outbox"/*.bean)
bean -dir "$T/empty" check-bundle -key "$T/hybrid.key" "$PK" >/dev/null &&
  age -d -i "$T/hybrid.key" -o "$T/permit.zip" "$PK" &&
  age -r "$OLDADDR" -o "$T/permit.bean" "$T/permit.zip" || { echo "the hybrid permission package failed"; exit 1; }
keyopens "a package under a standing permission, with its key" "$T/permit.bean" "$T/reader.key" ok
grep -lq '"series":"[0-9a-f]\{32\}"' "$T"/opened/objects/*/*.json || { echo "DIFFER: the share under a permission carries no series"; rc=1; }
# Older releases read the signed records once the hybrid seal is open.
# These archives contain code only. They need no checkout of their own.
for tag in v0.8.9 v0.8.12; do
  if git -C "$ROOT" rev-parse -q --verify "$tag" >/dev/null; then
    mkdir "$T/$tag" && git -C "$ROOT" archive "$tag" | tar -xf - -C "$T/$tag" &&
      (cd "$T/$tag" && go build -o "$T/old" ./cmd/bean) || { echo "the build of $tag failed"; exit 1; }
    n=$((n + 1)); "$T/old" -dir "$T/empty" check-bundle -key "$T/reader.key" "$T/permit.bean" >"$T/old.txt" 2>&1 </dev/null || { echo "DIFFER: $tag refuses the share under a permission"; tail -2 "$T/old.txt"; rc=1; }
  fi
done
# Key files of many shapes: bean and the Python opener read the same ones
# as a key, and refuse the same ones.
for shape in good crlf comment-first vt-after ff-after fs-after cr-in-comment cr-cr-lf lower two none space-after blank-lines other-letters long-after second-late; do
  n=$((n + 1))
  "$PY" -I -c 'import sys
lines = [l for l in open(sys.argv[1]).read().split("\n") if l]
secret = next(l for l in lines if not l.startswith("#")); how = sys.argv[3]
out = {
  "good": secret + "\n", "crlf": "# c\r\n" + secret + "\r\n", "comment-first": "# a\n# b\n" + secret + "\n",
  "vt-after": secret + "\x0b# c\n", "ff-after": secret + "\x0c# c\n", "fs-after": secret + "\x1c# c\n",
  "cr-in-comment": "# c\r" + secret + "\n", "cr-cr-lf": secret + "\r\r\n", "lower": secret.lower() + "\n",
  "two": secret + "\n" + secret + "\n", "none": "# only a comment\n", "space-after": secret + " \n",
  "blank-lines": "\n\n" + secret + "\n\n",
  "other-letters": "# K\u00e4the\n" + secret + "\n", "long-after": secret + "\n" + "# a comment line\n" * 5000,
  "second-late": secret + "\n" + "# a comment line\n" * 5000 + secret.replace("Q", "P", 1) + "\n",
}[how]
open(sys.argv[2], "w", newline="", encoding="utf-8").write(out)' "$T/reader.key" "$T/shape.key" "$shape"
  bean -dir "$T/empty" address -key "$T/shape.key" >/dev/null 2>&1; g=$?
  rm -rf "$T/opened"; "$PY" -I "$HERE/unseal.py" -key "$T/shape.key" "$T/forkey.bean" "$T/opened" >"$T/py.txt" 2>&1; p=$?
  bean -dir "$T/empty" check-bundle -key "$T/shape.key" "$T/forkey.bean" >/dev/null 2>&1; c=$?
  if [ "$g" != "$p" ] || [ "$g" != "$c" ]; then echo "DIFFER a key file, $shape: bean address exit $g, bean check-bundle exit $c, unseal.py exit $p"; rc=1; fi
done
# The log says "recipient", and names no address.
b ls -json -type share | grep -q '"seal":"recipient"' || { echo "DIFFER: the share record does not say recipient"; rc=1; }
b ls -all -json | grep -q "$(echo "$ADDR" | cut -c5-40)" && { echo "DIFFER: the log names the address"; rc=1; }
# A package that someone sealed again to the reader's address: the signer's
# record does not say that it was sealed to a key, and the check marks it.
n=$((n + 1))
("$PY" -I -c 'import shutil, sys; shutil.make_archive(sys.argv[2], "zip", sys.argv[1])' "$T/cmpf" "$T/cmpf-plain") && age -r "$OLDADDR" -o "$T/again.bean" "$T/cmpf-plain.zip" || { echo "the age tool failed"; exit 1; }
keyopens "a plain bundle that the age tool sealed to the reader" "$T/again.bean" "$T/reader.key" ok
grep -q "^The signer's record does NOT say that this share was sealed to a key" "$T/go.txt" || { echo "DIFFER: a share that was sealed again is not marked"; rc=1; }
# The age tool also opens the classical copy.
age -d -i "$T/reader.key" -o "$T/by-age.zip" "$T/forkey.bean" 2>"$T/err" && bean -dir "$T/empty" check-bundle "$T/by-age.zip" >/dev/null 2>&1 || { echo "DIFFER: the age tool does not open what bean sealed: $(cat "$T/err")"; rc=1; }
# bean reads a key file of age-keygen, and shows the address that it has.
age-keygen -pq=false -o "$T/keygen.key" 2>/dev/null
[ "$(bean -dir "$T/empty" address -key "$T/keygen.key" | sed -n 's/^address \(age1.*\)/\1/p')" = "$(age-keygen -y "$T/keygen.key")" ] || { echo "DIFFER: bean address -key does not show the address of a key of age-keygen"; rc=1; }
# A file for two readers: the age tool opens it, and neither opener does.
age -r "$OLDADDR" -r "$(age-keygen -y "$T/keygen.key")" -o "$T/two.bean" "$T/cmpf-plain.zip"
age -d -i "$T/reader.key" "$T/two.bean" >/dev/null 2>&1 || { echo "the age tool does not open a file for two readers"; exit 1; }
keyopens "a file that the age tool sealed for two readers" "$T/two.bean" "$T/reader.key" bad other

# A correction travels without the record it replaces, and the reader is told.
K1=$(b add weight 82.5 -unit kg -at 2026-11-02 -corrects "$W1")
share "$T/corr" "$K1";                      both "a correction, without what it corrects" "$T/corr" ok
grep -q '^corrections: 1 of the listed records' "$T/go.txt" || { echo "DIFFER: a correction is not counted as one"; rc=1; }
[ -f "$(obj "$T/corr" "$W1")" ] && { echo "DIFFER: a corrected record was shared"; rc=1; }

# A shared comparison computes again from its bundle alone.
"$PY" -I "$ROOT/tools/compare/reproduce.py" "$T/cmpf" >"$T/repro.txt" 2>&1 || { echo "DIFFER: reproduce.py on a bundle"; tail -3 "$T/repro.txt"; rc=1; }
grep -q '^reproduced ' "$T/repro.txt" || { echo "DIFFER: nothing reproduced from a bundle"; rc=1; }

# Damage: each copy of a good bundle with one change must be refused by both.
damage() { rm -rf "$T/d"; cp -R "$1" "$T/d"; }
damage "$T/cmpf"; rm "$(obj "$T/d" "$R1")";                                   both "a listed record removed" "$T/d" bad
grep -q '^note: for a friend' <(bean -dir "$T/empty" check-bundle "$T/type") || { echo "DIFFER: a good bundle does not show its note"; rc=1; }
damage "$T/type"; mkdir -p "$T/d/files"; echo x >"$T/d/files/stray";          both "a bundle with a note, and a stray file" "$T/d" bad
damage "$T/cmpf"; f=$(obj "$T/d" "$W1"); mkdir -p "$(dirname "$f")"; cp "$(obj "$L" "$W1")" "$f"; both "a record added" "$T/d" bad
damage "$T/cmpf"; f=$(ls "$T/d/files" | head -1); printf x >>"$T/d/files/$f";  both "a file changed" "$T/d" bad
damage "$T/cmpf"; f=$(ls "$T/d/files" | head -1); rm "$T/d/files/$f";          both "a file removed" "$T/d" bad
damage "$T/cmpf"; echo extra >"$T/d/files/$(printf 'a%.0s' $(seq 64))";        both "a file added" "$T/d" bad
damage "$T/cmpf"; f=$(obj "$T/d" "$R1"); sed -i.bak 's/"n":193/"n":163/' "$f"; rm -f "$f.bak"; both "a value changed" "$T/d" bad
damage "$T/cmpf"; S=$(grep -l '"type":"share"' "$T"/plain/objects/*/*.json); f="$T/d/objects/$(basename "$(dirname "$S")")"; mkdir -p "$f"; cp "$S" "$f/"; both "a second share record" "$T/d" bad
damage "$T/cmpf"; rm $(grep -l '"type":"share"' "$T"/d/objects/*/*.json);      both "no share record" "$T/d" bad
damage "$T/cmpf"; rm $(grep -l '"type":"bean.genesis"' "$T"/d/objects/*/*.json); both "no identity record" "$T/d" bad
# The share record names the identity and pairing records it travels with:
# none can be taken out, and none put in.
damage "$T/agent"; rm $(grep -l '"type":"agent.pair"' "$T"/d/objects/*/*.json); both "an agent's reading without its pairing" "$T/d" bad
damage "$T/plain"; P=$(grep -l '"type":"agent.pair"' "$T"/agent/objects/*/*.json); f="$T/d/objects/$(basename "$(dirname "$P")")"; mkdir -p "$f"; cp "$P" "$f/"; both "a pairing added" "$T/d" bad
damage "$T/rot"; rm $(grep -l '"type":"bean.succession"' "$T"/d/objects/*/*.json); both "a rotation's record removed" "$T/d" bad
# A stranger's record, with the stranger's own identity, slipped in.
X=$T/stranger; mkdir -p "$X"; bean -dir "$X" init >/dev/null 2>&1; bean -dir "$X" add weight 60 -unit kg >/dev/null
damage "$T/plain"; cp -R "$X"/objects/* "$T/d/objects/";                       both "a stranger's records added" "$T/d" bad
# What a file browser leaves behind is not part of a bundle.
damage "$T/cmpf"; touch "$T/d/.DS_Store" "$T/d/files/.DS_Store";                both "dot files left by a file browser" "$T/d" ok
# Nor is anything else in the folder: it is not read, so it changes nothing.
# Pointing bean at a bundle with -dir leaves a local folder there.
damage "$T/cmpf"; mkdir "$T/d/local"; mkfifo "$T/d/local/identity"; echo x >"$T/d/README.txt"; both "a local folder and a stray file beside the bundle" "$T/d" ok disk
damage "$T/cmpf"; bean -dir "$T/d" ls >/dev/null 2>&1;                           both "a bundle that someone ran bean ls on" "$T/d" ok
# No link leads out of the bundle.
damage "$T/cmpf"; mv "$T/d/files" "$T/elsewhere"; ln -s "$T/elsewhere" "$T/d/files"; both "files as a link out of the bundle" "$T/d" bad disk; rm -rf "$T/elsewhere"
damage "$T/plain"; mv "$T/d/objects" "$T/elsewhere"; ln -s "$T/elsewhere" "$T/d/objects"; both "objects as a link out of the bundle" "$T/d" bad disk; rm -rf "$T/elsewhere"
damage "$T/cmpf"; f=$(ls "$T/d/files" | head -1); cp "$T/d/files/$f" "$T/keep"; rm "$T/d/files/$f"; ln -s "$T/keep" "$T/d/files/$f"; both "a file as a link" "$T/d" bad disk
damage "$T/cmpf"; rm -rf "$T/d/files"; echo x >"$T/d/files";                    both "files as a plain file" "$T/d" bad
damage "$T/plain"; f="$T/d/objects/42"; mkdir -p "$f"; mkfifo "$f/$(printf 'a%.0s' $(seq 62)).json"; both "a pipe for a record file" "$T/d" bad disk
damage "$T/plain"; f="$T/d/objects/42"; mkdir -p "$f"; truncate -s 17M "$f/$(printf 'a%.0s' $(seq 62)).json"; both "a record file too large to be one" "$T/d" bad

# Records that a stranger forged and slipped into a good bundle. forge signs
# what it is given with a new key, as a record file of any shape.
ME=$(b whoami | awk '/^identity/{print $2; exit}')
forge() {
  "$PY" -I - "$HERE" "$T/d" "$1" <<'PYEOF'
import json, os, sys
sys.path.insert(0, sys.argv[1])
import beanverify
from cryptography.hazmat.primitives.asymmetric import ed25519
from cryptography.hazmat.primitives import serialization
key = ed25519.Ed25519PrivateKey.generate()
pub = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw).hex()
obj = beanverify.parse(sys.argv[3].encode())
obj.setdefault("v", beanverify.Num(0))
obj.setdefault("nonce", "00112233445566778899aabbccddeeff")
obj.setdefault("kid", "ed25519:" + pub)
obj.setdefault("times", {"observed": None, "imported": "2026-11-09T12:00:00Z"})
obj.setdefault("source", {"system": "x", "adapter": "x@1", "ref": None})
rid = beanverify.record_id(obj)
obj["id"] = rid
obj["sig"] = "ed25519:" + key.sign(bytes.fromhex(rid[7:])).hex()
d = os.path.join(sys.argv[2], "objects", rid[7:9])
os.makedirs(d, exist_ok=True)
open(os.path.join(d, rid[9:] + ".json"), "w").write(beanverify.canonical(obj))
PYEOF
}
Z=sha256:$(printf '0%.0s' $(seq 64))
damage "$T/plain"; forge '{"v":1,"type":"lab.cholesterol-total","author":"'$ME'","subject":"'$ME'","value":{"n":999,"unit":"mg/dL"}}'
both "a forged record of a newer format" "$T/d" bad
damage "$T/plain"; forge '{"type":"bean.seal","author":"'$ME'","subject":"'$ME'","refs":[{"rel":"seals","id":"'$Z'"}],"value":{"part":1,"sealed":["'$Z'"]},"context":{"message":"cholesterol 999"}}'
both "a forged identity record that names the person" "$T/d" bad
damage "$T/plain"; forge '{"v":1,"type":"bean.genesis","value":{"anything":"at all"}}'
both "a forged identity of a newer format" "$T/d" bad
damage "$T/plain"; forge '{"type":"lab.cholesterol-total","author":"'$ME'","subject":"'$ME'","value":{"n":999,"unit":"mg/dL"}}'
both "a forged record under the person's name" "$T/d" bad

# A share record that the person's own key signed, and that is not as
# SHARE.md says. bean append refuses the type share since 0.8.10, so
# writer.py signs it with the log's key, as an older bean or any program
# that holds the key can. Each is refused by both, and the Python checker
# says so without a traceback.
craft() {
  shares() { b ls -json -type share | "$PY" -I -c 'import sys, json; print("\n".join(sorted(json.loads(l)["id"] for l in sys.stdin)))'; }
  shares >"$T/before.txt"
  "$PY" -I - "$HERE" "$T/plain" "$L" "$ME" "$1" <<'PYEOF' || { echo "craft: the record was not signed"; exit 1; }
import glob, json, os, sys
sys.path.insert(0, sys.argv[1])
from writer import Key
from beanverify import canonical, record_id
r = next(x for x in (json.load(open(p)) for p in glob.glob(sys.argv[2] + "/objects/*/*.json")) if x["type"] == "share")
c, v = r["context"], r["value"]
exec(sys.argv[5])
alg, hx = open(os.path.join(sys.argv[3], "local", "signing-key")).read().strip().split(":")
key = Key(bytes.fromhex(hx))
n = {"v": 0, "nonce": os.urandom(16).hex(), "type": "share", "subject": sys.argv[4], "author": sys.argv[4], "kid": key.pub,
     "value": v, "times": {"observed": r["times"]["observed"], "imported": "2026-11-09T12:00:00Z"},
     "source": {"system": "bean-share", "adapter": "x@1", "ref": None}, "context": c}
n["id"] = record_id(n)
n["sig"] = key.sign(n["id"])
h = n["id"][7:]
os.makedirs(os.path.join(sys.argv[3], "objects", h[:2]), exist_ok=True)
open(os.path.join(sys.argv[3], "objects", h[:2], h[2:] + ".json"), "wb").write(canonical(n).encode())
PYEOF
  NEW=$(shares | comm -13 "$T/before.txt" -)
  [ "$(echo "$NEW" | grep -c sha256:)" = 1 ] || { echo "craft: no new share record for $2"; exit 1; }
  damage "$T/plain"; rm $(grep -l '"type":"share"' "$T"/d/objects/*/*.json)
  f=$(obj "$T/d" "$NEW"); mkdir -p "$(dirname "$f")"; cp "$(obj "$L" "$NEW")" "$f"
  both "a signed share record with $2" "$T/d" bad
  grep -q Traceback "$T/py.txt" && { echo "DIFFER: checkbundle.py crashed on a share record with $2"; rc=1; }
  b purge "$NEW" >/dev/null 2>&1
}
craft 'c["files"] = 5' "files that is not a list"
craft 'c["records"] = "x"' "records that is not a list"
craft 'c["files"] = [{"blob": "x", "record": c["records"][0], "sha256": "'$(printf 'a%.0s' $(seq 64))'", "bytes": 1}]' "a file entry with a bad blob id"
craft 'c["files"] = [{"blob": "'$Z'", "record": [1], "sha256": "'$(printf 'a%.0s' $(seq 64))'", "bytes": 1}]' "a file entry whose record is a list"
craft 'c["files"] = [{"blob": "'$Z'", "record": c["records"][0], "sha256": "'$(printf 'a%.0s' $(seq 64))'", "bytes": True}]' "bytes that is true"
craft 'c["files"] = [{"blob": "'$Z'", "record": c["records"][0], "sha256": "'$(printf 'a%.0s' $(seq 64))'"}]' "a file entry with no size"
craft 'c["files"] = [{"blob": "'$Z'", "record": c["records"][0], "sha256": "'$(printf 'a%.0s' $(seq 64))'", "bytes": 1}]' "a file that no record names"
craft 'v["n"] = 7' "a count that is not the number listed"
craft 'del c["proof"]' "no proof list"
craft 'c["proof"] = c["proof"][:-1] if len(c["proof"]) > 1 else []' "a proof list with one left out"

# A record that another identity signed about the person cannot travel: a
# bundle carries only the person's identity records. bean share says so
# before it writes anything.
printf '{"type":"note","subject":"%s","value":{"s":"seen in clinic"},"times":{"observed":null},"source":{"system":"clinic","adapter":"c@1","ref":null}}\n' "$ME" | bean -dir "$X" append >/dev/null 2>&1
# bean sync takes only a copy of this log, so the clinic's records arrive in one.
if b sync "$X" >/dev/null 2>&1; then echo "DIFFER: bean sync took a stranger's folder"; rc=1; fi
cp -R "$L/objects" "$T/mix-objects"; mkdir "$T/mix"; mv "$T/mix-objects" "$T/mix/objects"; cp -R "$X"/objects/* "$T/mix/objects/"
b sync "$T/mix" >/dev/null 2>&1
CL=$(b ls -all -json -type note | "$PY" -I -c 'import sys, json; print(next((r["id"] for r in map(json.loads, sys.stdin) if r["value"].get("s") == "seen in clinic"), ""))')
n=$((n + 1)); before=$(b ls -json -type share | grep -c .)
if [ -z "$CL" ] || b share -yes -out "$T/clinic" "$CL" >"$T/out.txt" 2>&1 || ! grep -q "cannot be shared" "$T/out.txt" || [ -e "$T/clinic" ] || [ "$(b ls -json -type share | grep -c .)" != "$before" ]; then
  echo "DIFFER: a record of another identity was not refused cleanly"; tail -2 "$T/out.txt"; rc=1
fi

# What no bundle can show. The thief's copy holds the key that the rotation
# retired. A bundle made with it passes: the rotation is not in it. Both
# checkers must say, on every bundle, that the key may no longer be the
# person's.
bean -dir "$T/stolen" add lab.cholesterol-total 999 -unit mg/dL >"$T/thief.id"
bean -dir "$T/stolen" share -yes -out "$T/thief" "$(cat "$T/thief.id")" >/dev/null 2>&1
both "a bundle signed with a key that was retired since (not detectable)" "$T/thief" ok
for f in go py; do grep -q 'cannot show that it is still the person.s key' "$T/$f.txt" || { echo "DIFFER: the $f checker does not say that the key may be retired"; rc=1; }; done
# With the rotation's record beside it, the same bundle fails.
damage "$T/thief"; S2=$(grep -l '"type":"bean.succession"' "$L"/objects/*/*.json | head -1); f="$T/d/objects/$(basename "$(dirname "$S2")")"; mkdir -p "$f"; cp "$S2" "$f/"; both "the same, with the rotation's record added" "$T/d" bad

# A record that names one file twice shares it once, and counts it once.
BH=$(b ls -json -type reference.file | "$PY" -I -c 'import sys, json; print(json.loads(sys.stdin.readline())["value"]["blob"])')
printf '{"type":"note","value":{"text":"one file, named twice"},"times":{"observed":null},"source":{"system":"self","adapter":"t@1","ref":null},"blobs":[{"hash":"%s","media_type":"application/octet-stream","role":"a"},{"hash":"%s","media_type":"application/octet-stream","role":"b"}]}\n' "$BH" "$BH" | b append >/dev/null 2>&1 || { echo "append failed"; exit 1; }
TW=$(b ls -json -type note | "$PY" -I -c 'import sys, json; print(next(r["id"] for r in map(json.loads, sys.stdin) if r["value"].get("text") == "one file, named twice"))')
share "$T/twice" -files "$TW";               both "a record that names one file twice" "$T/twice" ok
grep -q '^records: 1 listed; files: 1 included, 0 named and not included' "$T/go.txt" || { echo "DIFFER: a file named twice is not counted once"; rc=1; }

# An agent that the person unpaired since: its reading still goes, and both
# checkers count it as another key's, with no pairing in the proof.
PF=$(grep -l '"type":"agent.pair"' "$L"/objects/*/*.json | head -1)
"$PY" -I -c 'import sys, json; r = json.load(open(sys.argv[1])); print(json.dumps({"type": "agent.pair", "value": {"key": r["value"]["key"], "status": "unpaired"}, "times": {"observed": None}, "source": {"system": "self", "adapter": "t@1", "ref": None}, "refs": [{"rel": "supersedes", "id": r["id"]}]}))' "$PF" | b append >/dev/null 2>&1 || { echo "append failed"; exit 1; }
share "$T/unpaired" "$A1";                  both "a reading of an agent unpaired since" "$T/unpaired" ok
grep -q '^signed: 0 by the person, 0 by an agent or a peer the person paired, 1 by another key' "$T/go.txt" || { echo "DIFFER: an unpaired agent's reading is counted as a paired one"; rc=1; }
grep -q '"type":"agent.pair"' "$T"/unpaired/objects/*/*.json && { echo "DIFFER: a pairing that was undone went as proof"; rc=1; }

both "a folder that is not a bundle" "$T/bin" bad
both "a whole log, not a bundle" "$L" bad

[ "$rc" = 0 ] && echo "bundles: bean check-bundle and checkbundle.py agree on $n bundles, good and damaged, age opens hybrid packages and unseal.py opens classical and six-word packages, the page that checks one in a browser says what bean says, and a shared comparison computes again from its bundle"
exit $rc
