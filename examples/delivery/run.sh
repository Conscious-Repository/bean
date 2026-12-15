#!/usr/bin/env bash
# run.sh: trial 1 of the delivery client (DECISIONS 364). One sealed
# package goes from one sender to one reader: the package to a blob host,
# and one encrypted notice of it to a relay.
#
# The client is the two functions send and receive below, shell around
# nak and curl. They handle sealed bytes and public text only. They never
# run bean, and never see a key of a log or a key file of an address.
#
# The script also plays the two people. They are made up, and so are their
# readings. Each person runs bean with -dir in a scratch folder, and passes
# -yes, -address-words and -plain to it as a person at a terminal answers.
# Do not copy those flags into real use.
#
# By default the relay and the blob host are one test server of nak, which
# the script starts on 127.0.0.1 and stops at its end. It then refuses every
# address that is not its own, and it uses no proxy.
#
#   run.sh                                  the trial, on this machine only
#   run.sh -real-host -relay wss://... -host https://...
#                                           the main path, with made-up data,
#                                           against a relay and a blob host
#                                           that you name (README.md)
#
# Needs: nak, curl, Go, Python 3. The ports are 10548 to 10550, or
# $DELIVERY_PORT and the two after it.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
PY=${PY:-python3}
KIND=29945          # the notice's kind: this project's own, inside the wrap, a trial number
EXPIRY=3600         # a notice expires one to two hours after it is sent: a default of this trial, no rule of a format
MAX=67108864        # no package is larger than 64 MiB

REAL=0 REAL_RELAY= REAL_HOST=
while [ $# -gt 0 ]; do
  case "$1" in
    -real-host) REAL=1;;
    -relay) [ $# -ge 2 ] || { echo "-relay needs a URL"; exit 2; }; REAL_RELAY=$2; shift;;
    -host) [ $# -ge 2 ] || { echo "-host needs a URL"; exit 2; }; REAL_HOST=$2; shift;;
    *) echo "usage: run.sh [-real-host -relay wss://<relay> -host https://<blob host>]"; exit 2;;
  esac
  shift
done
if [ "$REAL" = 1 ]; then
  [[ $REAL_RELAY =~ ^wss://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~-]+)*$ ]] || { echo "-real-host needs -relay wss://<name>[:port][/path]"; exit 2; }
  [[ $REAL_HOST =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~-]+)*$ ]] || { echo "-real-host needs -host https://<name>[:port][/path]"; exit 2; }
  [ -t 0 ] && [ -t 1 ] || { echo "-real-host asks before it starts, at a terminal. Run it yourself, at a terminal, with no redirect"; exit 2; }
elif [ -n "$REAL_RELAY$REAL_HOST" ]; then
  echo "-relay and -host go only with -real-host"; exit 2
fi

