# Hybrid encryption by default: a new address mixes two locks, and an old one stops the seal

- **Date:** 2026-12-14
- **Asked by:** the owner, 2026-12-14. He adopted a revised 0.9 (DECISIONS 376), and then asked for this plan: "Yes, write plan".
- **Written by:** an assistant, from `origin/main` at `6d1e889`, and from a design scope that three reviewers read twice.
- **Project:** Bean
- **Agent:** codex
- **Model:** gpt-6.3-astra
- **Effort:** high
- **Owns:** H1: go.mod, go.sum, core/, internal/, cmd/, tools/, examples/, docs/, Makefile, README.md, CORE.md, SPEC.md, SECURITY.md, UPGRADING.md; H2: docs/
- **Beside it:** the client's part is a plan of its own, in the repository `Conscious-Repository/bean-courier`. That plan can run first, or at the same time.

## Desired end state

A new reader key is hybrid. ML-KEM-768 and X25519 together protect the file key. If combined correctly, either should still protect it if the other fails. An old key still opens every old package sealed to its address. A seal to an old address stops, after the address words. One typed phrase at a terminal allows one package, and nothing is stored. A standing permission never seals the old way. Release 0.8.13 holds all of it.

## What we are not doing

- Signatures. Ed25519, secp256k1 and Nostr signatures stay as they are, until the review of 1.0.
- The gift wrap of a notice (NIP-44). It holds a hash, a size and a share id, and no health record.
- The six-word seal, and the passphrase of a key file. Both are scrypt, with no public key.
- Forward secrecy, and a delivery key for each contact.
- Sealing old packages again. A package that someone copied before stays as it was.
- A hybrid reader in Python. `tools/second/unseal.py` keeps to the old kind in this release.
- A list of contacts in bean. bean still remembers no reader.
- The store in the notice, a route on a card, a list of requests, an open mode of the host. Those are rows 2 to 5 of the roadmap.

## Current state

Read in `origin/main` at `6d1e889`. A run reads each place again before it changes it.

- `go.mod` has `go 1.27.5` and `filippo.io/age v1.2.1`. That release has no hybrid recipient.
- `bean address -out` makes a key with `age.GenerateX25519Identity()` (`cmd/bean/address.go:105`).
- `bundle.ParseKey` wants one identity of type `*age.X25519Identity` (`internal/bundle/seal.go:260`).
- `bundle.ParseAddress` calls `age.ParseX25519Recipient`, and wants a round trip (`seal.go:227`). Its refusal says "62 characters".
- `core/permit.go:44` holds the pattern of an address in a standing permission: 58 characters after `age1`.
- `bundle.SealTo` takes one recipient. It wraps with `ownKey`, so that the sender can open the package once to check it (`seal.go:276`).
- `bundle.Asks` reads at most 4 KiB of header, and wants one stanza: `-> scrypt ` or `-> X25519 ` (`seal.go:73`).
- `share -for` and `reply -for` ask the eight address words (`cmd/bean/share.go:751`). With `-address-words` and `-yes`, a script seals with no terminal (`tools/pool/run.sh:86`).
- `share -permit` needs a terminal, and asks before it shares (`cmd/bean/permit.go:1345`). The address comes from the stored terms.
- `permit make` refuses a label that names another address, also when that permission is stopped (`permit.go:436`).
- A share record says `context.seal`: `"recipient"` or `"passphrase"`. Readers take `context` by its members (`internal/reply/reply.go:211`, `tools/second/checkbundle.py:157`).
- Places that replace or check the text `-> X25519 `: `internal/bundle/seal_test.go:121` and `:159`, `tools/second/bundles.sh:209`, `examples/delivery/run.sh:360`. The last one is a guard of the example's own send.
- About 80 tests seal with `-for` and a classical key.

The library, read at its tags:

- `filippo.io/age` v1.3.0 added the hybrid recipient: address `age1pq1...`, identity `AGE-SECRET-KEY-PQ-1...`, stanza `mlkem768x25519`.
- A hybrid address has 1959 characters, for 1216 bytes. A hybrid header is about 1650 bytes, so it fits the 4 KiB scan.
- v1.3.2 and v1.4.0 need the same modules. v1.4.0 marks `GenerateX25519Identity` and `ParseX25519Recipient` as deprecated.
- The plain `age` program opens a hybrid package from v1.3.0 on.

## Rules for a run

No run may trade these away. They are also in `.claude/skills/audit/SKILL.md`.

