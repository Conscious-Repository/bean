# Two people choose their couriers

- **Date:** 2026-12-20
- **Project:** bean
- **Agent:** codex
- **Model:** gpt-6.3-astra
- **Effort:** high
- **Owns:** R1: this plan, docs/ROADMAP.md and docs/DECISIONS.md

Build 6 of [decision 376](../DECISIONS.md). For 0.9, one person runs the [six release checks](../ROADMAP.md#now-release-09) in both roles ([decision 387](../DECISIONS.md)).
Label those results solo. A run with two people follows the release and gates nothing in 0.9.
Use made-up data throughout. No change to the protocol, no default operators and no need for a main Nostr identity.

| Phase | Work | Check | Status |
| --- | --- | --- | --- |
| R1 | Rehearse both sides on one machine | Four exchanges on loopback and the named tests below | Local only |
| R2 | Choose services and try them with disposable keys | Operator statements and observed results | Done on 2026-12-31 for one relay and one store, in use |
| R3 | One person in both roles, first across services, then wholly on third-party services | One report, labelled solo, including failures | [Done](#results-one-person-2026-12-31), with one gap |
| R4 | After 0.9: two people repeat R3 | Both private reports, including failures | Not a gate |

## One person first

Start a fresh shell outside any checkout on macOS or Linux.
Use Git, `shasum`, Python 3 with `pty` and Go as in [go.mod](../../go.mod).
Run the lines in order. Stop on any unexpected result. Keep this shell for the commands below.

```sh
umask 077
export GOWORK=off GOTOOLCHAIN=go1.27.5
work=$(mktemp -d "$HOME/bean-trial.XXXXXXXX")
cd "${work:?}"
git clone https://github.com/Conscious-Repository/bean.git bean
git clone https://github.com/Conscious-Repository/bean-courier.git courier
git -C bean checkout --detach v0.9.0
git -C courier checkout --detach cmd/bean-deliver/v0.4.1
mkdir bin
go build -C bean -trimpath -o "$work/bin/" ./cmd/bean ./cmd/bean-import-csv
go build -C courier -trimpath -o "$work/bin/bean-courier" .
go build -C courier/cmd/bean-deliver -trimpath -o "$work/bin/bean-deliver" .
go build -C courier/cmd/bean-packs -trimpath -o "$work/bin/bean-packs" .
export PATH="$work/bin:$PATH"
go version -m "$work"/bin/*
(cd courier/cmd/bean-deliver && BEAN="$work/bin/bean" go test -tags cross -count=1 -v -run '^TestHybridExchange$' .)
```

Check both revisions, clean builds and four passes for `private`, `separate_stores`, `signed_routes` and `open_host`.
The last uses the actual reference host with named readers. Other services are stand-ins.
The checked reply waits for consent. No live card, hosted inbox or signed acceptance follows from this test.
Run the [controlled checks](#controlled-checks) too. A solo rehearsal can end here.

## Before going live

Each person decides separately whether to proceed. Each can stop at any step. Read [exit](#exit-even-on-failure) first.
In R4, two people use fresh test keys on separate devices.

**Solo run, for 0.9.** Open separate owner and guest terminals. Repeat setup in each. Keep each role's folder and variables in its own terminal.
At a handoff, switch terminals. Compare against the original key, words, address, record ID and file digest shown by the sending role.
For a call, read the other role's original output directly. Mark voice verification and independent choices as not shown.
On one device, disconnect or reconnect both roles together. Label every observation solo. Never sign for a second person.
This still requires suitable live services. The loopback tests above require none.

Publishing a card links the delivery key, address and receiving relay to a health tool. Copies can last forever.
A sender can learn whether the reference host serves a key. Hosts can see network addresses, timing and sizes.
Anyone with a store and file hash can copy the sealed bytes. Operators can log or keep data.
Keep private keys, recovery words, passphrases, write lines, files and terminal output away from assistants and issue trackers.

Choose these public origins independently of anything a notice or card says. Confirm each with the other person.
Set the four shell variables below on both sides. Use lower-case hostnames, no path, no trailing slash and no explicit port 443.

| Name | First round | Second round |
| --- | --- | --- |
| `owner_inbox`, `owner_store` | Named reader on the open reference host, its HTTPS store | Outside WSS relay and outside HTTPS Blossom store |
| `guest_inbox`, `guest_store` | Outside WSS relay and outside HTTPS Blossom store | Outside WSS relay and outside HTTPS Blossom store |

Both may choose the same outside services. Choose one public WSS relay in common for signed cards, separate from the inboxes.
Never enter a private host path. Use no Bean server in round two, including for cards.

**Choose how to send.** Each sender decides for each send before uploading. The commands below use the default, with no sender AUTH.
Use the default for the reference inbox. For an outside inbox that requires sender AUTH, first confirm that it accepts a fresh key per connection.
Only if you choose that mode, insert `-disposable-auth` just before `-inbox` in that send. Keep `-write` first when present.
For example, the owner's reply in round one would start with `bean-deliver -dir delivery send -write -disposable-auth -inbox`.
The relay still sees the recipient key, your network address and timing. The sender's choice changes neither cards nor reader authentication.
A refusal never grants permission to change modes or try another service.

**Operator.** Follow [open host setup](https://github.com/Conscious-Repository/bean-courier/blob/cmd/bean-deliver/v0.4.1/docs/OPEN-HOST.md).
Keep the existing private service separate. Use `-readers-file`, start empty, and enroll only consenting delivery public keys.
Publish the completed statement before use. Record the revision, binary SHA-256, TLS operator, limits, logging and retention as operator claims.
Give only the owner the write line privately. Anyone holding it can upload repeatedly. The client also signs each upload.

**Compatibility.** Use disposable fixtures in a permitted test session. The trial operator runs the inbox and store checks below with ordinary protocol clients.
Where needed, give the service operator these checks and ask for a test session or witnessed results.
Record dates, origins, response codes and cleanup outcomes. The stock delivery client cannot perform every check alone.
Keep event and subscription IDs private. No one shares authorization headers, write lines or signing keys.
Keep the observations separate from advertised features. Record a missing check as unverified and stop.

- **Cards.** Use the [round setup](#start-a-round) with separate disposable contacts. Pin each by voice before publication.
  Use `card find` on both sides. The kind 19944 query has no author filter. Its upper time bound is five minutes ahead.
  Require matching EOSE. Reject a failed relay or 1,000 events, even with exit 0.
  Publish a test route. From the other side confirm the event and a replacement signed in a later second. Withdraw and check both views.
- **Inbox.** Use the operator's agreed test session or witnessed results. Follow the [wire example](https://github.com/Conscious-Repository/bean-courier/blob/cmd/bean-deliver/v0.4.1/docs/OPEN-HOST.md#wire-examples) and [example frames](https://github.com/Conscious-Repository/bean-courier/blob/cmd/bean-deliver/v0.4.1/open_cross_test.go).
  Use only two controlled, hosted reader keys. For the reference host, enroll both consenting disposable readers and restart before the check.
  Check a signed kind 1059 event in the chosen mode. By default, require acceptance without sender AUTH.
  With disposable sender AUTH, require an immediate challenge. Sign kind 22242 once with a fresh key for that origin and challenge.
  The very next message must acknowledge that AUTH event ID with a positive OK and a string message.
  Only then submit kind 1059 once on that connection with a separate wrap key. Require a matching positive reply.
  Check reader access separately regardless of the sender mode. On each fresh reader connection require a challenge before any subscription request.
  Sign kind 22242 for the exact origin and challenge. Require positive acknowledgements and each reader's own known, unexpired test event.
  For the same subscription filter on the first key, check the answers without AUTH and as the second authenticated test reader.
  Require zero events plus a matching policy refusal for authentication or access, or a documented complete empty EOSE for that subscription.
  Empty EOSE shows only the relay's answer. A returned test event fails. Generic CLOSED, timeout, failed AUTH or partial results prove nothing.
  Confirm the first reader still sees the same event ID afterwards. Record subscription IDs, event IDs and response classes privately. Never inspect other mailboxes.
- **Store.** Check a small sealed fixture with a fresh upload key, signed octet-stream PUT, unsigned GET by hash and signed DELETE.
  Require HTTP 200 or 201 for the public PUT. Fetch by hash from the chosen origin. Require HTTP 200, identical bytes and no redirects.
  Require HTTP 200 or 204 on every signed DELETE and then 404 on the next GET. Record each status.
  If a fetch still serves the file, keep the failed result even if a later fetch returns 404. No answer proves erasure.
  The test uploader keeps the original digest, origin and deletion key, including after an interrupted upload.
  They retry deletion with the original uploader. Courier cannot take back a standalone upload it never recorded.

[Clean up](#exit-even-on-failure) after these checks too. Remove the disposable readers and restart before enrolling the owner. Use fresh keys for the rounds.

## Start a round

Each person builds once as above. Use a private terminal and a new folder per role and round.
Keep the test folders until cleanup. No personal log, saved host or existing keys enter this exercise.

```sh
round=$(mktemp -d "${work:?}/round.XXXXXXXX")
cd "${round:?}"
bean -dir log init
bean -dir log whoami
bean -dir log address -out reader.key
bean-deliver -dir delivery init
```

Set `address` to your full new hybrid address. Record its eight address words separately from your eight identity words.
Write the chosen card relay alone on one line in `delivery/card-relays` with a text editor.

```sh
bean-deliver -dir delivery me -address "${address:?}" -out me.contact
bean-deliver -dir delivery list
bean-deliver -dir delivery card find
```

Check no host file, no pins and a complete card query. For round one the owner enrolls only their new delivery public key.
The operator restarts the open host after changing the list. Neither a Bean address nor a pack publisher key belongs on it.
Trade only the contacts privately. Save the other's as `owner.contact` or `guest.contact`.
Compare both full delivery keys, identity words and address words by voice. Check for hybrid addresses on both sides.
Set `other_words` to the other person's identity words and `other_address` to their checked address.
Stop on any mismatch. No relay result can change a pin. The guest alone pins first.

```sh
bean-deliver -dir delivery contact add owner owner.contact
bean-deliver -dir delivery list
```

## Round one

### Discover, then compare offline

Both start with [one relay](../EXTERNAL-PACKS.md#start-with-one-relay). The pack is public. No reading goes to the relay.
The following pins identify one reproducible fixture. Check the publisher key and digest independently before adding either choice.

```sh
mkdir packs
printf '%s\n' 'relay wss://stele.aion.bio/nostr' >packs/choices
bean-packs -dir packs browse
```

Find this exact signed claim in the results. A title alone cannot identify a publisher.

```sh
publisher=4443e931e0b6d275beaa9da1545f01f727d67ea48d6bed022c6d32dafdc1f3ba
event=b5bda7bf38de3be8c3e2d90e8369395ac983c377231d5d14960eac6bcbc3da21
pack=67a39c4ed9cd00f0b84dd78c154edd104e5d4d9b0f140dfa96eb5d91ca93771f
printf 'publisher %s stele\n' "$publisher" >>packs/choices
bean-packs -dir packs find -keep "$event"
bean-packs -dir packs find -file "packs/announcements/$event"
```

Check the signer, event and digest. Choose the download host separately.

```sh
printf '%s\n' 'host https://stele.aion.bio' >>packs/choices
bean-packs -dir packs fetch "$pack"
file="$PWD/packs/packs/$pack"
shasum -a 256 "$file"
```

Both check the full digest. Disconnect. The guest imports this synthetic fixture and saves the comparison.
The labels exercise the CSV parser. No laboratory supplied these data.

```sh
cat >trial.csv <<'CSV'
id,time,value,test,panel,fixture
synthetic-one,2026-12-01T12:00:00Z,1.6,ALBUMIN/GLOBULIN RATIO,COMPREHENSIVE METABOLIC PANEL,synthetic
CSV
bean -dir log import csv -system quest -type lab.albumin-globulin-ratio trial.csv
bean -dir log compare -pack "$file" -accept-pack "$pack" -cohort male-20-29 -type lab.albumin-globulin-ratio -save
bean -dir log verify
bean -dir log ls -all -json
```

Expect 64.4 from 346 values. Check the comparison names this reading and digest.
Set `reading` and `comparison` to their full record IDs. Use full `sha256:…` IDs for records throughout.

### First send and missing route

The guest seals the two records. Always compare the eight address words at the prompt.
Record the printed `share record` as `share_id`. Reconnect before using Courier.

```sh
bean -dir log share -for "${other_address:?}" -out first.bean "${reading:?}" "${comparison:?}"
shasum -a 256 first.bean
```

With no owner card yet, the guest runs these lines. Require a complete lookup and the specific refusal below.

```sh
bean-deliver -dir delivery send -inbox "${owner_inbox:?}" -store "${guest_store:?}" owner first.bean "${share_id:?}"
bean-deliver -dir delivery list
```

Expect “no card was returned with a valid signature of the pinned key” and no new upload entry.
An outage is inconclusive. Do not change hosts or try a private path.

Both reconnect. Now each person sets `inbox` to their own chosen inbox and publishes their route.
Check the exact address, delivery key and inbox. A successful exit alone cannot establish a match.

```sh
bean-deliver -dir delivery card publish -address "${address:?}" -inbox "${inbox:?}"
bean-deliver -dir delivery card find
```

The guest confirms the owner's card and repeats the same send. Require a confirmed upload, read-back and accepted notice.
Privately exchange the full share ID, reading ID and file SHA-256. A relay receipt cannot show that anyone opened a package.

### The owner decides

Run one step at a time. Inspect the request with zero pins. Try receiving from the agreed store before pinning.

```sh
mkdir unknown blocked pending incoming
bean-deliver -dir delivery requests -inbox "${owner_inbox:?}"
bean-deliver -dir delivery list
bean-deliver -dir delivery receive -inbox "$owner_inbox" -store "${guest_store:?}" -out unknown
```

Require the expected request, no pin, “from a key that is not pinned”, exit 1 and no file.
Enter the guest's independently checked public delivery key at each block prompt. Never pin from a request.

```sh
bean-deliver -dir delivery block add
bean-deliver -dir delivery contact add guest guest.contact
bean-deliver -dir delivery card find
bean-deliver -dir delivery receive -inbox "$owner_inbox" -store "$guest_store" -out blocked
```

Confirm the signed guest route, “Skipped by local block” and no file. Only the instrumented tests below measure store requests.

```sh
bean-deliver -dir delivery block remove
bean-deliver -dir delivery receive -inbox "$owner_inbox" -out pending
bean-deliver -dir delivery list
```

Require a pending store claim, exit 1 and no file. Check the exact origin independently and confirm only the expected pin.
Store approval covers **all** unblocked pins for that run. Now fetch.

```sh
bean-deliver -dir delivery receive -inbox "$owner_inbox" -store "$guest_store" -out incoming
shasum -a 256 incoming/*.bean
```

Require one file named by its digest. Compare the full hash with the guest's. Set `received` to its path.
Disconnect. Verify the expected signer and share, then the calculation. Stop on any difference or unchecked comparison.

```sh
bean -dir log check-bundle -key reader.key -signer "${other_words:?}" -share "${share_id:?}" -pack "$file" -accept-pack "$pack" "${received:?}"
bean -dir log reply -to "$received" -key reader.key -for "${other_address:?}" -out reply.bean "${reading:?}" 'Synthetic trial reply'
shasum -a 256 reply.bean
```

### Return the signed reply

The owner sets `reply_id` from `reply record`. Confirm the guest's route. Reconnect.
If you chose disposable AUTH for the outside inbox, add `-disposable-auth` just before `-inbox` here.
Enter the entire write line only at the sender's private prompt. Stop on refusal or uncertainty. Keep any deletion key.

```sh
bean-deliver -dir delivery send -write -inbox "${guest_inbox:?}" -store "${owner_store:?}" guest reply.bean "${reply_id:?}"
```

A failed sender handshake stops the notice after upload. Keep the upload key and follow [exit](#exit-even-on-failure).
Once the notice goes out, a missing or negative answer cannot rule out delivery. Do not resend automatically.

Give the guest the full reply ID and file digest privately. The guest checks their sole pin and approves the owner's store.

```sh
mkdir replies
bean-deliver -dir delivery receive -inbox "${guest_inbox:?}" -store "${owner_store:?}" -out replies
shasum -a 256 replies/*.bean
```

Match the single file as above. Set `back` to its path. Disconnect. Review the note, signer, target and ID before accepting.

```sh
bean -dir log accept -key reader.key -label owner -signer "${other_words:?}" -reply "${reply_id:?}" "${back:?}"
bean -dir log verify
bean -dir log ls -all -json
```

Require the accepted note on the intended reading.
For every send in both rounds, each sender runs `bean -dir log verify` and `bean -dir log ls -all -json`.
Match your own outgoing record ID and require `context.wrap` to be `mlkem768x25519`. Allow no classical exception.
The reader independently checks for “Hybrid seal (ML-KEM-768 and X25519)” in `check-bundle` and `accept`, including in round two.

### One ongoing share

The guest sets narrow terms. Confirm the reader, type and time bound. Only the second reading should wait.

```sh
mkdir outbox
bean -dir log permit make -for "$other_address" -label owner -type lab.albumin-globulin-ratio -since 2026-12-02 -out "$PWD/outbox"
cat >later.csv <<'CSV'
id,time,value,test,panel,fixture
synthetic-two,2026-12-03T12:00:00Z,1.3,ALBUMIN/GLOBULIN RATIO,COMPREHENSIVE METABOLIC PANEL,synthetic
CSV
bean -dir log import csv -system quest -type lab.albumin-globulin-ratio later.csv
bean -dir log share -permit owner
bean -dir log permit show owner
```

Approve only the expected package. Check permission again before any handoff or retry.
Set `later_id` to the new full share ID. Check the file digest separately. Reconnect and send.

```sh
later="outbox/${later_id#sha256:}.bean"
shasum -a 256 "$later"
bean-deliver -dir delivery send -inbox "$owner_inbox" -store "$guest_store" owner "$later" "${later_id:?}"
```

Give the owner the new reading ID, `later_id` and new file digest privately. The owner reconnects.

```sh
mkdir next
bean-deliver -dir delivery receive -inbox "$owner_inbox" -store "$guest_store" -out next
shasum -a 256 next/*.bean
```

Check the one new digest. Set `later_received` to that new file path. Disconnect.
The sender checks the full reading ID in the signed share's `context.records`. The reader checks the full share ID with `-share`.
The displayed reading row shows only its first twelve hex digits. Match those and the expected time, type and value.

```sh
bean -dir log check-bundle -key reader.key -signer "$other_words" -share "${later_id:?}" "${later_received:?}"
```

The guest stops the permission with `bean -dir log permit stop owner`. Confirm the stop, then [exit](#exit-even-on-failure).

## Round two

Start again with new folders and keys, including new contacts. Set all four origins anew.
Use only the outside services for both people. Record which software each operator says it runs.
Skip Stele, the reference host, the write line and any existing contacts.
Choose the sender mode again for each direction. For an explicit opt-in, use `send -disposable-auth -inbox`. Never pass that option to a reader.

1. Repeat [start a round](#start-a-round). The owner now pins the guest too. Each publishes their new card and checks the other's route.
2. The guest creates and imports just `trial.csv` as above. Select the new reading ID. Share only that reading, omitting the comparison argument.
3. Send as above after publication. The owner receives directly into a fresh empty folder. Repeat the hash and offline checks without the pack flags.
4. Make the reply as before. Send it **without** `-write`. The guest receives, checks the hash and accepts offline. Verify both logs.
5. [Exit](#exit-even-on-failure) again. A failed outside service leaves this check open. No fallback to a Bean server counts.

## Exit even on failure

Either person can stop without the other. Stopping cannot recall a file or remove an accepted note.

- Stop any active permission first. Send nothing pending. Keep each original sender folder and its keys until cleanup is settled.
  Inspect `bean-deliver -dir delivery list`, including unconfirmed uploads. Reconnect for the network steps.
- Offer take-back before shutdown. For each upload use its original origin and the **bare file digest**.
  Run `bean-deliver -dir delivery take-back -store "${original_store:?}" "${digest:?}"`. Preserve keys on uncertainty. An outside store may remove other uploaders' copies too.
  For interrupted sends see [recovery](https://github.com/Conscious-Repository/bean-courier/blob/cmd/bean-deliver/v0.4.1/cmd/bean-deliver/README.md#use-a-separate-store). Use the original round's file in place of the default inventory.
  This private command shows only the line number, digest and store. Never print the whole file. It contains deletion keys.

  ```sh
  awk 'NF == 6 && $6 ~ /^store=https:\/\// {print NR, $1, substr($6, 7)}' "${round:?}/delivery/uploads"
  ```

- Count refused and uncertain publications as possibly public. Offer withdrawal for each exposed card. An empty card can itself expose a key.
  If chosen, wait until a later second. Run `bean-deliver -dir delivery card publish -empty`, then `bean-deliver -dir delivery card find`.
  Ask the other person to check too if available. Note any old answers. A relay can retain a copy. A withdrawal does not remove a pin.
- Retire the trial folders and pins separately. Tell the operator which test keys to remove. Ask for confirmation.
  The operator removes retired reader keys, replaces the shared write code and restarts the open host, or shuts down the pilot.
  Ask outside services about removal where applicable. A public key may remain usable there. Record what each operator confirmed.
  Notices can remain until expiry. Files can be copied or uploaded again. Report unfinished cleanup.

## Controlled checks

Each person runs or witnesses these tests from the clean builds. Use no outside services for failures.
Require a named PASS for each test and its cases. A skip or no match leaves a gap.

```sh
(cd "$work/bean" && go test -count=1 -v -run '^(TestAnOldKeyOpensAnOldPackage|TestClassicalOnceAtATerminal|TestYesNeverGivesTheException|TestShareStopsAtAClassicalAddress|TestReplyStopsAtAClassicalAddress|TestPermitMakeRefusesAClassicalAddress|TestSharePermit|TestPermitStop|TestShareRecordSaysTheWrap)$' ./cmd/bean ./internal/bundle)
(cd "$work/courier/cmd/bean-deliver" && go test -count=1 -v -run '^(TestSendRefusesAClassicalPackageForAHybridPin|TestSendRefusesWhatIsNotSealed|TestRouteSend|TestRouteRefusal|TestDisposableSend|TestDisposableChallenge|TestDisposableRefusal|TestDisposableEvent|TestDisposablePrivate|TestDisposableOutput|TestDisposableOptions|TestStoreMixed|TestStoreRecovery|TestStoreDelete|TestStoreCreated|TestStoreDeleteNoContent|TestPrivateStoreStatus|TestBlockDelivery|TestRequests|TestWriteRetry)$' .)
(cd "$work/courier" && go test -count=1 -v -run '^(TestOpenInbox|TestOpenRestart|TestOpenBlobs|TestOpenState|TestIncompleteState|TestInterruptedParent)$' .)
```

The classical envelope test alone checks the format. For release evidence run the following from the full checkout too.
Use Python 3 with `cryptography` from [the test requirements](../../tools/requirements.txt) available under `-I`.
If needed, set up an isolated environment once in the same shell.

```sh
python3 -m venv "$work/test-python"
"$work/test-python/bin/python3" -m pip install --only-binary=:all: 'cryptography==50.0.2'
export PATH="$work/test-python/bin:$PATH"
```

Require the exact tag target below and a named PASS with no skips. The older binary writes a signed share and reply that today's reader checks.

```sh
python3 -I -c 'import pty, cryptography'
(cd "$work/bean" && test "$(git rev-parse 'v0.8.12^{commit}')" = 1ab5908ef17f10566c4ce30ea70d0009b7a04b0d && go test -count=1 -v -run '^TestOlderReadersPassOverTheWrap$' ./cmd/bean)
```

Check old package reading, fresh classical prompts, refusal of downgrade and the hybrid wrap.
Check refusal of unsealed input, a missing file, denied upload, changed route key, wrong digest and refused deletion.
The `TestDisposable` cases cover per-send choice, key separation, rejected handshakes and uncertain publication without retry.
`TestRouteRefusal` also checks failed reader AUTH with no fallback. `TestSendRefusesAClassicalPackageForAHybridPin` checks an existing pin.
Inspect `TestRouteSend`, `TestStoreMixed`, `TestStoreRecovery` and `TestStoreDelete` for what remains to retry.
`TestRequests` and `TestBlockDelivery` count store traffic locally. `TestOpenInbox` covers the reference implementation only.

## Results: one person, 2026-12-31

**Solo.** One operator ran both roles on one machine, through a script that typed at each program's terminal. The script read the words of one role to the other. No voice check took place. All records were made up, and each round used new keys.

| | |
| --- | --- |
| Builds | bean 0.9.0 from the release branch. The rounds ran three times that day: on the Go code of 0.8.13, on commit `64b6987`, and on commit `c622711` after the audit. The last run used the code of `bean-deliver` v0.4.1. `bean-packs` v0.2.0. Go 1.27.5 on macOS |
| Card relay | `wss://nos.lol` |
| Outside inbox and store | `wss://relay.nostr.com` and `https://nostr.download` |
| Reference inbox | An open `bean-courier` that serves every key |
| Sender AUTH | None, the default |

| Check | Result |
| --- | --- |
| Reference path | Passed. A pack was found through one relay, fetched and checked by its digest. The offline comparison gave 64.4 from 346 values. The share, the signed reply and one later share under a permission arrived. |
| Different couriers | Passed. The owner received on the reference inbox and the guest on the outside one. A send with no card failed and uploaded nothing. The same send worked after the card. |
| Independent stack | Passed. A share and a signed reply used outside services only. |
| Recipient control | Passed. A request showed with no fetch. An unknown key, a blocked pin and an unapproved store each left no file. |
| Encryption migration | Passed in the [controlled checks](#controlled-checks). Each live share and reply says `mlkem768x25519`. |
| Failure handling | Passed in the controlled checks. |

All controlled checks passed with no skip. They include the four exchanges on loopback and the package of 0.8.12.

**Failures and stops.**
- The first try of round one stopped at `block add`. The script typed the key where the program asks for the passphrase. The file was taken back, and the round began again with new keys.
- Three of four public stores refused the upload in an earlier trial that day. They answered 400, 401 and 415. Nothing was sent.
- One of six public relays gave no answer after the reader signed in.

**The gap.** Both roles uploaded to the outside store. No live upload went to the open reference host, since that needs its write line. The test `open_host` covers it on loopback.

**Not measured.** The sender and reader checks of the relay with ordinary protocol clients, as [Compatibility](#before-going-live) asks. So a claim about how that relay treats other readers has no ground here.

**Cleanup.** Every file was taken back, and each store answer was positive. Each test card was replaced by an empty one. Copies can remain.

## Private worksheet

Each person keeps a separate copy outside Git. Keep test outputs private. Share a summary only with consent.
Record solo or paired, aliases, dates in UTC, elapsed time, help needed, device, builds and settings.
List chosen origins by role and round, policy versions, operator claims and observed service checks separately.
For each send, record the chosen mode, observed acknowledgements and any upload that still needs cleanup. Omit challenge text.
The client reports the notice acknowledgement. If you infer sender AUTH success from publication, label it as an inference.
For each row note what you did or witnessed, expected and actual results, failures, retries, stops and cleanup.
Keep signed record IDs and file hashes for private comparison. Omit secrets. Never publish package identifiers, contacts or raw logs.

| Check | Owner report | Guest report | Result |
| --- | --- | --- | --- |
| Discovered pack, offline comparison, signed reply and later share | | | Open |
| Different inboxes, missing route and retry | | | Open |
| Outside round trip with no Bean server | | | Open |
| Unknown sender, block after pin, store choice | | | Open |
| Old package, hybrid exchange and classical prompts | | | Open |
| Six controlled failures and recovery | | | Open |

In R3 one person fills both columns, labelled solo. In R4 the same two participants confirm their reports for all six rows. Witnessing means seeing the named test run and its outcome.
A report cannot prove that two people were there. Keep solo results separate. Name the services used and any unresolved gaps.
A successful exchange cannot prove who controls a service, what code it ran or whether two operators are independent.
