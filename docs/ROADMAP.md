# Roadmap

This file is the one place for open paths: what bean does now, what comes next, and what is not decided. Work that is done is in the git history. The reasons are in [DECISIONS.md](DECISIONS.md), and [KNOWN-GAPS.md](KNOWN-GAPS.md) lists known limits. Nothing here is final.

**Where bean stands (2026-12-15).** A person keeps a log, and imports lab reports, Apple Health and CSV files. They compare a reading with a survey, or with a reference pack. They share chosen records as one sealed file, with six words or sealed to the reader's address. A reader who runs bean answers with signed notes, and the person takes them into their log. A public host serves reference packs ([EXTERNAL-PACKS.md](EXTERNAL-PACKS.md)). Release 0.8.5 adds the cohort from two records (DECISIONS 348). Release 0.8.6 keeps those two records out of a share unless the person chooses them (DECISIONS 350). Releases 0.8.7 and 0.8.8 add `-accept-pack`, `check-bundle -pack`, and `check-bundle -signer` and `-share` (DECISIONS 351, 353, 358). Release 0.8.9 protects reader key files with a passphrase (DECISIONS 362). It adds `accept -signer` and `-reply`, and `check-words` (DECISIONS 368). Release 0.8.10 adds a standing permission to share (DECISIONS 370). Releases 0.8.11 and 0.8.12 build with Go 1.27.5 (DECISIONS 372, 373). The host for delivery, `bean-courier`, and its client `bean-deliver` are in a repository of their own, `Conscious-Repository/bean-courier`. So is `bean-packs`, a tool that finds signed announcements of packs and fetches them (DECISIONS 371). The client `bean-deliver` v0.1.2 lets a person use a second host, with one folder of the client for each host (DECISIONS 374). The client `bean-deliver` v0.2.0 publishes and finds peer cards (DECISIONS 375). On 2026-12-14 the owner revised what 0.9 is (DECISIONS 376). Two people keep a log, so `main` is a release, with or without a tag (DECISIONS 310).

## Now: toward 0.9

**What 0.9 is now (DECISIONS 376).** On 2026-12-14 the owner adopted a revised brief: "Yes, this is the new canonical 0.9." 0.9 waits until two people exchange sealed records across infrastructure that each person chose. One path runs no server software of this project: a third-party relay and a separate Blossom store. New shares and replies use hybrid post-quantum encryption by default, before that trial. A second host under the same operator shows a choice of host. It does not show that others can join with what they already run.

- **Hybrid encryption.** For a reader with only a classical address, the send stops first. The person can allow one exception, for one exchange. It is never saved, and never passes to a later reply or an ongoing share. A send with no person present waits for a decision. Old keys still read old packages. A contact known as hybrid never goes back to classical with no word.
- **The first send.** A send may start from a public key and records that the key signed. A destination is never guessed. Two peers need no shared secret of a host. The secret path of a host is never published.
- **The reader stays in control.** Nothing of an unknown sender is fetched by itself. An optional list of requests shows such notices, with no fetch. A block is local.
- **Operators.** `bean-courier` stays the reference host. No registry, no account, and no list of hosts in a tool. bean stays offline.

**Done: every build of the earlier 0.9.** First release 0.8.8 (DECISIONS 361). Then the exchange by hand, with the key file beside it: built in 0.8.9 (DECISIONS 362). Then trial 1: built in `examples/delivery/` (DECISIONS 364). Then the host and the client, in `bean-courier`: built, and the host is live since 2026-11-30. A first live test of two users passed on 2026-12-01 (DECISIONS 368). Then the standing permission: released in 0.8.10 (DECISIONS 370). Then `bean-packs`: built and tagged (DECISIONS 371). Then the client's part of a second host: built and tagged (DECISIONS 374). Then the cards for finding a peer: built and tagged (DECISIONS 375).