PORT=${DELIVERY_PORT:-10548}
case "$PORT" in ''|*[!0-9]*) echo "DELIVERY_PORT is not a port number"; exit 2;; esac
PORT=$((10#$PORT))
[ "$PORT" -ge 1024 ] && [ "$PORT" -le 65533 ] || { echo "DELIVERY_PORT is not a port number from 1024 to 65533"; exit 2; }
BASE=http://127.0.0.1:$PORT
FAKE=http://127.0.0.1:$((PORT + 1))   # a second test host, which serves other bytes under a hash
DEAD=http://127.0.0.1:$((PORT + 2))   # nothing listens here
if [ "$REAL" = 1 ]; then RELAY=$REAL_RELAY HOST=$REAL_HOST; else RELAY=ws://127.0.0.1:$PORT HOST=$BASE; fi
for tool in nak curl go "$PY"; do
  command -v "$tool" >/dev/null 2>&1 || { echo "this trial needs $tool, and it is not here"; exit 2; }
done
# nak signs with this variable when it is set, and with a key of this
# machine when it is not. So it is cleared here, and set for one command
# at a time.
unset NOSTR_SECRET_KEY BEAN_DIR
unset HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy
export NO_PROXY=127.0.0.1,localhost no_proxy=127.0.0.1,localhost
umask 077

T=$(mktemp -d)
SERVER= FAKESERVER=
cleanup() {
  # In the mode for a real host, take back each package that is still on
  # record, also after a stop half way.
  # When the host keeps one, the record of its key goes to a file that
  # stays, and the script says how to take it back.
  local h host left
  if [ "$REAL" = 1 ] && [ -s "$T/sender/client/uploads" ]; then
    echo "At the end: the script takes back what it left on the blob host."
    [ -s "$T/sender/client/wrap.json" ] && echo "  The notice stays on $REAL_RELAY until it expires, unless the relay deletes it earlier."
    for h in $(cut -d' ' -f1 "$T/sender/client/uploads" | sort -u); do
      take_back "$T/sender/client" "$h" | sed 's/^/  /'
    done
    if [ -s "$T/sender/client/uploads" ]; then
      left=$(mktemp "${TMPDIR:-/tmp}/delivery-uploads.XXXXXX") && cp "$T/sender/client/uploads" "$left"
      echo "NOT all taken back. The keys of what is left are in $left. For each package, this deletes it:"
      cut -d' ' -f1,2 "$left" | sort -u | while read -r h host; do echo "  $(undo_command "$left" "$h" "$host")"; done
      echo "Then check that the host answers 404: curl -s -o /dev/null -w '%{http_code}' <host>/<hash>"
      rm -rf "$T"; exit 1
    fi
  fi
  [ -n "$SERVER" ] && kill "$SERVER" 2>/dev/null && wait "$SERVER" 2>/dev/null
  [ -n "$FAKESERVER" ] && kill "$FAKESERVER" 2>/dev/null && wait "$FAKESERVER" 2>/dev/null
  rm -rf "$T"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP
stop() { echo "STOPPED: $*"; exit 1; }
failed() { echo "FAILED: $*"; exit 1; }
held() { echo "   held: $*"; }

# ---------- tools that the client uses ----------
sha() { "$PY" -I -B -c 'import hashlib, sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' "$1"; }
size() { "$PY" -I -B -c 'import os, sys; print(os.path.getsize(sys.argv[1]))' "$1"; }
# allowed <URL>: the client talks to its own test server only, or, in the
# mode for a real host, to the relay and the host that the person named.
allowed() {
  if [ "$REAL" = 1 ]; then
    case "$1" in "$REAL_RELAY"|"$REAL_HOST"|"$REAL_HOST"/*) return 0;; esac
  else
    case "$1" in "ws://127.0.0.1:$PORT"|"$BASE"|"$BASE"/*|"$FAKE"|"$FAKE"/*|"$DEAD"|"$DEAD"/*|"ws://127.0.0.1:$((PORT + 2))") return 0;; esac
  fi
  echo "this address is not one that the client may use: $1"; return 1
}
# web <curl arguments>: no proxy and no curlrc, a URL as it is written,
# no redirect, http or https only.
web() { curl -q -g -sS --noproxy '*' --proto '=http,https' --max-redirs 0 --connect-timeout 10 --max-time 120 "$@"; }
# last <file>: the last line of an error that is not empty, cut short.
# Only printable ASCII: a host's words never reach the terminal as they are.
last() { local m; m=$(grep -v '^[[:space:]]*$' "$1" 2>/dev/null | tail -1 | sed 's/.*: //' | LC_ALL=C tr -cd ' -~' | cut -c1-120); echo "${m:-no reason given}"; }
# status <URL>: the HTTP code of a GET, or 000 when nothing answered.
status() { web -o /dev/null -w '%{http_code}' "$1" 2>/dev/null; }
new_key() { local k; k=$(nak key generate </dev/null 2>/dev/null); [[ $k =~ ^[0-9a-f]{64}$ ]] && echo "$k"; }
# secret <file>: a delivery key from its file, or nothing, so that no nak
# command signs with the default key of this machine.
secret() { local k; k=$(cat "$1" 2>/dev/null); [[ $k =~ ^[0-9a-f]{64}$ ]] && echo "$k"; }
# The secret goes on standard input, never on a command line.
pub() { printf '%s\n' "$1" | nak key public 2>/dev/null; }
jitter() { echo $(( $(od -An -N4 -tu4 /dev/urandom | tr -d ' ') % 172800 )); }

# The reader's checks of each layer, on bytes from the relay. JSON with a
# member twice is refused. A number must be a whole number, never a float,
# NaN or a bool. Exit 1: not well formed; 3: the
# seal and the notice name two keys; 4: expired; 5: not the pinned sender;
# 6: not for this reader.
LAYER=$(cat <<'PYEOF'
import json, re, sys
HEX = re.compile(r"[0-9a-f]{64}")
SIG = re.compile(r"[0-9a-f]{128}")
B64 = re.compile(r"[A-Za-z0-9+/]+={0,2}")
TIME = re.compile(r"[1-9][0-9]{0,11}")
SHARE = re.compile(r"sha256:[0-9a-f]{64}")
KIND, MAX = int(sys.argv[1]), int(sys.argv[2])
layer, path, args = sys.argv[3], sys.argv[4], sys.argv[5:]
def once(pairs):
    d = {}
    for k, v in pairs:
        if k in d:
            raise ValueError
        d[k] = v
    return d
def load(text):
    return json.loads(text, object_pairs_hook=once)
def num(v, lo, hi):
    return type(v) is int and lo <= v <= hi
def form(v, rx):
    return type(v) is str and rx.fullmatch(v) is not None
def event(ev, keys, kind):
    if type(ev) is not dict or set(ev) != keys or not num(ev["kind"], kind, kind):
        raise ValueError
    if not form(ev["pubkey"], HEX) or not num(ev["created_at"], 0, 2**32) or type(ev["content"]) is not str:
        raise ValueError
    if "id" in keys and not (form(ev["id"], HEX) and form(ev["sig"], SIG)):
        raise ValueError
def tags(ev, names):
    t = ev["tags"]
    if type(t) is not list or len(t) != len(names):
        raise ValueError
    got = {}
    for x in t:
        if type(x) is not list or len(x) != 2 or not all(type(y) is str for y in x) or x[0] not in names or x[0] in got:
            raise ValueError
        got[x[0]] = x[1]
    return got
try:
    raw = open(path, "rb").read()
    if len(raw) > 65536:
        sys.exit(1)
    ev = load(raw.decode("utf-8"))
    signed = {"id", "pubkey", "created_at", "kind", "tags", "content", "sig"}
    if layer == "wrap":
        me, now = args[0], int(args[1])
        event(ev, signed, 1059)
        t = tags(ev, {"p", "expiration"})
        if not form(ev["content"], B64) or not form(t["expiration"], TIME):
            sys.exit(1)
        if t["p"] != me:
            sys.exit(6)
        print(ev["pubkey"], t["expiration"], ev["id"])
        print(ev["content"])
        if int(t["expiration"]) <= now:
            sys.exit(4)
    elif layer == "seal":
        event(ev, signed, 13)
        t = tags(ev, {"expiration"})
        if not form(ev["content"], B64) or t["expiration"] != args[0]:
            sys.exit(1)
        print(ev["pubkey"])
        print(ev["content"])
    elif layer == "rumor":
        seal, pinned = args
        event(ev, {"pubkey", "created_at", "kind", "tags", "content"}, KIND)
        if ev["pubkey"] != seal:
            sys.exit(3)
        if seal != pinned:
            sys.exit(5)
        c = ev["content"]
        if len(c) > 512 or any(not (0x20 <= ord(ch) <= 0x7e) for ch in c):
            sys.exit(1)
        n = load(c)
        if type(n) is not dict or set(n) != {"v", "sha256", "size", "share"} or not num(n["v"], 0, 0):
            sys.exit(1)
        if not form(n["sha256"], HEX) or not num(n["size"], 1, MAX) or not form(n["share"], SHARE):
            sys.exit(1)
        print(n["sha256"], n["size"], n["share"])
    else:
        sys.exit(2)
except (ValueError, KeyError, TypeError, IndexError, UnicodeDecodeError, RecursionError):
    sys.exit(1)
PYEOF
)
layer() { "$PY" -I -B -c "$LAYER" "$KIND" "$MAX" "$@"; }

# The second test host, for the cases only: it takes any upload, and
# serves what the script put in its folder under a hash. It logs each
# request.
FAKEHOST=$(cat <<'PYEOF'
import hashlib, http.server, json, os, re, sys
folder, port = sys.argv[1], int(sys.argv[2])
class Host(http.server.BaseHTTPRequestHandler):
    def file(self):
        name = self.path[1:]
        return os.path.join(folder, name) if re.fullmatch(r"[0-9a-f]{64}", name) else None
    def answer(self, code, body=b""):
        self.send_response(code)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def do_GET(self):
        f = self.file()
        if self.path == "/":
            self.answer(200)
        elif f and os.path.isfile(f):
            self.answer(200, open(f, "rb").read())
        else:
            self.answer(404)
    def do_PUT(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        if b"HOSTILE" in body:
            return self.answer(500, b"\x1b[2J\x1b[31mcall this number to fix it")
        self.answer(200, json.dumps({"sha256": hashlib.sha256(body).hexdigest(), "size": len(body)}).encode())
    def do_DELETE(self):
        f = self.file()
        if f and os.path.isfile(f):
            os.remove(f)
        self.answer(200)
    def log_message(self, *_):
        print(self.command, self.path, flush=True)
http.server.HTTPServer(("127.0.0.1", port), Host).serve_forever()
PYEOF
)

# ---------- the client ----------

# wrap_to <seal key> <author's public key> <reader's delivery key> <content> <expiration> <relay> <out>:
# NIP-59 by hand. A rumor of the project's kind, a seal of kind 13 that the
# seal key signs, and a wrap of kind 1059 that a new key signs. The seal
# and the wrap carry the same expiration, which `nak gift wrap` cannot set.
# Each has its own time, up to two days in the past. It publishes the wrap.
wrap_to() {
  local seal
  seal=$(seal_for "$1" "$2" "$3" "$4" "$5") || return 1
  wrap_seal "$seal" "$3" "$5" "$6" "$7"
}
# seal_for <seal key> <author's public key> <reader's delivery key> <content> <expiration>: prints the seal.
seal_for() {
  local now rumor sealc cf
  now=$(date +%s)
  # The notice goes to nak in a file, so that no other user sees it on a
  # command line.
  cf=$(mktemp) && printf %s "$4" >"$cf" || return 1
  rumor=$(nak event --no-sign -a "$2" -k "$KIND" --ts "$now" -c "@$cf" </dev/null 2>/dev/null); rm -f "$cf"
  [ -n "$rumor" ] || return 1
  sealc=$(printf %s "$rumor" | NOSTR_SECRET_KEY=$1 nak encrypt -p "$3" 2>/dev/null) || return 1
  NOSTR_SECRET_KEY=$1 nak event -k 13 --ts $((now - $(jitter))) -t "expiration=$5" -c "$sealc" </dev/null 2>/dev/null
}
# wrap_seal <seal> <reader's delivery key> <expiration> <relay> <out> [key to encrypt to]:
# wraps a seal with a new key, and publishes it. The last argument is for
# a case only: a wrap tagged to the reader, and encrypted to another key.
# With an empty relay it publishes nothing, and only writes the wrap.
wrap_seal() {
  local ot wrapc
  ot=$(new_key) || return 1
  wrapc=$(printf %s "$1" | NOSTR_SECRET_KEY=$ot nak encrypt -p "${6:-$2}" 2>/dev/null) || return 1
  NOSTR_SECRET_KEY=$ot nak event --auth -k 1059 --ts $(( $(date +%s) - $(jitter) )) -p "$2" -t "expiration=$3" -c "$wrapc" ${4:+"$4"} </dev/null >"$5" 2>"$5.err"
}

# take_back <my folder> <hash> [host [key]]: the sender deletes a package
# with the key of each upload of it on record, at each host or at one. With
# a key, it uses that one upload's key only. Only a fetch that the host
# answers with 404 shows that it is gone: `nak blossom delete` exits 0 also
# when nothing was deleted.
take_back() {
  local me=$1 h=$2 onlyhost=${3:-} onlykey=${4:-} host k code bad=0 any=0
  [[ $h =~ ^[0-9a-f]{64}$ ]] || { echo "take back: a hash is 64 hex digits"; return 2; }
  [ -f "$me/uploads" ] || { echo "take back: there is no upload on record"; return 1; }
  pick() { awk -v h="$h" -v o="$1" -v k="$onlykey" '$1 == h && $2 == o && (k == "" || $3 == k)' "$me/uploads"; }
  for host in $(awk -v h="$h" -v o="$onlyhost" '$1 == h && (o == "" || $2 == o) { print $2 }' "$me/uploads" | sort -u); do
    any=1
    while read -r _ _ k _; do
      NOSTR_SECRET_KEY=$k nak blossom --server "$host" delete "$h" </dev/null >/dev/null 2>&1
    done < <(pick "$host")
    code=$(status "$host/$h")
    if [ "$code" = 404 ]; then
      pick "$host" >"$me/uploads.gone"
      grep -vxF -f "$me/uploads.gone" "$me/uploads" >"$me/uploads.new"; mv "$me/uploads.new" "$me/uploads"; rm -f "$me/uploads.gone"
      echo "taken back: $host answers 404 for $h"
    else
      echo "NOT taken back: $host answers $code for $h. The key of the upload stays on record."
      bad=1
    fi
  done
  [ "$any" = 1 ] || { echo "take back: no upload of $h is on record"; return 1; }
  return $bad
}

# undo_command <uploads file> <hash> <host>: a command that a person can
# run to delete a package at one host, with each key of an upload of it on
# record. It shows no key.
undo_command() { echo "awk '\$1 == \"$2\" && \$2 == \"$3\" { print \$3 }' '$1' | while read -r k; do NOSTR_SECRET_KEY=\$k nak blossom --server $3 delete $2; done"; }

# undo <my folder> <hash> <host> <key>: send takes back the upload that it
# just made, with that upload's key only. An earlier upload of the same
# file stays.
undo() {
  take_back "$@" >"$1/takeback.txt" && { sed 's/^/  /' "$1/takeback.txt"; return 0; }
  sed 's/^/  /' "$1/takeback.txt"
  if [ "$(awk -v h="$2" -v o="$3" '$1 == h && $2 == o' "$1/uploads" | wc -l)" -gt 1 ]; then
    echo "  The host may still serve it for an earlier upload of the same file. This takes back each upload of it:"
    echo "  $(undo_command "$1/uploads" "$2" "$3")"
  else
    echo "  A sealed copy is left on $3, under $2, until the host deletes it. This tries again:"
    echo "  $(undo_command "$1/uploads" "$2" "$3")"
  fi
}

# send <my folder> <relay> <host> <reader's delivery key> <file> <share id>
send() {
  local me=$1 relay=$2 host=$3 to=$4 file=$5 share=$6 key h n k exp content code
  [[ $to =~ ^[0-9a-f]{64}$ ]] || { echo "send: the reader's delivery key is not 64 hex digits. Nothing was sent"; return 2; }
  [[ $share =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "send: a share id is sha256: and 64 hex digits, as bean prints it after share record. Nothing was sent"; return 2; }
  [ -f "$file" ] && [ ! -L "$file" ] || { echo "send: $file is not a file. Nothing was sent"; return 2; }
  # A package of bean sealed to an address is an age file whose first
  # stanza is mlkem768x25519 or X25519. This refuses plain text, a key file with a passphrase
  # and a package sealed with words, which are scrypt. It cannot tell one
  # package sealed to an address from another.
  head -c 22 "$file" | cmp -s - <(printf 'age-encryption.org/v1\n') || { echo "send: $file is not a sealed package: it does not start as an age file does. Nothing was sent"; return 2; }
  LC_ALL=C sed -n '2p;2q' "$file" 2>/dev/null | LC_ALL=C grep -Eq '^-> (mlkem768x25519|X25519) ' || { echo "send: $file is not sealed to an address: it may be a key file with a passphrase, or a package sealed with words. Nothing was sent"; return 2; }
  allowed "$relay" && allowed "$host" || { echo "send: nothing was sent"; return 2; }
  key=$(secret "$me/delivery.key") || { echo "send: there is no delivery key in $me. Nothing was sent"; return 2; }
  h=$(sha "$file"); n=$(size "$file")
  [ "$n" -ge 1 ] && [ "$n" -le "$MAX" ] || { echo "send: the file is empty or larger than 64 MiB. Nothing was sent"; return 2; }
  k=$(new_key) || { echo "send: nak made no key. Nothing was sent"; return 1; }
  # The expiration is in clear text on the wrap. It is rounded up to a
  # whole hour, so that it does not give the time of the send.
  exp=$(( ($(date +%s) + EXPIRY + 3599) / 3600 * 3600 ))
  # The key of the upload is on record before the upload, so that a stop
  # half way still leaves the way to take the package back.
  echo "$h $host $k" >>"$me/uploads"
  if ! NOSTR_SECRET_KEY=$k nak blossom --server "$host" upload "$file" </dev/null >"$me/upload.json" 2>"$me/upload.err"; then
    code=$(status "$host/$h")
    if [ "$code" = 200 ]; then
      echo "send: the upload did not end well, and the host serves $h, perhaps from an earlier upload. Nothing was sent to the relay. This deletes it:"
      echo "  $(undo_command "$me/uploads" "$h" "$host")"
    else
      grep -vxF "$h $host $k" "$me/uploads" >"$me/uploads.new"; mv "$me/uploads.new" "$me/uploads"
      echo "send: the host did not take the package (it said: $(last "$me/upload.err")). Nothing was sent"
    fi
    return 1
  fi
  # Read it back by its hash, and compare.
  web -o - "$host/$h" 2>/dev/null | head -c $((n + 1)) >"$me/readback"
  if [ "$(size "$me/readback")" != "$n" ] || [ "$(sha "$me/readback")" != "$h" ]; then
    echo "send: the host does not serve back the bytes that were sent. Nothing was sent to the relay"
    undo "$me" "$h" "$host" "$k"
    return 1
  fi
  content=$(printf '{"v":0,"sha256":"%s","size":%s,"share":"%s"}' "$h" "$n" "$share")
  if ! wrap_to "$key" "$(pub "$key")" "$to" "$content" "$exp" "$relay" "$me/wrap.json"; then
    echo "send: the relay did not take the notice (it said: $(last "$me/wrap.json.err"))"
    undo "$me" "$h" "$host" "$k"
    return 1
  fi
  echo "sent: $n bytes to $host, SHA-256 $h"
  echo "  and one notice to $relay, for the delivery key ${to:0:12}…, which expires at $(date -r "$exp" '+%Y-%m-%d %H:%M %Z' 2>/dev/null || date -d "@$exp" '+%Y-%m-%d %H:%M %Z')"
  echo "  The key of this upload is kept in $me/uploads. This takes the package back:"
  echo "  $(undo_command "$me/uploads" "$h" "$host")"
  echo "  Then check that the host answers 404: curl -s -o /dev/null -w '%{http_code}' $host/$h"
}

# done_with <my folder> <wrap id>: put a wrap on the seen list.
done_with() { echo "$2" >>"$1/seen"; }

# receive <my folder> <relay> <host> <sender's delivery key> <sender's eight identity words> <out folder>
receive() {
  local me=$1 relay=$2 host=$3 from=$4 words=$5 out=$6 key mine now line part wpub wexp wid wcont spub scont fields sha sz share code rc f
  local total=0 seen=0 got=0 form=0 expired=0 noopen=0 forged=0 stranger=0 notmine=0 gone=0 nohost=0 refusedhost=0 other=0 exists=0 unwritten=0
  [[ $from =~ ^[0-9a-f]{64}$ ]] || { echo "receive: the sender's delivery key is not 64 hex digits"; return 2; }
  [[ $words =~ ^[a-z]+( [a-z]+){7}$ ]] || { echo "receive: the sender's identity words are not eight words in lower case"; return 2; }
  [ -d "$out" ] || { echo "receive: $out is not a folder"; return 2; }
  [[ $out =~ ^[A-Za-z0-9._/+@][A-Za-z0-9._/+@-]*$ ]] || { echo "receive: name the out folder with letters, digits and . _ / + @ - only, and not with - first, so that the printed command is safe to copy"; return 2; }
  allowed "$relay" && allowed "$host" || return 2
  key=$(secret "$me/delivery.key") || { echo "receive: there is no delivery key in $me"; return 2; }
  mine=$(pub "$key"); now=$(date +%s)
  touch "$me/seen"
  NOSTR_SECRET_KEY=$key nak req --auth -k 1059 -p "$mine" -l 1000 "$relay" </dev/null 2>"$me/req.err" | head -c 16777216 >"$me/wraps"
  case "${PIPESTATUS[0]}" in 0|141) ;; *) false;; esac || { echo "receive: the relay did not answer (it said: $(last "$me/req.err")). Nothing was fetched"; return 1; }
  # nak req exits 0 also when the relay closes the request, so its words
  # are read too. A refusal is never an empty inbox.
  ! grep -q 'CLOSED\|auth failed' "$me/req.err" || { echo "receive: the relay refused the request (it said: $(last "$me/req.err")). Nothing was fetched"; return 1; }
  while IFS= read -r line || [ -n "$line" ]; do
    total=$((total + 1))
    printf '%s' "$line" >"$me/l.json"
    layer wrap "$me/l.json" "$mine" "$now" >"$me/l.out"; rc=$?
    case $rc in 0|4) ;; 6) notmine=$((notmine + 1)); continue;; *) form=$((form + 1)); continue;; esac
    # nak verify exits 0 on JSON that it cannot parse, so the strict parse
    # of layer comes first, on the same bytes.
    nak verify <"$me/l.json" >/dev/null 2>&1 || { form=$((form + 1)); continue; }
    { read -r wpub wexp wid; read -r wcont; } <"$me/l.out"
    # A wrap goes on the seen list only at an end that no later run can
    # change: refused for what it is, there already, or written. A fetch or
    # a write that fails, an expiry by this machine's clock, and a stop half
    # way leave it off, so the next run tries again. The id of a wrap whose
    # signature fails is no one's, and stays off.
    if grep -qxF "$wid" "$me/seen"; then seen=$((seen + 1)); continue; fi
    [ "$rc" = 4 ] && { expired=$((expired + 1)); continue; }
    printf '%s' "$wcont" | NOSTR_SECRET_KEY=$key nak decrypt -p "$wpub" 2>/dev/null | head -c 65537 >"$me/s.json"
    [ "${PIPESTATUS[1]}" = 0 ] || { noopen=$((noopen + 1)); done_with "$me" "$wid"; continue; }
    layer seal "$me/s.json" "$wexp" >"$me/s.out" && nak verify <"$me/s.json" >/dev/null 2>&1 || { form=$((form + 1)); done_with "$me" "$wid"; continue; }
    { read -r spub; read -r scont; } <"$me/s.out"
    printf '%s' "$scont" | NOSTR_SECRET_KEY=$key nak decrypt -p "$spub" 2>/dev/null | head -c 65537 >"$me/r.json"
    [ "${PIPESTATUS[1]}" = 0 ] || { noopen=$((noopen + 1)); done_with "$me" "$wid"; continue; }
    fields=$(layer rumor "$me/r.json" "$spub" "$from"); rc=$?
    # A key that is not the pinned sender stays off the seen list: a pin
    # that was typed wrong, and is then put right, still finds the notice.
    case $rc in 0) ;; 3) forged=$((forged + 1)); done_with "$me" "$wid"; continue;; 5) stranger=$((stranger + 1)); continue;; *) form=$((form + 1)); done_with "$me" "$wid"; continue;; esac
    read -r sha sz share <<<"$fields"
    # Fetch by the hash from the one host that this reader accepted, no
    # more than the stated size.
    rm -f "$me/blob" "$me/blob.head"
    web -D "$me/blob.head" -o - "$host/$sha" 2>/dev/null | head -c $((sz + 1)) >"$me/blob"
    code=$(sed -n '1s/^HTTP\/[0-9.]* \([0-9][0-9][0-9]\).*/\1/p' "$me/blob.head" 2>/dev/null)
    case "$code" in
      200) ;;
      404) gone=$((gone + 1)); continue;;
      '') nohost=$((nohost + 1)); continue;;
      *) refusedhost=$((refusedhost + 1)); continue;;
    esac
    if [ "$(sha "$me/blob")" != "$sha" ]; then other=$((other + 1)); continue; fi
    # A new file, over no file: a hard link fails when the name is taken.
    # The link is made in the out folder itself, so one file system holds both.
    f=$out/$sha.bean
    if [ -e "$f" ]; then exists=$((exists + 1)); done_with "$me" "$wid"; continue; fi
    part=$(mktemp "$out/.receive.XXXXXX" 2>/dev/null) && cp "$me/blob" "$part" 2>/dev/null && ln "$part" "$f" 2>/dev/null
    rc=$?; [ -n "${part:-}" ] && rm -f "$part"
    [ "$rc" = 0 ] || { unwritten=$((unwritten + 1)); continue; }
    done_with "$me" "$wid"
    got=$((got + 1))
    echo "received $f"
    echo "  $sz bytes from $host, SHA-256 $sha"
    echo "  The notice names a share whose id starts ${share:7:12}. That shows only that the sender's delivery key named it."
    echo "  The person checks it next, with their own key file, and the share id that the sender told them by another way:"
    echo "  bean check-bundle -key <your key file> -signer \"$words\" -share <the share id from the sender> \"$f\""
  done <"$me/wraps"
  rm -f "$me/blob" "$me/blob.head" "$me/l.json" "$me/l.out" "$me/s.json" "$me/s.out" "$me/r.json"
  echo "receive: notices from the relay: $total. Packages received: $got. Seen before, and skipped: $seen."
  [ $((total - got - seen)) = 0 ] && return 0
  echo "  refused, and nothing of them is shown:"
  [ "$form" = 0 ] || echo "  $form not well formed"
  [ "$expired" = 0 ] || echo "  $expired expired, by this machine's clock"
  [ "$notmine" = 0 ] || echo "  $notmine not for this delivery key"
  [ "$noopen" = 0 ] || echo "  $noopen do not open with this delivery key"
  [ "$forged" = 0 ] || echo "  $forged forged: the seal's signer is not the key that the notice names"
  [ "$stranger" = 0 ] || echo "  $stranger from a key that is not the pinned sender, and the next run looks again"
  [ "$gone" = 0 ] || echo "  $gone the host has no blob under that hash, and the next run tries again"
  [ "$nohost" = 0 ] || echo "  $nohost the host did not answer, and the next run tries again"
  [ "$refusedhost" = 0 ] || echo "  $refusedhost the host did not serve the blob, and the next run tries again"
  [ "$other" = 0 ] || echo "  $other the host served other bytes than the notice names, and the next run tries again"
  [ "$exists" = 0 ] || echo "  $exists a file of that name is there already, so nothing was written"
  [ "$unwritten" = 0 ] || echo "  $unwritten could not be written in $out, and the next run tries again"
  [ $((form + notmine + noopen + forged + exists + gone + other + expired)) = 0 ] || echo "  If a refused one should have come from your sender, ask them by another way to send again. For an expired one, check this machine's clock too."
  [ "$stranger" = 0 ] || echo "  For a key that is not the pinned sender: check your sender's delivery key by another way. Never pin a key from a notice."
  return 0
}