- The owner's shell may export `BEAN_DIR`, which points at a real log. Each run of bean starts with `env -u BEAN_DIR`, and names a scratch folder with `-dir`.
- No run reads, lists or builds on a real log. Fixtures are made up.
- No run makes a reader key for a person, sees a passphrase, or passes `-key` for a person.
- No run types `classical once` for a person. A test types it, at a terminal that the test made.
- No run publishes to a relay that is not on loopback.
- No run tags or releases. Each is the owner's word.
- One phase is one branch from `main`. `main` asks for `check` on the commit, so a push straight to `main` is refused.
- A lane lands a phase by itself, once `check` passes on the exact commit and the manual checks are made (DECISIONS 378). The owner's start of the lane is his word for that merge.
- Outside a lane, a phase is a pull request, and it merges only when the owner asks.
- The writer of a phase is not its reviewer. The reviewers are of another model than the writer.
- Before the push: `env -u BEAN_DIR make check`, and `tools/smoke.sh`.
- The documents keep the house style. `make prose` reads this folder too.
- A document names no person, no lab and no host. It says "the owner", "a second person" and "the reference host".

## Approach

One phase holds the whole change of bean, because `main` is a release. A half of it would leave `main` with a stop and no new key, or the reverse.

1. **The library is `filippo.io/age` v1.3.2.** It has the hybrid recipient, and no deprecation. Two reviewers found no mend up to v1.4.0 that bean's paths need.
2. **Two small types in `bundle`.** `Key` is an `age.Identity` that prints itself. `Address` is an `age.Recipient` that prints itself. `IsHybrid(Address)` and `AddressOf(Key)` are the only places that tell the kinds apart. About 14 signatures change by substitution.
3. **A new key is hybrid.** `bean address -out` makes a hybrid key. No flag makes a classical key.
4. **An old key still reads.** `ParseKey` takes either kind. `Asks` knows `-> mlkem768x25519 ` as a key package. `check-bundle`, `reply -to` and `accept` open an old package with the old key file.
5. **An address has one of two forms.** `ParseAddress` takes `age1pq1...` of 1959 characters and `age1...` of 62 characters, each with its round trip. A refusal names both forms, and says "from bean 0.8.13" of the long one. An address with a space or a line break gets a refusal that says so.
6. **A classical address stops the seal, after the words.** In `share -for` and `reply -for`, the eight address words come first, as today. Then comes the stop. The exception is the typed phrase `classical once`. It needs standard input and standard error to be terminals, whatever flags are given. No flag gives it, and `-yes` does not. Nothing is stored, so the next package asks again. One function holds this, and both commands call it. It reads the phrase from the same reader of standard input as the address words.
7. **A standing permission never seals the classical way.** `permit make -for` refuses a classical address. `share -permit` refuses a stored classical address, and exits with an error. There is no exception. `permit show` and `permit stop` still read an old permission. `core/permit.go` takes both forms.
8. **`SealTo` refuses a classical address by itself.** It takes one more value: a leave to seal the classical way. Only the function of the stop makes that value, after the typed phrase. With a classical address and no leave, `SealTo` returns an error, and writes nothing. After the seal, `SealTo` reads the header that it wrote. It wants one stanza: hybrid, or classical with a leave. `ownKey` stays as it is.
9. **bean prints the kind.** The sender's summary and `check-bundle` each say in one line which way the package is sealed.
10. **The share record says the kind.** A share or a reply sealed to an address gets one more member in `context`: `"wrap": "mlkem768x25519"` or `"wrap": "x25519"`. `context.seal` stays `"recipient"`. A record with no `wrap` says nothing of it, and no reader takes that as hybrid. The run first proves that bean 0.8.12 and both Python checkers pass over the member. If one does not, the run leaves the member out, and says so.
11. **The wrong one of two key files.** bean knows the kind of the package and the kind of the key. The refusal names both, and says which file to try.
12. **A second program opens what bean sealed.** A script builds the `age` program from the pinned module, and opens a hybrid package of bean with it. It is a script of `make check`, so that no workflow file changes. The Python reader gets classical packages made by that `age` program, with a classical key asked for by name. The documents name the gap. They never say "two independent readers" of a hybrid package.
13. **Tests and scripts.** The test helper makes hybrid keys. A few tests keep classical keys, for the old package and for the stop. Each place that replaces `-> X25519 ` is mended, so that it still tests something. The guard in `examples/delivery/run.sh` takes either stanza.
14. **Documents, in the same commit.** `docs/SHARE.md`, `docs/SHARE-PLAN.md`, `docs/COMMANDS.md`, `CORE.md`, `UPGRADING.md`, `docs/ONBOARDING.md`, `docs/KNOWN-GAPS.md`. A new entry of `docs/DECISIONS.md` narrows 326, 327 and 362.
15. **The version is 0.8.13,** ready and not released.