**Released on 2026-12-15.** [bean 0.8.13](https://github.com/Conscious-Repository/bean/releases/tag/v0.8.13) makes hybrid reader keys. [`cmd/bean-deliver/v0.3.0`](https://github.com/Conscious-Repository/bean-courier/tree/4bdb0ca5268a7eddff765f6a719c6aacb3906c9e/cmd/bean-deliver) reads the new addresses and refuses a classical package for a hybrid pin. Both peers [upgrade together](../UPGRADING.md#0813-2026-12-15). The host stays the same.

The [hybrid plan](plans/2026-12-14-hybrid-encryption.md) was build 1. Two test peers exchanged a sealed share and a signed reply on loopback. The trial with two people remains open.

**To build, in order (DECISIONS 376 (j)).** Each build gets its own design and review. A build that has a design gets a plan in [plans/](plans/), and its row names it (DECISIONS 377). A person or an assistant can run a plan, one phase at a time.

| # | Bet | Plan | Why now |
|---|---|---|---|
| 2 | Name the store in a sealed notice and fetch from it. | [Courier plan](https://github.com/Conscious-Repository/bean-courier/blob/ca5e3778ea84828b5bd6101b1c906742d9e113f9/docs/plans/2026-12-16-named-store.md) | The sender chooses a writable store. The reader approves its exact origin. The two peers still need a shared relay. |
| 3 | Put the receiving relay on the signed card. | [Courier plan](https://github.com/Conscious-Repository/bean-courier/blob/64cd1de844a7b967ebcb3a0cbd83911daf86cd80/docs/plans/2026-12-17-signed-route.md) | Each reader can choose a different inbox. The sender checks the signed route against the pin and an independent relay choice. |
| 4 | A list of requests and a block list. | [Courier plan](https://github.com/Conscious-Repository/bean-courier/blob/fa549d43a56dde764ed6dfba0c0ddbac4e589caf/docs/plans/2026-12-17-requests-and-blocks.md) | The reader can inspect unpinned sender keys without fetching packages. A block wins over a pin in that folder. Older readers ignore blocks. |
| 5 | An open mode of the reference host, beside the closed mode of today, with a new public statement. | [Courier plan](https://github.com/Conscious-Repository/bean-courier/blob/da608b6e639fba4a94386d79f8a6e9c931572381/docs/plans/2026-12-20-open-host.md) | Source build only. Anyone can submit notices for hosted keys. Only their reader can request them after AUTH. Files are public by hash. Uploads need separate permission. |
| 6 | The trial of the release evidence, and its failures. | [Two-person trial](plans/2026-12-20-two-person-trial.md) | The guide checks public store replies, read-back and an optional fresh sender key for an outside inbox. Both live rounds and the six checks with two people remain open. |
| 7 | Last, the reuse of a Nostr identity: the main identity signs one pointer to a separate delivery key. No test needs it. | not written | |

Cut with no test failing: a remote signer (NIP-46), an invitation or a QR code, and publishing kind 10050. A pin records how it was checked: by voice, or by an entered key. A pin of a key alone never prints "verified".

**The release evidence (DECISIONS 376 (g)).** Made-up records, two real people, and the versions, settings, results and failures on record. All six are still to be shown.

| Test | Passing result |
|---|---|
| Reference path | Import, compare with a discovered public pack, share, check offline, and accept a signed reply. Then an ongoing share. |
| Different couriers | Each keeps their own receiving host. A send and a reply start from a verified key, with no change of host. A send with no route fails. |
| Independent stack | A round trip on a third-party relay and Blossom store with no server software of this project. |
| Recipient control | An unknown notice stays out of the trusted list. Requests show it with no fetch. A block stops fetches. |
| Encryption migration | An old package reads. New shares and replies are hybrid. Each classical send asks again. A hybrid contact never goes back silently. |
| Failure handling | A missing protection, a lost blob, a refused upload, a changed key, a wrong digest, and no delete. |

The owner receives on the reference host, and the second person on the third-party stack. One more run stays wholly inside that stack. The notes of 0.9 may claim a round trip through a named third-party relay and Blossom store. They never claim that the operators are independent. Of a key-only pin they say: this key signed this address, heard from a named relay at a named time.

**Waits for the review of 1.0.** Forward secrecy, signatures that resist a quantum computer, and the move of old signatures. **Deferred:** a publisher of personal packs, and a port to a home server.

**Run the existing one-to-one exchange.** Two people each import a reading. They exchange a package sealed to a verified reader address and a signed reply, then compare locally with a reference pack. Use [FIRST-RUN.md](FIRST-RUN.md) and a channel the two already use. A peer whose report bean does not read can enter a reading with the type and unit the pack lists. Each person checks the pack against the SHA-256 in [REFERENCE.md](REFERENCE.md). Record where each person needed help and how long the exchange took. This exercise can run today with a local copy of the pack.

**A reader's key file with a passphrase: released in 0.8.9 (DECISIONS 362).** `bean address -out` protects a new file by default, and the four commands that read a key file ask for the passphrase on a terminal. The format is that of `age -p`, and bean reads a work factor up to 20. Left open: whether one try for each run is enough, which the exchange by hand shows. Whether bean ever protects an old key file itself: today a new address, or `age -p`. A passphrase from a password manager, which the owner left out. A case in `make bundles` that opens a package with a protected key file, in bean and in `unseal.py` (DECISIONS 363). A Go test holds it today.

**Build Nostr relay and Blossom sharing in a separate companion client (DECISIONS 328, 340, 360).** bean itself stays offline. The companion client owns contacts, delivery, retries and optional peer discovery. bean holds a standing permission, since only bean reads records (DECISIONS 370). It calls bean on the person's machine and brings any missing offline operation back to bean. Use synthetic readings first; each trial builds on the last and gets its own design and audit.

1. **Trial 1: local mock relay and Blossom: done (DECISIONS 360, 364).** `examples/delivery/run.sh`, run by `make delivery`. First check in bean: `check-bundle -signer` and `-share` refuse another signer or share (done, 0.8.8). Run on one machine against a throwaway local relay and Blossom server of `nak`. The client holds no log key, opens no package and reads no record. bean's review on the terminal stays the preview. One sealed package goes to Blossom; one notice in a NIP-59 gift wrap carries its hash, size and whole share id over the relay. It holds no link: the reader fetches by hash from a host that they accepted. No health record touches a relay. The reader verifies against a pinned contact and runs `bean check-bundle -signer -share`. A third key cannot open the file. A notice from another key than the pinned one is refused. **What it showed.** The whole path ends in `bundle ok`. Changed bytes, a short file, a forged seal, a stranger's key and hostile notices are refused before bean runs. Another share id ends in `bundle REFUSED`. The sender can take a package back. The test server keeps none of a host's rules, so the trial shows the client's side only. **What it brings to trial 2.** A receipt, and a delete after the fetch. A list of share ids seen before. The envelope of the delivery key, and what binds it to a person. The rules for an assistant. Contact files.
2. **Trial 2: ongoing permission and replies.** **Built:** the client `bean-deliver`, a Go program in `bean-courier` (DECISIONS 366, 368). It pins a contact, sends one sealed package or reply with a notice, receives, and takes a package back. It refuses a share id that it saw before. `examples/delivery/run.sh` stays the test of trial 1, and the probe of a host. **Released in bean 0.8.10, on 2026-12-04:** the sender's half of a standing permission (DECISIONS 370). `bean permit make`, `show` and `stop`, and `bean share -permit`. The terms are a file of `local/permits/` with a tag of the personal key. Each share under them carries `context.series`, so the log is the list of what went. The person answers for each package, and an assistant delivers. The reader checks with `-signer` alone. **Left open,** in order. Two teammates run it with made-up readings, then decide whether real readings wait for the next scope. That scope is the reader's memory of the sender's current key, with no change of a format. The client's `help` and README get the rule of DECISIONS 370 (f): words in `bean-courier`, no code. Then the cut list of Linus in DECISIONS 370 (y): the kept files, the tracking of lost packages, the second machine and `show -json`. Each is a change of its own, with a lap of its own. Then a chain of shares, if the message for each package is missed. An expiry, the end of a window, and a seal with no person present wait until something leaves with no person present. **The sketch that the cut answers:** The sender chooses between sharing once and including future results, with a separate expiry for that permission. If the window refers to when a reading was taken, use its observation date. Hold an undated reading for review. Test a late import, a correction, a sealed reply back and an unrelated reading. Recheck the current permission before every handoff, including retries. Stop or expiry cancels queued work still under sender control. Once a recipient can retrieve the sealed bytes, count them as released even if unread. A timeout leaves delivery uncertain. Retry the same sealed package only while authorized. The reader catches up after an outage and recognizes a repeated signed share ID. Replaying an older share must never replace a correction. With `-signer` alone, 0.8.10 does not meet this last point: an older share passes the reader's check (DECISIONS 370).
3. **Trial 3: two readers, multi-host failover and portability.** Pick two verified contacts and show what each will get. Seal separately to each using the same one-reader format. Give them different scopes. Remove one while an update is queued and check that only the remaining reader gets the next matching result once. A reader adding a contact grants that person nothing. Block the first relay and Blossom host, then start a fresh reader from a second host holding the authorized package. Verify the same signed share ID and sender offline with the reader's own key. **Built, for the hosts:** `bean-deliver` v0.1.2, tagged `cmd/bean-deliver/v0.1.2` in `bean-courier` (its DECISIONS 24). A person with two hosts keeps one folder of the client for each host, and runs each act in each folder. Each new line of `uploads` records its host. `take-back` sends a delete only for a line that names the host on record. A line of an earlier build names no host, and gets no delete. Tests on loopback with two hosts run in `make check` of `bean-courier`, and are the gate for 0.9 (DECISIONS 374). They stop the first host, and a reader then fetches the same bytes from the second. That stop is the only block: nothing blocks a host on a network. **Not shown:** a real second host, a host that a network blocks, and a package under a standing permission. **Left:** a second live host, on another machine with TLS of its own. Its operator is the operator of the first host, so it shows a choice of host and no second party. Since DECISIONS 376 it is no longer the test of 0.9: the release evidence above is. The tests on loopback stay a gate. The notes of 0.9 say what is not shown. **After 0.9 (DECISIONS 374):** the two readers. They are two permissions of bean, and need one test in bean. Several hosts in one folder of the client wait until a real person uses two hosts.
4. **Peer discovery cards on Nostr (DECISIONS 340, 360, 375).** **Built and tagged:** `card publish` and `card find` in `bean-deliver`, as its DECISIONS 26. Its pull request 12 merged as `d5b424d`, tagged `cmd/bean-deliver/v0.2.0`. A card is a Nostr event of kind 19944, signed by the delivery key. It states one reader address, and nothing else. `card find` asks each relay of the person's own file, with no key, and says what the cards state of each pin. A card never pins a peer, and never changes a pin. The call stays: 16 digits of the key, the identity words and the address words at first contact, and the address words at each change. bean's gate on the address words is the hold on a new address. A card for a rare condition can still identify a person. **Left open:** whether the lab's relay takes cards. A card that the bean identity signs stays a scope of its own (365 (b) four). A card with the route is step 3 of the builds above (DECISIONS 376).

**Decided for a real host, before a real package (DECISIONS 365, 366, 367).** The host is built to these rules, as `bean-courier`, and is live since 2026-11-30 (DECISIONS 368).

- **A relay** knows the reader's delivery key, and gives a notice to that reader only, after AUTH. A delivery key for each contact stays a candidate.
- **The first host is write-gated (DECISIONS 366, 367, narrowing 365).** One shared secret of 26 characters, as the first segment of the path, gates the relay and the blob store from the start. Outside it, every request gets 403. There is one setup, behind a tunnel. The closed trial is that he alone holds the secret. No list of keys gates a write, of senders or of readers. Open writes with limits (DECISIONS 365) wait until the host is for strangers. An open mode beside the closed one is step 5 of the builds above (DECISIONS 376).
- **The host is one Go program, `bean-courier`, in a repository of its own (DECISIONS 366, 367, 368).** It has one listener and one name. It holds a relay for kind 1059 that asks for AUTH, and a blob store with no `/list`, where only the uploader deletes. The relay is its own code, with no relay framework. Its state is plain files, not SQLite. It runs in a NixOS virtual machine with no nginx and no backup, and TLS ends at the tunnel. Its caps are 64 MiB for a blob, 4 GiB of blobs, 10 000 wraps and 64 sockets, with no limit by address. DECISIONS 366 (e) and 367 have the rules that it keeps. Packs stay on their own read-only host. Its library for events is go-nostr 0.52.3. He named its public name, under the lab's domain and apart from the host of packs (DECISIONS 367 (c)).
- **A host deletes** every blob 7 days after its upload, fetched or not. A receipt and a delete by the reader wait for trial 2, if the time limit is too blunt. The time is the operator's word: no probe shows it.
- **The delivery key** is kept in NIP-49, with a ceiling for its work factor set by measurement. For the live run, the address words and the identity words by voice bind a peer. A card that the bean identity signs comes later, as a scope of its own.
- **A notice and a blob stay 7 days.** That is the client's default from trial 2, and the host's rule, never a rule of a format.
- **Left to show.** The host's own record of its audit and its rules is in `bean-courier`, not here. On a stand-in, `nak` 0.22.3 uploads to an address with a path, and prints the relay's words on `CLOSED: restricted` (DECISIONS 367). Of the three probes of `examples/delivery/run.sh -real-host`, one checks the rule for a relay. It still reads a relay's `CLOSED` as inconclusive. It changes with the record of the first real run, in a pull request of its own. `bean-courier` ran these functions on loopback (its DECISIONS 6). No record here shows the probes run against the live host. He runs them at his own terminal.

Candidates for a client that talks to a network, none of them audited (DECISIONS 359). Outside a trial on one machine, it refuses to dial loopback, private and CGNAT (`100.64.0.0/10`) addresses. It ignores proxy variables, and it caps the size of a response. Its tests play recorded HTTP exchanges for an outage, a timeout and a replay. A host carrying personal packages deletes a package 7 days after its upload, and keeps no list of readers (DECISIONS 358, 365). Stateless signed capability tokens for fetch and delete are one candidate (DECISIONS 359).

**Live two-person run on real relays and Blossom hosts.** A first live test passed on 2026-12-01: two users ran a share, a signed reply and a take-back through the live host (DECISIONS 368). Left: the six tests of the release evidence above, after the builds before them (DECISIONS 376). The second person needs no host of their own. Record where each person needed help and what failed.

**Start with one relay (DECISIONS 381).** A person who knows one relay can look for pack announcements before they know a publisher. The [reader release](EXTERNAL-PACKS.md#start-with-one-relay) `cmd/bean-packs/v0.2.0` includes `browse` and `find -keep`.

To repeat the 0.9 pack trial, start with just a relay. Check a publisher key independently. Fetch from a Blossom server or another HTTPS host you choose. Check the bytes against the hash and compare offline. Record the key, event ID, relays and pack hash for the trial with made-up data. Discovery needs no personal readings.

The same path could later carry a pack built from voluntary contributions. [The pool plan](POOL-PLAN.md) still needs consent and a way to protect each person's values before that step. A pack announcement names a public file by hash. A peer card is a public statement signed by a delivery key. It can give a reader address for private exchanges. Discovery needs no card.

**Keep the chosen event (DECISIONS 382).** The reader can keep a signed event by ID. The offline [link helper](EXTERNAL-PACKS.md#keep-the-announcement-with-a-comparison) ties that exact claim to a saved comparison. A repeated choice stops the check. Existing comparisons stay unchanged.

**Public trial, 2026-12-15 (DECISIONS 383).** One relay returned all 13 [signed announcements](EXTERNAL-PACKS.md#find-and-fetch-with-bean-packs) to a fresh reader with no keys. After a separate key check, the reader kept one event and fetched the pack from a chosen HTTPS host. A second program reproduced both synthetic comparisons offline and checked the link without the reader's file.

The local trial also covered two publishers of one file and a separate Blossom mirror. The [operator check](../examples/pack-host/README.md#from-a-stele-rehearsal-to-a-publisher-key) compares the signed file with the reviewed draft. These tests cover public packs. The two-person private exchange above still needs its own trial.

**Public pack discovery for 0.9 (DECISIONS 369, 371).** The first release of `bean-packs` was `cmd/bean-packs/v0.1.0`. The tag `cmd/bean-packs/v0.1.1` builds with Go 1.27.5. Each part of the acceptance test of 369 (d) has a test. `make accept` compares offline with a named release of bean. The other tests run on loopback in `make check`.

**Left for 0.9.** Release the reader with both commands. The owner decides whether to require `accept` on the reader's repository. At the release of 0.9, point `make accept` at that release in place of v0.8.9. A second independent publisher stays a milestone and gates nothing.

## Next: 0.9, then the lock

**0.9 is the feature-complete beta (DECISIONS 360, replacing 342; narrowed by 369 and 376).** By 0.9, a person with a terminal can import, compare with a local or hosted pack, and optionally discover peers on Nostr. They can discover public reference packs through a separate network client, select and fetch them by digest, and compare offline. They can run 1:1 and ongoing sealed sharing and replies over Nostr relays and Blossom, with passphrase-protected reader key files. New shares and replies use hybrid post-quantum encryption by default. Two real people prove this loop live, across infrastructure that each chose. One path runs no server software of this project. bean itself stays offline.

**0.9 to 1.0 is bake time and the format lock.** Real use on 0.9 tests whether any record, bundle, seal or reply field is missing before the formats freeze. The host for delivery comes before the lock. A lock does not change it, since a host reads no format that locks (DECISIONS 366). **1.0 is the owner's word that the formats lock** ([CORE.md](../CORE.md) section 6, DECISIONS 343), with Nostr relay and Blossom sharing proven end-to-end. There is no clock.

**Cryptographic agility is required before 1.0 (2026-12-03).** Before the formats lock, inventory the algorithms and key dependencies in records, bundles, seals, replies, device attestations, pack announcements and courier delivery. Specify versioned, unambiguous algorithm identifiers and strict verification rules. Specify a migration path for identities, signatures, hashes and encryption without rewriting historical records or requiring a central authority. Preserve offline verification and distinguish historical integrity from confidence in a signature after its algorithm is broken. Migration must support independently authenticated replacement keys; an old, compromised key alone must not establish continuity. Prioritize long-lived private health data against harvest-now-decrypt-later risk; evaluate standardized post-quantum or hybrid key establishment and signatures, including downgrade resistance. Test old and new formats, key migration, rejection of unsupported algorithms and downgrade attempts, and offline export and verification. Keep Nostr and Blossom as replaceable transport and distribution layers; do not tie permanent record identity to their current cryptography. No replacement algorithm is chosen here, no practical break of secp256k1 is assumed, and this does not expand the 0.9 feature scope. The owner reviews the threat model, migration design and test evidence before the 1.0 lock.

**Settle before the formats lock.** Each is an open question, from the audits of 2026-11-21.

- **English in signed comparisons.** A saved comparison holds caveat sentences, and a check compares them letter for letter. Should a claim carry short codes instead?
- **The built-in list of known packs.** It is in bean's code, which makes the project the judge of every pack. Should it only be a hint, outside the locked formats?
- **`pack/0` changed its meaning without a new label.** Release 0.8.2 reads packs that 0.8.1 refuses, and a reply to an address came the same way. Should a loosened format get a new label, and should bundles and replies carry a mark?
- **A text of a pack is judged by the reader's Unicode version.** Two readers can differ on a character that a later version names. Should the format name one version, or refuse every character with no category (DECISIONS 347)?
- **Four pack labels came in one day** (`pack/1` to `pack/4`, DECISIONS 346). Each names one added rule, and a later label takes the rules before it. Is that one format with optional parts, or a label for each rule? Each rule is written three times: in bean, in `tools/pack/check.py` and in `tools/compare/reproduce.py`.
- **Nostr kind 29944 is not registered,** but the validity rules use it. Register it, or accept the risk in writing?
- **P-256 lets a hardware signer use random nonces,** and no device exists yet. A weak random source can leak the key. Should P-256 stay out of the lock until a real device signs?
- **A stolen Nostr key could swap the address of every peer** who finds addresses on Nostr. Does an address from Nostr still need a check by voice once, and again when it changes? For a card of the delivery key: yes, and yes (DECISIONS 375). A pin may also record an entered key, not checked by voice, and says so at each send and receive (DECISIONS 376).
- **A lab server that carries packages would see who shares with whom.** Decide before trial 3. The recommendation that the owner took: size, time, network address and hash only, no listing by reader, and delete after fetch (DECISIONS 358).
- **A deletion stays only on the copy where it was made** (`local/purged-refs.jsonl`). Should a deletion travel with the log?
- **A saved comparison can carry another time than its reading,** and no check refuses it. The made-up pool on record holds such a claim. Must a claim's time be its reading's (DECISIONS 347)?
- **bean keeps one of two comparisons that state the same, under the lowest id.** The record around a claim is not in that test. So a copy with another source could be the one that stays. Should the test read the whole record?
- **One key encrypts the stored files, for the life of an identity.** A rotation does not change it ([SECURITY.md](../SECURITY.md)). If `local/identity-secret` leaks, the person must make a new identity. Should that key change with a rotation? A review from outside the project asked this on 2026-11-29.

**Other open decisions of the owner.**

- Whether the survey method drops its 30 too, as a pack cell did (DECISIONS 333). The packs on record would need a new builder version.
- Whether a result from a very small cell gets words of its own.
- Whether `bean coverage` takes the cohort from the two records as well. It needs `-cohort` today. The three reviews of 2026-11-26 said that it waits (DECISIONS 348).
- Whether 1.0 can come while `pack/0` is a draft, and whether a review from outside the project is a condition of 1.0.
- Whether the caveat of a small cohort stays at 100, and why 100. The number is set twice in the code, with no reason given.
- Whether a record gets a mark for a value that was typed by hand.
- Whether bean ever keeps a package or a pack with the log, so that an export holds it.
- **Where code lives.** Decided: bean stays offline (DECISIONS 328, 340). Trial 1 runs in `examples/delivery/`, on a local mock relay and Blossom server. From trial 2 the companion client lives in a repository of its own (DECISIONS 358, 360, 364). It does: `bean-courier` holds the host and the client (DECISIONS 368).
- Whether the documents name a publisher. The rule is that they name none (DECISIONS 318). Since 2026-11-23 some name one: EXTERNAL-PACKS.md, `STELE-SHA256SUMS`, FIRST-RUN.md with a second address of the same hand, and one line of UPGRADING.md. So do `examples/coverage`, in its README, a selection file and the default address of `fetch.py`, and a format name in `bean coverage`. A review raised this, and not the owner (DECISIONS 346).
- Left by the audit before release 0.8.7 (DECISIONS 356). The refusals of `bean compare -pack` print the file's own SHA-256 beside the flag. The list of a pack still names `-accept-pack` after the person passed it.
- The three picks for `-accept-pack`, each of which the owner can reverse (DECISIONS 354). The list of a pack with no record names the flag. Upper-case digits stay refused. `compare` refuses a second value.
- A publisher's relay for pointers to packs (DECISIONS 318). Decided: the tool reads a pointer first, and the relay comes last (DECISIONS 369, 371). A relay for notices between peers is in 0.9 (DECISIONS 360). Which relays the live run uses is not decided. The pick of the third-party relay and Blossom store is the owner's (DECISIONS 376).

## Later

Each path waits for its real case. The steps that are done are in DECISIONS.md.

### Path 1: a sealed package for one reader

Done: a seal with six words, a seal to a reader's address, and the `age` format. The review before a share says what leaves. Identity words show who signed. Passphrase-protected reader keys are built (DECISIONS 362). Blossom delivery moved up to "Now: toward 0.9" (DECISIONS 360). Open after 1.0:

- A key that the check page makes for a reader who has only a browser. A forged page would take a key that opens every package, so it needs a design of its own (SHARE-PLAN.md).
- A second, independent place for the check page's SHA-256, and a short address of the project's own.
- Whether `-seal` becomes the default, `bean share -except <id>`, and an end date for a package.

A reader who opened a package holds a copy for good. Withdrawing permission stops the next share, not the last one.

### Path 2: people compare with each other

A person with a condition learns from peers they trust. bean does not diagnose, rank treatments or advise. Done: one person to one person (path 1), and a reply that the person keeps (DECISIONS 290). Peer discovery cards on Nostr moved up to "Now: toward 0.9" (DECISIONS 360). Open after 1.0:

- **A statistic over a group** that hides each member's value. It waits for a real group and a real question.
- A reply from a reader who has only a browser, a peer's notes in the peer's own log, and a reply to a reply.

### Path 3: a device signs what it captures

An AION instrument signs each acquisition, and the person brings the signed records into their log. [DEVICE.md](DEVICE.md) is the format, with a checker and a software device. The hardware must have:

- a key that is made on the device and never leaves it;
- a certificate from the factory, if a reader is to see the maker and model;
- signed firmware, and its version in every record;
- a counter that never goes back;
- the time and storage to hash each raw acquisition.

Not built: `bean pair` and `bean import-device`, and the device's label wherever its records show. Open: whether any maker's certificate counts the same, with the reader choosing which makers to trust. A device signature shows which key signed which bytes. It does not show that the reading is accurate, or whose body was measured.

### Path 4: compare with public data, from any source

Done: reference packs, two NHANES packs on record, and `bean compare -pack` (DECISIONS 281, 309). A pool path with made-up contributors is built as a test (DECISIONS 334 to 336). `bean compare -pack` takes each row's cohort from two records of the person, `person.sex` and `person.birth` (DECISIONS 345, 348). `bean check-bundle -pack` computes a shared comparison by a pack again (DECISIONS 353). Open:

- **A second source, from another publisher.** The pack format does not lock before a second real source is built into a pack. Leads, none confirmed: other parts of NHANES, other open US survey files, and counts of genetic variants. Tables in journals may not be free to hand on.
- **The cohort from two records, for a pack that is not on record.** bean's code holds the sex and the ages of each cohort, for the two packs on record only. A pack states a cohort in words. A field for the sex and the ages would be a change to the pack format (DECISIONS 348).
- **More tests** by [REFERENCE-PLAN.md](REFERENCE-PLAN.md): values below a detection limit, more of the blood count, and a caveat with a size. The fasting tests need a weight of their own, which is a decision of their own.
- **A publisher signs a pack,** and **a person keeps their own list of packs** (DECISIONS 308). Public signed pointers and local publisher selection are required for 0.9 (DECISIONS 369). A publisher's list of pointers is a file of signed events, one on each line, and no event of kind 30063 (DECISIONS 371). The person's own signed list stays here, and independent publisher validation remains open.
- **The check page computes a shared comparison again,** when the reader gives it the pack. `bean check-bundle -pack` does since 0.8.7 (DECISIONS 353); the page in a browser does not yet. First the check moves into the code that the page runs, with its tests. Then the page takes a pack file from the reader, and fetches none. A pack with no record counts only with a SHA-256 that the reader types.
- **A pool of real people.** It needs a share that names its reader, written consent and a review of the law (DECISIONS 325, 328). It also needs a pack format for data that is not public ([POOL-PLAN.md](POOL-PLAN.md)). A pack lists every value of a cell, so a small pool shows each member's value.

### Portability check

A second publisher can serve the same public pack. With the first host unreachable, a reader checks the digest and repeats the offline comparison. The [read-only example](../examples/pack-host/README.md) gives the reader check. [HOST-PLAN.md](HOST-PLAN.md) records the operator trial. Each operator owns deployment, domain, access policy and operations outside this roadmap.

### Smaller paths

- Reading a lab report in a layout that bean does not know (DECISIONS 306).
- More importers, each from a real file, and a time zone flag for CSV times.
- A check of a whole export in Python.
- Whether a file that only another key's record names keeps its file at all.
- A neutral home for the project ([GOVERNANCE-PROPOSAL.md](GOVERNANCE-PROPOSAL.md)).
- `main` is protected since 2026-11-28, on the owner's word. The CI check is required, also for an admin. No review is required. On 2026-11-23, 17 commits had reached `main` with no pull request (DECISIONS 346).
- `internal/coverage` repeats the match rules of `internal/pack` to show them. Its tests are those of the command, with two of its own.
- A table of names for one quantity. It waits for a real case (DECISIONS 323).
- On the edge of a pack's cohorts, a row can advise a month of birth where no month gives a number (DECISIONS 348).
- A test that holds the sex and the ages of each cohort in bean's code to the menu that the pack's builder uses.
- `golang.org/x/crypto` v0.59.0, which needs `go 1.26.0`. `make vuln` names 3 listed faults in v0.55.0, and bean's code calls none. The move touches how a key is read, so it gets an audit of its own (DECISIONS 359).
- More linters beside `staticcheck`: `gosec`, `errcheck`, `govet` with all analyzers, and `nolintlint` (DECISIONS 359).
- A small skill for an assistant, with a version, beside `bean mcp`. It would hold the rules for an assistant of ONBOARDING.md.

## Bets

Exploratory directions beyond the current release path. Each bet states a hypothesis, what would prove it, what would kill it, and its trust boundary. None is committed work, and any network or aggregation component stays outside offline `bean`.

- **Bet 1: Signed multi-publisher pack catalogs.** The discovery and fetch path is now committed for 0.9 (DECISIONS 369); independent adoption and the signed static catalog format remain exploratory.
  - *Hypothesis:* Standardizing signed static `catalog.json` feeds and a small local companion fetcher lets any lab or pool publish packs without changing `bean`.
  - *Proves it:* A second independent publisher outside AION serves packs that peers pin by key, verify by SHA-256, and compare against offline.
  - *Kills it:* No second publisher wants to maintain reference packs.
  - *Trust boundary:* Discovery suggests candidates only. Trust remains local, explicit, and reproducible from primary source files.

- **Bet 2: Verifiable source attestation.**
  - *Hypothesis:* Hardware signing ([DEVICE.md](DEVICE.md)) or cryptographic proofs of lab portals (for example, TLSNotary) solve measurement provenance without a central platform.
  - *Proves it:* One real lab result or hardware acquisition carries an independently checkable provenance proof alongside its `bean` signature.
  - *Kills it:* Portal proofs break too often across lab updates, or hardware signing costs too much for early users.
  - *Trust boundary:* A user's `bean` signature proves authorship, never truth. Attestation narrows the gap to a named lab or device key.

- **Bet 3: Private aggregate pools (secure aggregation into `bean` packs).**
  - *Hypothesis:* Two-server secure aggregation (Prio / IETF DAP style) with lightweight in-range validity proofs lets contributors build a public `bean` reference pack without revealing raw values.
  - *Why not pure FHE or 2-person comparison:* A 2-person comparison leaks the other value from your own, and single-key FHE hides a trusted server.
  - *Proves it:* At least 100 opt-in contributors produce a differentially private `bean` pack where neither aggregator sees raw inputs and researchers reproduce summary statistics offline.
  - *Kills it:* Sybil or fake-claim resistance fails, or legal and consent requirements outweigh user value.
  - *Trust boundary:* Privacy holds only while the two aggregators do not collude and minimum cell sizes stay enforced. Building this requires an explicit owner decision.

- **Bet 4: High-pull opt-in benchmark pool.**
  - *Hypothesis:* A personal benchmark where raw sharing is taboo, yet true percentiles are compelling, drives organic adoption of private pooling faster than generic labs.
  - *Proves it:* Peers onboard themselves to contribute attested measurements and compare offline against the resulting pool pack, while keeping `bean`'s no-ranking, no-diagnosis rules intact.
  - *Kills it:* Unverified inputs poison the distribution, or contributors do not trust the privacy boundary enough to opt in.

## Not planned

- A view of two people side by side (DECISIONS 342), or any view that ranks or scores people.
- A command in bean that fetches from a network (DECISIONS 328 (g), 340 (d)). A fetch is a plain download, or a separate tool.
- A central data platform that a person cannot leave, or a UI beyond a static report.
- Health records on relays, or a public card of what a person holds.
- A service that computes a comparison from a person's value or cohort, paid or free.
- A wallet in bean, or a program that a pack names and bean runs.
- A unit that bean converts.
- Encryption of record files at rest. Use an encrypted volume.
- Whoop and Oura importers until there is a real export.
- Zero-knowledge proofs, and distributed trust scores.
- Any output that diagnoses, predicts or advises.