# ---------- the run ----------
mkdir -p "$T/bin" "$T/sender/client" "$T/reader/client" "$T/reader/in" "$T/third/client" "$T/stranger/client" "$T/fakehost"
(cd "$ROOT" && GOPROXY=off GOTOOLCHAIN=local go build -o "$T/bin/" ./cmd/bean) >"$T/build.txt" 2>&1 \
  || stop "bean was not built without a fetch. Build it once yourself (\`make build\`: that step may fetch), and then run this script again. $(tail -1 "$T/build.txt")"
# The people call this bean by its path. The client functions never call
# bean at all.
BEAN=$T/bin/bean

if [ "$REAL" = 1 ]; then
  echo "This run uses a relay and a blob host that you named, with made-up data only."
  echo "It leaves:"
  echo "- on $REAL_HOST: one sealed package of made-up readings, about 4 KB, and one blob of 1 KiB of random bytes."
  echo "  The host keeps each until it is deleted. The script deletes both at its end, also after Ctrl-C, and says what the host answered."
  echo "  It also asks /list for the blob of a made-up key, and asks a second made-up key to delete the blob."
  echo "- on $REAL_RELAY: one notice of kind 1059 to a made-up key, until it expires one to two hours after it is sent, if the relay keeps to the expiration."
  echo "  The client of trial 1 asks for no delete of a notice. Three made-up keys do AUTH: the reader's asks for that notice, a third key asks for it too, and the wrap's key publishes it."
  echo "- The script uses no proxy, whatever your environment says. So both hosts see this machine's own network address."
  echo "- in the logs of both hosts: the times, the sizes, the made-up keys and this machine's network address."
  echo "- on this machine, only if the host keeps a blob that the script asked it to delete:"
  echo "  a file in ${TMPDIR:-/tmp} with the keys of those uploads. The script then names it, says how to delete the blob, and exits 1."
  printf 'Press Enter to go on, or Ctrl-C to stop. '
  answer=x; read -r answer || echo
  [ -z "$answer" ] || { echo "Stopped before the start: nothing was sent."; exit 130; }