### The words a person reads

The two kinds are named once, where a person first meets them:

```
A new address starts with age1pq1 and has 1959 characters. It mixes two locks.
An old address starts with age1 and has 62 characters. It has one lock, and bean calls it classical.
```

The stop, after the address words passed:

```
Nothing was sealed. This address is the old kind, called classical.
Someone who keeps a copy of this package could open it years from now.
Safest: ask its owner for a new address. They run bean address -out with bean 0.8.13 or later.
Then hear its eight words in a call.
To seal this one package the old way, type: classical once
Anything else cancels.
```

With no terminal:

```
nothing was written: this address is the old kind, and there is no terminal to ask at. Ask the reader for a new address
```

`share -permit`, for a stored address of the old kind:

```
nothing was shared: the permission for <label> names an address of the old kind, and a standing permission never seals that way. Ask the reader for a new address. Then see step 8 of UPGRADING.md
```

The wrong key file, and the same the other way round with "newer":

```
<name> was not opened: the header says the address is of the old kind (classical), and this key file is of the new kind (hybrid). Try your older key file.
```

`bean address -key <old file>`, after the address and its words:

```
This key is the old kind, called classical. A future computer could open every package sealed to it.
bean still opens old packages with it. Give this address to no new sender.
For a new address, run bean address -out <new file>.
Keep the old file and any passphrase secret. Without them you cannot open old packages.
```

What the documents and the notes may say:

- A hybrid package wraps the file key with ML-KEM-768 and X25519 together. That protection depends on the implementation. A copy of the reader key still opens the package. Never "quantum-safe", and never "future-proof".
- Of an old key file: it opens every classical package ever sealed to its address. That includes one that a peer seals later with an older bean.
- Of a host: the header of a package is in clear, so a host sees which packages are classical.
- Of the six words: such a package rests on 66 bits and scrypt. For a host that keeps it for good, that is the weaker seal of the two.
- Not covered, and said beside it: signatures, the notice, sizes and times, and the eight address words of 88 bits.
- Of the guarantee: no path of bean 0.8.13 seals the classical way without the typed words. Never "no package leaves the classical way": an older bean, the `age` program and a script can.
- Of the typed words: they are a hold against habit. A program with a terminal of its own can type them. The rules for an assistant say that it never does.

### What a person does

This is the text for `UPGRADING.md`, in this order.

1. Install bean 0.8.13 first, both of you. 0.8.12 cannot read a new address, or open a package sealed to one.
2. Each of you runs `bean address -out <new file>` yourself. An assistant never makes a key, and never sees a passphrase.
3. Keep your old key file for now. It opens every package sealed to your old address.
4. Give your new address by a file or a paste, and its eight address words by a call. A new address is a changed key, so each of you checks it again.
5. With `bean-deliver`: write your contact file again with `me -address <new address>`. Publish your card again if you have one.
6. With `bean-deliver`, for your peer: remove the file of their pin, then run `contact add` with their new contact file. Hear their identity words again in the call.
7. Seal nothing to an old address. bean 0.8.13 stops you there, and asks.
8. For each old permission, run `bean permit show <label>`. Note the types, start time and waiting IDs. Run `bean permit stop <label>`. Check its `stopped/` folder and ask the reader which shares arrived. For missing or stopped packages, check the IDs in `context.records` with `bean show <share id>`. Run `bean permit make` yourself with the new address, a new label and a new folder that exists. The old label stays taken. The `-since` cutoff uses observation time. A delivery date can skip records still owed. Keep the old start to cover the same period, or handle earlier records separately. The new permission can repeat records already sent. Check the new list with `bean permit show` before sharing.
9. Remove an older bean from your machine. An older bean seals to an old address with no question, and so does its `share -permit`.
10. To read an old package, name the old key file with `-key`. To reply, put the sender's new address after `-for`.
11. The old key file is yours to keep or to destroy. While you keep it, whoever gets it opens each old package that they hold. Once you destroy it, you open none of them again, and a copy in a backup stays. bean never asks you to destroy it.
12. A script that seals with `-address-words` and `-yes` now stops at an old address. Give it a new one.

Steps 5 and 6 need a `bean-deliver` that takes the new kind of address. That is the client's plan. If its tag does not exist yet, the text says so.

## Phases