else
  for p in "$BASE" "$FAKE" "$DEAD"; do
    web --max-time 5 -o /dev/null "$p/" 2>/dev/null
    [ $? = 7 ] || stop "something listens at $p already: the script starts its own servers, and uses no other. Set DELIVERY_PORT"
  done
  nak serve --blossom --auth --hostname 127.0.0.1 --port "$PORT" >"$T/server.txt" 2>&1 </dev/null &
  SERVER=$!
  "$PY" -I -B -c "$FAKEHOST" "$T/fakehost" "$((PORT + 1))" >"$T/fake.log" 2>&1 </dev/null &
  FAKESERVER=$!
  for _ in $(seq 20); do grep -q "relay running" "$T/server.txt" && [ "$(status "$FAKE/")" = 200 ] && break; sleep 0.5; done
  grep -q "relay running" "$T/server.txt" || stop "the test server did not start: $(tail -1 "$T/server.txt")"
  [ "$(status "$FAKE/")" = 200 ] || stop "the second test host did not start: $(tail -1 "$T/fake.log")"
  echo "1. A test relay and blob host run at 127.0.0.1:$PORT ($(nak --version </dev/null 2>/dev/null)), with AUTH."
  echo "   A second test host at port $((PORT + 1)) serves other bytes under a hash. Nothing listens at port $((PORT + 2)). All stop when this script ends."
fi

# 2. The two people: a log each, made-up readings, the reader's address.
S=$T/sender R=$T/reader
"$BEAN" -dir "$S/log" init </dev/null >/dev/null 2>&1 || stop "the sender's made-up log was not made"
"$BEAN" -dir "$S/log" add lab.hdl-cholesterol 61 -unit mg/dL -at 2026-11-01 >/dev/null 2>&1 || stop "a made-up reading was not added"
"$BEAN" -dir "$S/log" add lab.ldl-cholesterol 104 -unit mg/dL -at 2026-11-01 >/dev/null 2>&1 || stop "a made-up reading was not added"
"$BEAN" -dir "$R/log" init </dev/null >/dev/null 2>&1 || stop "the reader's made-up log was not made"
"$BEAN" -dir "$R/log" address -out "$R/bean.key" -plain </dev/null >"$R/address.txt" 2>&1 || stop "the reader's key file was not made"
"$BEAN" -dir "$T/third/log" init </dev/null >/dev/null 2>&1 || stop "a third made-up log was not made"
"$BEAN" -dir "$T/third/log" address -out "$T/third/bean.key" -plain </dev/null >/dev/null 2>&1 || stop "a third key file was not made"
ADDRESS=$(sed -n 's/^address \(age1[a-z0-9]*\)$/\1/p' "$R/address.txt")
ADDRESS_WORDS=$(sed -n 's/^address words //p' "$R/address.txt")
WORDS=$("$BEAN" -dir "$S/log" whoami 2>/dev/null | sed -n 's/^identity words //p')
[ -n "$ADDRESS" ] && [ -n "$ADDRESS_WORDS" ] && [ -n "$WORDS" ] || stop "bean did not print an address, its words, or identity words"
echo "2. Two made-up people each have a log. The sender has two made-up readings, and the reader a key file and an address."

# 3. A delivery key for each, used for nothing else, and two more for the
# cases: a third reader and a stranger.
for who in sender reader third stranger; do new_key >"$T/$who/client/delivery.key" || stop "nak made no key"; done
SENDER_PUB=$(pub "$(secret "$S/client/delivery.key")")
READER_PUB=$(pub "$(secret "$R/client/delivery.key")")
echo "3. Each person has a delivery key that nak made. The sender pins the reader's, and the reader pins the sender's."

# 4. The sender shares both readings, twice: two packages and two share ids.
share() {
  "$BEAN" -dir "$S/log" share -yes -for "$ADDRESS" -address-words "$ADDRESS_WORDS" -out "$1" -type 'lab.*' </dev/null 2>/dev/null | sed -n 's/^share record \(sha256:[0-9a-f]\{64\}\)$/\1/p'
}
SHARE1=$(share "$S/one.bean"); SHARE2=$(share "$S/two.bean")
[ -n "$SHARE1" ] && [ -n "$SHARE2" ] && [ "$SHARE1" != "$SHARE2" ] || stop "bean share did not print two share ids"
H1=$(sha "$S/one.bean")
echo "4. The sender ran bean share twice. Each package is sealed to the reader's address."
echo

# check <package> <share id> [key file]: the reader runs bean's check.
check() { "$BEAN" check-bundle -key "${3:-$R/bean.key}" -signer "$WORDS" -share "$2" "$1" 2>&1; }
# as_reader [host] [relay]: the reader runs receive, and the script shows
# its output.
as_reader() { receive "$R/client" "${2:-$RELAY}" "${1:-$HOST}" "$SENDER_PUB" "$WORDS" "$R/in" >"$T/recv.txt"; local rc=$?; sed 's/^/   | /' "$T/recv.txt"; return $rc; }
as_sender() { send "$S/client" "${3:-$RELAY}" "${2:-$HOST}" "$READER_PUB" "$1" "${4:-$SHARE1}" >"$T/send.txt"; local rc=$?; sed 's/^/   | /' "$T/send.txt"; return $rc; }
received() { sed -n 's/^received //p' "$T/recv.txt"; }
says() { grep -qF -- "$1" "$T/recv.txt"; }
# refused <count and class>: receive refused that many of that class, and
# received no package.
refused() { grep -qxF -- "  $1" "$T/recv.txt" && [ -z "$(received)" ]; }
FILE1=$R/in/$H1.bean