A phase is done when its automated checks pass on the exact head, and its manual checks are made.

| Phase | What | Automated checks | Manual checks | Status |
| --- | --- | --- | --- | --- |
| H1 | **The whole change of bean:** items 1 to 15 of the approach, with the words and the twelve steps above. One branch. The run's report says what it measured: the size of the browser page before and after, and the proof of item 10. | New tests, by these names. `TestAddressOutMakesAHybridKey`. `TestParseKeyTakesBothKinds`. `TestAnOldKeyOpensAnOldPackage`. `TestParseAddressTakesBothForms`. `TestParseAddressRefusalNamesBothForms`. `TestAsksKnowsTheHybridStanza`. `TestSealToRefusesAClassicalAddressWithNoLeave`. `TestSealToWritesOneStanza`. `TestShareStopsAtAClassicalAddress`. `TestReplyStopsAtAClassicalAddress`. `TestYesNeverGivesTheException`. `TestClassicalOnceAtATerminal`, which also shows that the next package asks again. `TestPermitMakeRefusesAClassicalAddress`. `TestSharePermitRefusesAStoredClassicalAddress`. `TestAnOldPermissionStillShowsAndStops`. `TestShareRecordSaysTheWrap`. `TestOlderReadersPassOverTheWrap`. `TestTheWrongKeyFileNamesBothKinds`. A script of `make check` opens a hybrid package of bean with the `age` program. `env -u BEAN_DIR make check` passes, and so does `tools/smoke.sh`. CI passes on the exact head: `check` and `govulncheck`. | The full audit of `.claude/skills/audit/SKILL.md` on the diff, until a lap of new reviewers has no must-fix. In it: take the refusal out of `SealTo`, and see its test fail. The owner approved H1 with `wrap` and waived the separate reading of the stop (DECISIONS 380). | done |
| H2 | **After the release.** `docs/ROADMAP.md` says that 0.8.13 is out, and which tag of the client reads the new address. Row 1 leaves the table of builds. No code. | `env -u BEAN_DIR make prose` passes. CI passes on the exact head. | The owner released 0.8.13 and tagged the client before this phase starts. | release recorded in the [roadmap](../ROADMAP.md) |

## Rollback

To take H1 back, revert its commits before the release. After the release there is no way back for a person who made a new key: their peers hold the new address. A package sealed the new way stays readable only with bean 0.8.13 or later, or with `age` 1.3.0 or later. So the release is the point of no return, and it is the owner's word.

## Concepts added or retired

- Added: a hybrid address and a classical address. The typed phrase `classical once`. The leave of `SealTo`. The member `context.wrap`.
- Retired: "an address has 62 characters". A new classical key. A standing permission to a classical address.

## Weaknesses that stay

- Every existing pair starts again: a new key, new words by voice, and new permissions with new labels and folders.
- An older bean on a machine keeps sealing the classical way, with no question. Only the person can remove it.
- bean has no memory of a reader. It asks at every classical seal, and that is its only hold.
- The typed words can become a habit, and a program with a terminal can type them.
- In the test suite, bean and the `age` program share the same library. The Python checker verifies the contents after opening, but cannot decrypt a hybrid package.
- A hybrid address is too long to read or to type. It moves by a file or a paste, and only the eight words can be heard.
- ML-KEM-768 is young. X25519 stays beside it. A fault in the library's joining of the two would open both.
- On a system where bean cannot test for a terminal, there is no exception at all.

## Where the design comes from

A design scope, written on 2026-12-14, went through two audit laps. Each lap had three new reviewers, one for each paragon. The assistant checked each finding in the code before it took it.

- Lap one: all three said to build with changes. Eight must-fixes were taken.
- Lap two: one seat had no must-fix, one had one, and one had three. All four were taken into the text.
- No third lap ran. So the diff of H1 gets its own full laps.
- Where the seats differ: the Linus seat would cut the member `wrap`, since no test of the brief reads it. The other two keep it. It is in this plan, and it is the owner's to strike.
- Two seats chose v1.4.0 of the library, and the Linus seat v1.3.2. The modules are the same, so the choice is one of size.
- In H1, with Go 1.27.5 and a clean commit stamp, the browser page grew from 3,835,456 to 3,882,148 bytes. The increase was 46,692 bytes (1.22%). A second build of the same commit matched byte for byte.
- For item 10, `TestOlderReadersPassOverTheWrap` built 0.8.12. That release and both of its Python checkers accepted signed shares and replies carrying `wrap`. The test also opened a share and a reply written by 0.8.12.