echo "case 1. The whole path, to bundle ok."
as_sender "$S/one.bean" || failed "send did not send"
as_reader || failed "receive did not run"
[ "$(received)" = "$FILE1" ] || failed "receive did not write the one package"
check "$FILE1" "$SHARE1" >"$T/check.txt"; rc=$?
sed 's/^/   bean: /' "$T/check.txt" | tail -4
[ $rc = 0 ] && grep -qx 'bundle ok' "$T/check.txt" \
  && grep -qF -- "-signer: the signer's identity words are the eight words that you gave." "$T/check.txt" \
  && grep -qF -- "-share: this is the share whose whole id you gave." "$T/check.txt" || failed "bean did not say bundle ok with both match lines"
held "bean says bundle ok, with the line for the signer and the line for the share."
NOSTR_SECRET_KEY=$(secret "$R/client/delivery.key") nak req --auth -k 1059 -p "$READER_PUB" "$RELAY" </dev/null 2>/dev/null >"$T/onrelay.jsonl"
WRAP_ID=$(sed -n 's/.*"id":"\([0-9a-f]\{64\}\)".*/\1/p' "$S/client/wrap.json")
grep -qF "\"id\":\"$WRAP_ID\"" "$T/onrelay.jsonl" || failed "the relay does not hold the notice"
for secretless in "$H1" "${SHARE1#sha256:}" "$SENDER_PUB" "$HOST" "${HOST#*://}" "$ADDRESS" "$WORDS"; do
  grep -F "\"id\":\"$WRAP_ID\"" "$T/onrelay.jsonl" | grep -qF -- "$secretless" && failed "the notice on the relay shows in clear text what it must hide"
done
held "the notice on the relay shows no hash, no share id, no sender key, no host, no address and no identity words."
check "$FILE1" "$SHARE1" "$T/third/bean.key" >"$T/check3.txt"; rc=$?
[ $rc != 0 ] && ! grep -qx 'bundle ok' "$T/check3.txt" || failed "a third key file opened the package"
grep -qF 'sealed to another address' "$T/check3.txt" || failed "bean did not say why a third key file does not open the package"
held "a third key file does not open the package: bean says that it was sealed to another address."

if [ "$REAL" = 0 ]; then
echo
echo "case 2. receive runs again: a notice seen before is skipped."
as_reader; says "Packages received: 0. Seen before, and skipped: 1." || failed "receive did not skip the notice that it saw"
held "it skips the notice, and writes nothing."

echo
echo "case 3. The same package is sent again: receive writes over no file."
as_sender "$S/one.bean" || failed "send did not send"
as_reader; refused "1 a file of that name is there already, so nothing was written" || failed "receive did not refuse to write over a file"
held "it refuses, and the file that is there stays."

echo
echo "case 4. A package with another share id than its own."
as_sender "$S/two.bean" "" "" "$SHARE1" || failed "send did not send"
as_reader; F2=$(received); [ -n "$F2" ] || failed "receive did not write the package"
check "$F2" "$SHARE1" >"$T/check.txt"; rc=$?
sed 's/^/   bean: /' "$T/check.txt" | grep -F -- '-share' | head -2
[ $rc = 1 ] && grep -q '^bundle REFUSED' "$T/check.txt" || failed "bean did not refuse a package of another share"
held "bean says bundle REFUSED."

echo
echo "case 5. A host serves other bytes under the hash: changed bytes, fewer bytes, more bytes, and to the sender."
n=0
for how in changed short long; do
  n=$((n + 1))
  case $how in
    changed) "$PY" -I -B -c 'import sys; b = bytearray(open(sys.argv[1], "rb").read()); b[-1] ^= 1; open(sys.argv[2], "wb").write(b)' "$S/one.bean" "$T/fakehost/$H1";;
    short) head -c $(( $(size "$S/one.bean") - 16 )) "$S/one.bean" >"$T/fakehost/$H1";;
    long) { cat "$S/one.bean"; head -c 4096 /dev/urandom; } >"$T/fakehost/$H1";;
  esac
  rm -f "$FILE1"
  as_sender "$S/one.bean" >/dev/null || failed "send did not send"
  # The notices of the rounds before are tried again, so the count grows.
  as_reader "$FAKE" | grep -F ' the host served'; refused "$n the host served other bytes than the notice names, and the next run tries again" || failed "receive took $how bytes"
  [ -e "$FILE1" ] && failed "receive wrote a file of $how bytes"
done
held "receive refuses each before any bean runs, and writes no file."
as_reader | tail -2; [ "$(received)" = "$FILE1" ] && grep -qxF "  2 a file of that name is there already, so nothing was written" "$T/recv.txt" || failed "receive did not try the three notices again at the good host"
held "the next receive, at a host that serves the right bytes, tries the three again: it writes the package once."
"$PY" -I -B -c 'import sys; b = bytearray(open(sys.argv[1], "rb").read()); b[0] ^= 1; open(sys.argv[2], "wb").write(b)' "$S/one.bean" "$T/fakehost/$H1"
as_sender "$S/one.bean" "$FAKE" && failed "send sent a package that the host does not serve back"
grep -qF 'the host does not serve back the bytes that were sent' "$T/send.txt" && grep -q '^  taken back: ' "$T/send.txt" && [ "$(status "$HOST/$H1")" = 200 ] || failed "send did not refuse a host that serves other bytes back, or took back more than that upload"
held "send reads the package back, refuses other bytes, sends no notice, and takes back that upload only: the first host still has its copy."

echo
echo "case 6. A forged notice: a stranger signs the seal, and the notice inside claims the sender's key."
NOTICE=$(printf '{"v":0,"sha256":"%s","size":%s,"share":"%s"}' "$H1" "$(size "$S/one.bean")" "$SHARE1")
EXP=$(( $(date +%s) + EXPIRY ))
wrap_to "$(secret "$T/stranger/client/delivery.key")" "$SENDER_PUB" "$READER_PUB" "$NOTICE" "$EXP" "$RELAY" "$T/forged.json" || stop "the forged notice was not published"
as_reader; refused "1 forged: the seal's signer is not the key that the notice names" || failed "receive took a forged notice"
held "it refuses."

echo
echo "case 7. A notice from a key that is not the pinned sender."
STRANGER=$(secret "$T/stranger/client/delivery.key"); THIRDKEY=$(secret "$T/third/client/delivery.key")
wrap_to "$STRANGER" "$(pub "$STRANGER")" "$READER_PUB" "$NOTICE" "$EXP" "$RELAY" "$T/stranger.json" || stop "the notice was not published"
as_reader; refused "1 from a key that is not the pinned sender, and the next run looks again" || failed "receive took a notice of a stranger"
held "it refuses, and shows nothing of it."
rm -f "$R/in/$H1.bean"
receive "$R/client" "$RELAY" "$HOST" "$(pub "$STRANGER")" "$WORDS" "$R/in" >"$T/recv.txt"
[ -n "$(received)" ] || failed "a stranger's notice was used up, so a pin put right could not find it"
rm -f "$R/in/$H1.bean"
held "the notice is not used up: with the stranger's key pinned, as if a pin were put right, receive takes it."

echo
echo "case 8. Hostile notices, each signed with the sender's own delivery key."
K=$(secret "$S/client/delivery.key"); ESC=$(printf '\033')
: >"$T/fake.log"
TAB=$(printf '\t'); SZ=$(size "$S/one.bean")
for hostile in \
  "{\"v\":0,\"sha256\":\"../../etc/passwd\",\"size\":10,\"share\":\"$SHARE1\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":1000000000000,\"share\":\"$SHARE1\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":$SZ,\"share\":\"$SHARE1\",\"url\":\"MARK-$FAKE/x\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":10,\"share\":\"MARK-${ESC}[2J\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",${TAB}\"size\":$SZ,\"share\":\"$SHARE1\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":$SZ,\"share\":\"$SHARE2\",\"share\":\"$SHARE1\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":$SZ.0,\"share\":\"$SHARE1\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":1e3,\"share\":\"$SHARE1\"}" \
  "{\"v\":false,\"sha256\":\"$H1\",\"size\":$SZ,\"share\":\"$SHARE1\"}" \
  "{\"v\":0,\"sha256\":\"$H1\",\"size\":true,\"share\":\"$SHARE1\"}"; do
  wrap_to "$K" "$SENDER_PUB" "$READER_PUB" "$hostile" "$EXP" "$RELAY" "$T/hostile.json" || stop "a hostile notice was not published"
done
# A seal whose signature is changed, and a seal whose expiration is not the wrap's.
SEAL=$(seal_for "$K" "$SENDER_PUB" "$READER_PUB" "$NOTICE" "$EXP") || stop "a seal was not made"
BADSIG=$("$PY" -I -B -c 'import json, sys
e = json.loads(sys.argv[1]); g = e["sig"]
e["sig"] = g[:-1] + ("0" if g[-1] != "0" else "1")
print(json.dumps(e, separators=(",", ":")))' "$SEAL")
wrap_seal "$BADSIG" "$READER_PUB" "$EXP" "$RELAY" "$T/hostile.json" || stop "a hostile notice was not published"
wrap_seal "$SEAL" "$READER_PUB" "$((EXP + 3600))" "$RELAY" "$T/hostile.json" || stop "a hostile notice was not published"
# A wrap tagged to the reader, and encrypted to a third key.
wrap_seal "$SEAL" "$READER_PUB" "$EXP" "$RELAY" "$T/hostile.json" "$(pub "$(secret "$T/third/client/delivery.key")")" || stop "a hostile notice was not published"
wrap_to "$K" "$SENDER_PUB" "$READER_PUB" "$NOTICE" "$(( $(date +%s) - 60 ))" "$RELAY" "$T/expired.json" || stop "an expired notice was not published"
as_reader "$FAKE"; refused "12 not well formed" && refused "1 expired, by this machine's clock" && refused "1 do not open with this delivery key" || failed "receive took a hostile notice"
grep -q MARK "$T/recv.txt" && failed "receive printed a part of a hostile notice"
grep -q "$ESC" "$T/recv.txt" && failed "receive printed a control character"
grep -q '^GET /[0-9a-f]' "$T/fake.log" && failed "receive fetched for a hostile notice"
as_reader >/dev/null; grep -qxF "  1 expired, by this machine's clock" "$T/recv.txt" || failed "receive put an expired notice on the seen list"
held "a bad hash, a huge size, an extra member, control characters, a member twice, a float, a bool, a changed seal signature, two expirations, one expired, one that does not open: each refused, nothing fetched, nothing printed."

echo
echo "case 9. A host or a relay that is not there."
as_sender "$S/one.bean" "$DEAD" && failed "send said that it sent to a host that is not there"
grep -qF 'the host did not take the package' "$T/send.txt" && ! grep -q "$DEAD" "$S/client/uploads" || failed "send left a record of an upload that did not happen"
held "send to a host that is not there: it says so, and sends no notice."
take_back "$S/client" "$H1" >/dev/null   # the earlier uploads of this file
as_sender "$S/one.bean" "" "ws://127.0.0.1:$((PORT + 2))" && failed "send said that it sent to a relay that is not there"
grep -qF 'the relay did not take the notice' "$T/send.txt" && grep -q '^  taken back: ' "$T/send.txt" && [ "$(status "$HOST/$H1")" = 404 ] || failed "send did not take the package back after the relay failed"
held "send to a relay that is not there: it uploads, the relay fails, and it takes the package back."
rm -f "$FILE1"
as_sender "$S/one.bean" >/dev/null || failed "send did not send"
as_reader "$DEAD"; refused "1 the host did not answer, and the next run tries again" || failed "receive did not say that the host did not answer"
held "receive from a host that is not there: it says so, and writes no file."
as_reader; [ "$(received)" = "$FILE1" ] || failed "receive did not try again once the host answered"
held "the next receive tries that notice again, and gets the package."
as_reader "" "ws://127.0.0.1:$((PORT + 2))" && failed "receive said that it read a relay that is not there"
held "receive from a relay that is not there: it says so."

echo
echo "case 10. The sender takes a package back before the reader fetches it, with the command that send printed."
rm -f "$FILE1"
as_sender "$S/one.bean" >/dev/null || failed "send did not send"
CMD=$(sed -n 's/^  \(awk .* delete [0-9a-f]\{64\}; done\)$/\1/p' "$T/send.txt")
[ -n "$CMD" ] || failed "send printed no command to take the package back"
echo "   \$ $CMD"
bash -c "$CMD" >/dev/null 2>&1
[ "$(status "$HOST/$H1")" = 404 ] || failed "the package is still on the host"
as_reader; refused "1 the host has no blob under that hash, and the next run tries again" && [ ! -e "$FILE1" ] || failed "receive did not say that the blob is gone"
held "the host no longer serves it, and receive says that the blob is gone."

echo
echo "case 11. send refuses a file that is not sealed to an address: the made-up readings, and a file with a passphrase."
"$BEAN" -dir "$S/log" ls >"$S/readings.txt" 2>&1
as_sender "$S/readings.txt" && failed "send sent a file that is not sealed"
grep -qF 'is not a sealed package' "$T/send.txt" || failed "send did not say that the file is not sealed"
{ printf 'age-encryption.org/v1\n-> scrypt bWFkZSB1cA 18\n'; head -c 64 /dev/urandom; } >"$S/passphrase.key"
as_sender "$S/passphrase.key" && failed "send sent an age file that is not sealed to an address"
grep -qF 'is not sealed to an address' "$T/send.txt" || failed "send did not say that the file is not sealed to an address"
held "it says so, and uploads nothing. So does an age file with a passphrase, such as a key file."
ln -s "$S/one.bean" "$S/link.bean"
as_sender "$S/link.bean" && failed "send sent a symbolic link"
grep -qF 'is not a file' "$T/send.txt" || failed "send did not say that a link is not a file"
held "send refuses a symbolic link: it sends the file that the person names, and no other."

echo
echo "case 12. What a host or a person gives does not reach the terminal or the shell as it is."
{ printf 'age-encryption.org/v1\n-> X25519 x\n'; echo HOSTILE; } >"$S/hostile.bean"
as_sender "$S/hostile.bean" "$FAKE" && failed "send said that it sent to a host that answered 500"
grep -q "$ESC" "$T/send.txt" && failed "send printed a control character of the host"
grep -qF 'call this number' "$T/send.txt" || failed "send did not give the host's answer"
held "send shows a host's error as printable text only."
mkdir -p "$T/o;x"
receive "$R/client" "$RELAY" "$HOST" "$SENDER_PUB" "$WORDS" "$T/o;x" >"$T/recv.txt" && failed "receive took an out folder whose name is not safe to copy"
grep -qF 'safe to copy' "$T/recv.txt" || failed "receive did not say why it refused the out folder"
(cd "$T" && mkdir -p -- -x && receive "$R/client" "$RELAY" "$HOST" "$SENDER_PUB" "$WORDS" -x) >"$T/recv.txt" && failed "receive took an out folder whose name starts with -"
grep -qF 'safe to copy' "$T/recv.txt" || failed "receive did not say why it refused the out folder -x"
held "receive refuses an out folder whose name would not be safe in the printed command, or would read as a flag."
bash "$0" -real-host -relay wss://relay.invalid -host https://host.invalid </dev/null >"$T/real.txt" 2>&1; rc=$?
[ "$rc" = 2 ] && grep -qF 'at a terminal' "$T/real.txt" || failed "the mode for a real host ran with no terminal"
held "the mode for a real host does not run with no terminal: it asks first."

echo
echo "case 13. What only a hostile relay, a hostile host or an address of no test server gives."
# A stand-in for the relay: nak req prints the wraps of a file. Every other
# nak command runs as it is.
stub() { if [ "$1" = req ]; then cat "$T/stub.jsonl"; else command nak "$@"; fi; }
# A wrap with a changed signature, and a wrap tagged to a third key. Each
# is built with no relay, so it is on no relay.
wrap_to "$K" "$SENDER_PUB" "$READER_PUB" "$NOTICE" "$EXP" "" "$T/w1.json" || stop "a wrap was not made"
wrap_to "$K" "$SENDER_PUB" "$(pub "$THIRDKEY")" "$NOTICE" "$EXP" "" "$T/w2.json" || stop "a wrap was not made"
"$PY" -I -B -c 'import json, sys
e = json.loads(open(sys.argv[1]).read()); g = e["sig"]
e["sig"] = g[:-1] + ("0" if g[-1] != "0" else "1")
print(json.dumps(e, separators=(",", ":")))' "$T/w1.json" >"$T/stub.jsonl"
grep -m1 '^{' "$T/w2.json" >>"$T/stub.jsonl"
nak() { stub "$@"; }
receive "$R/client" "$RELAY" "$FAKE" "$SENDER_PUB" "$WORDS" "$R/in" >"$T/recv.txt"
unset -f nak
# A relay that closes the request, as nak shows it: words on standard error, and exit 0.
nak() { if [ "$1" = req ]; then echo "$RELAY CLOSED: restricted: not for you" >&2; else command nak "$@"; fi; }
receive "$R/client" "$RELAY" "$HOST" "$SENDER_PUB" "$WORDS" "$R/in" >"$T/closed.txt"; rc=$?
unset -f nak
sed 's/^/   | /' "$T/closed.txt"
[ "$rc" = 1 ] && grep -qF 'the relay refused the request' "$T/closed.txt" || failed "receive took a refusal of the relay for an empty inbox"
sed 's/^/   | /' "$T/recv.txt" | grep -F '  1 '
refused "1 not well formed" && refused "1 not for this delivery key" || failed "receive took a wrap with a changed signature, or a wrap for another key"
held "a wrap with a changed signature, and a wrap for another key, that a relay hands over anyway: each refused. A relay that closes the request is no empty inbox."
# A host that serves more bytes than the notice states, whose SHA-256 the
# notice names. Only the cap at the stated size refuses them.
{ cat "$S/one.bean"; head -c 4096 /dev/urandom; } >"$T/long.bin"; LH=$(sha "$T/long.bin"); cp "$T/long.bin" "$T/fakehost/$LH"
wrap_to "$K" "$SENDER_PUB" "$READER_PUB" "{\"v\":0,\"sha256\":\"$LH\",\"size\":$SZ,\"share\":\"$SHARE1\"}" "$EXP" "$RELAY" "$T/long.json" || stop "a notice was not published"
as_reader "$FAKE" | grep -F 'other bytes'; [ ! -e "$R/in/$LH.bean" ] && says "the host served other bytes than the notice names" || failed "receive read more bytes than the notice states"
held "a host that serves more bytes than the notice states: receive reads no more than the size plus one byte, and refuses."
OUTSIDE=http://127.0.0.1:$((PORT + 3))
as_sender "$S/one.bean" "$OUTSIDE" && failed "send used an address of no test server"
grep -qF 'not one that the client may use' "$T/send.txt" && ! grep -qF "$OUTSIDE" "$S/client/uploads" || failed "send did not refuse an address of no test server"
receive "$R/client" "ws://127.0.0.1:$((PORT + 3))" "$HOST" "$SENDER_PUB" "$WORDS" "$R/in" >"$T/recv.txt" && failed "receive used an address of no test server"
grep -qF 'not one that the client may use' "$T/recv.txt" || failed "receive did not refuse an address of no test server"
held "send and receive refuse an address that is not one of the script's own three."

echo
echo "case 14. The reader's out folder cannot be written."
rm -f "$FILE1"
as_sender "$S/one.bean" >/dev/null || failed "send did not send"
chmod 500 "$R/in"
as_reader; chmod 700 "$R/in"
# The notice of case 10 is tried again too: its file is back on the host.
grep -q "^  [0-9]* could not be written in $R/in, and the next run tries again$" "$T/recv.txt" && [ -z "$(received)" ] || failed "receive did not say that it could not write"
as_reader; [ "$(received)" = "$FILE1" ] || failed "receive did not try again once the folder could be written"
held "it says so, and the next receive writes the package."
fi

# The three probes of the host. They check the server, not the client, and
# a run passes whatever they show.
echo
echo "Probes of the relay and the blob host. They are no check of the client: the run passes whatever they show."
THIRD=$(secret "$T/third/client/delivery.key")
NOSTR_SECRET_KEY=$THIRD nak req --auth -k 1059 -p "$READER_PUB" "$RELAY" </dev/null 2>"$T/third.err" >"$T/third.jsonl"; rc=$?
if [ "$rc" != 0 ] || grep -q 'CLOSED\|auth failed' "$T/third.err"; then
  echo "- The probe of the relay is inconclusive: the relay did not answer a third key, or refused it."
elif grep -qF "\"id\":\"$WRAP_ID\"" "$T/third.jsonl"; then
  grep -F "\"id\":\"$WRAP_ID\"" "$T/third.jsonl" | head -1 >"$T/third.json"
  layer wrap "$T/third.json" "$READER_PUB" 0 >"$T/third.out" || failed "the relay gave a third key another wrap than the one that it holds"
  { read -r wpub _; read -r wcont; } <"$T/third.out"
  printf '%s' "$wcont" | NOSTR_SECRET_KEY=$THIRD nak decrypt -p "$wpub" >/dev/null 2>&1 && failed "a third delivery key opened the reader's notice"
  echo "- The relay gave the reader's notice to a third key that asked for it. That key cannot open it."
else
  echo "- The relay did not give the reader's notice to a third key that asked for it by the p tag. Other ways to ask were not tried."
fi
head -c 1024 /dev/urandom >"$T/probe.bin"; PH=$(sha "$T/probe.bin")
K1=$(new_key) && K2=$(new_key) || stop "nak made no key"
# The probe's key goes on record first, so that a stop takes it back too.
echo "$PH $HOST $K1" >>"$S/client/uploads"
if NOSTR_SECRET_KEY=$K1 nak blossom --server "$HOST" upload "$T/probe.bin" </dev/null >/dev/null 2>&1 && [ "$(status "$HOST/$PH")" = 200 ]; then
  if web -o - "$HOST/list/$(pub "$K1")" 2>/dev/null | head -c 65536 | grep -qF "$PH"; then
    echo "- The host's /list names a key's blob to anyone who asks."
  else
    echo "- The host's /list did not name the blob."
  fi
  NOSTR_SECRET_KEY=$K2 nak blossom --server "$HOST" delete "$PH" </dev/null >/dev/null 2>&1
  case "$(status "$HOST/$PH")" in
    404) echo "- The host let another key than the uploader's delete a blob.";;
    200) echo "- The host did not let another key delete a blob.";;
    *) echo "- The probe of a delete is inconclusive: the host answered neither 200 nor 404.";;
  esac
else
  echo "- The host did not take and serve a probe blob, so the two probes of the host did not run."
fi
take_back "$S/client" "$PH" "$HOST" | sed 's/^/  the probe blob: /'


echo
echo "What this run showed: the client's side of the path, on made-up data."
echo "What it cannot show:"
echo "- What a real relay and a real host do with what they hold. The probes above only record what one server did."
echo "- That a delivery key belongs to a person. The script made each key and pinned it by hand."
if [ "$REAL" = 1 ]; then
  echo "What stays: the notice on $REAL_RELAY until it expires, unless the relay deletes it earlier."
  echo "What is left on the blob host is taken back at the end, below."
fi
