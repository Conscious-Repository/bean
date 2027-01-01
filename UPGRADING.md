# Upgrading

Read this before you run a new build of `bean` on a log that you already have. It lists the changes that alter what an existing log shows. A new build changes no record, id or signature. Only [a change of the format](#if-the-format-changes-before-10) could. A new build reads the same files and can judge them differently.

## Check a new build on copies of your log

This is the one way to see what a new build changes in your log. Each build gets its own copy, because commands hide and restore files (SPEC.md 7.6). Save this as `bean-check.sh`. Set `log` to your folder and `repo` to your checkout of the bean source. Set `ref` to the build to try (`origin/main`, or a branch such as `origin/round3`). Then run `bash bean-check.sh`.

```
set -euo pipefail
log=~/health; repo=~/src/bean; ref=origin/main
d=$(mktemp -d "$HOME/bean-check.XXXXXX")      # new, empty, mode 0700
trap 'rm -rf "$d"' EXIT                         # the copies hold your keys
git -C "$repo" fetch -q origin
mkdir "$d/src"
git -C "$repo" archive "$ref" | tar -x -C "$d/src"
(cd "$d/src" && go build -o "$d/bean-new" ./cmd/bean)
cp "$(command -v bean)" "$d/bean-old"          # the build you use today
cp -R "$log" "$d/old"
cp -R "$log" "$d/new"
for b in old new; do
  rc=0; "$d/bean-$b" -dir "$d/$b" verify > "$d/$b-verify.txt" || rc=$?
  echo "exit $rc" >> "$d/$b-verify.txt"
  "$d/bean-$b" -dir "$d/$b" ls -all -json | sort > "$d/$b-records.txt"
done
same=yes
diff "$d/old-verify.txt" "$d/new-verify.txt" || same=no
diff "$d/old-records.txt" "$d/new-records.txt" || same=no
echo "same: $same"
```

The script stops with an error if a step fails, for example the fetch or the build. Then it has checked nothing.
The first `diff` shows new errors, warnings and exit codes.
The second shows each record that only one build shows. A line with `<` is valid only under the old build. A line with `>` is valid only under the new build.
`same: yes` means the new build shows your log exactly as the old one does.
The script deletes its folder when it ends.
Do not run `purge` or `gc` on the copies. Only they erase anything.

## If the format changes before 1.0

A release before 1.0 can change the record format. That release then brings a way to carry forward each record that the release before it accepted. That includes records typed by hand, which have no source file. It does not leave this to a new import.

A record that is carried forward can get a new id and a new signature. The release says so when it does. The promise is about the records in your log. It does not cover a package that was already sealed for another person. Keep a backup before each upgrade.

## Changes

### 0.9.0

The feature-complete beta. It is 0.8.13 with the fixes below. A log, a package and a key file from 0.8.13 need no change. From an earlier release, follow [0.8.13](#0813-2026-12-15).

**What is fixed.**

- `restore -export` of a frozen log left its files out, and then told you to run `bean migrate`. Now the files come back first. If you did this with an earlier release, keep the export and restore from it again.
- A folder sync could bring back a deleted record that waits for `bean gc`. It then stayed in `objects/`, where the next sync copied it on. Now the next command that loads the log hides it again, and `gc` erases it. A damaged file in its place no longer stops `gc`, or puts the deleted photo into an export.
- `bean add` that refused a record could still store its photo, encrypted. No record named the photo, and an export wrote it out. Now the record is checked first. An export counts such photos on the line `blobs that no record names`.
- `bean add` signed text that is not UTF-8 with other characters in place of the bad bytes. Now it refuses the text. It also keeps `1_000`, `0x10p2` and a number with too many digits as text, and refuses them with a unit.
- The review of `bean import` could differ from what bean then signed. A CSV column named `raw_value` stood in place of the number, and the CSV importer now refuses that name. The review now also shows each reading's time and note, and the types of the readings past the first 300. Below them it names every other field, such as a lab's comment. A text that could pass for a number, a unit or a flag stands in quotation marks.
- An importer's first record keeps the file, and the review did not show it. Now it names each other field of that record. bean refuses one that also holds a value, a time, a note or a flag. It also refuses a reading that names a file, and a comparison from an importer.
- `bean import` kept the file and then refused a line that it could not sign. Now it checks every line first. A process that an importer left behind could change a reading after the review. Now it cannot open that file.
- `bean accept` showed only the text of a note. Now it shows the time of the note, and any other field that its writer signed.
- `bean ls` and `check-bundle` left out the unit of a value that is text, such as `<0.5 mg/dL`. Now they show it.
- `ls`, `share` and `check-bundle` showed some values that are not text or a number as a blank. Now they show them as written.
- `-at` and `-since` refused a day whose midnight a clock change skips, as in Havana or Santiago. Now they take it.
- A pipe in place of a file no longer holds `sync` or `import-export`. The `stats` tool answers for very large readings. An assistant no longer learns the full id of a deleted record or file from a short one.
- A reference pack can no longer claim a reply or a bare `comparison` as a reading. A claim by a pack on record about a text is now marked as misstating the pack.

**Update the delivery client.** Both peers need [`bean-deliver` v0.4.1](https://github.com/Conscious-Repository/bean-courier/tree/cmd/bean-deliver/v0.4.1/cmd/bean-deliver). Version 0.4.0 lets them choose separate inboxes and stores. Version 0.4.1 also finds older notices on a public inbox that gives only some at a time. Older clients ignore a local block.

**What was shown before this release.** One person ran the [six checks](docs/plans/2026-12-20-two-person-trial.md#results-one-person-2026-12-31) in both roles, with made-up records. One round went through a third-party relay (`relay.nostr.com`) and Blossom store (`nostr.download`), with no server software of this project. No claim is made that their operators are independent of each other. Two people ran an earlier exchange on 2026-12-01, on the reference host only.

**What was not shown.** Two people who each choose their own services. A check of the words by voice with hybrid addresses. A live upload to the open reference host, which is tested on loopback only. Whether `relay.nostr.com` refuses to show a reader's notices to others was not measured.

The record format is still a draft. It locks at 1.0. The [promise above](#if-the-format-changes-before-10) holds until then.

### Public pack discovery with bean-packs v0.2.0 and signed links (2026-12-15)

**Refresh the rules for an assistant.** Copy rules 6 and 7 of [ONBOARDING.md](docs/ONBOARDING.md) again. You choose the relay, publisher and host separately. Saving an event requires its full ID and a separate request. [Install the reader](docs/EXTERNAL-PACKS.md#find-and-fetch-with-bean-packs) at `cmd/bean-packs/v0.2.0` for `browse` and `find -keep`.

Existing comparisons stay unchanged. A new [optional signed link](docs/EXTERNAL-PACKS.md#keep-the-announcement-with-a-comparison) can disclose the linked comparison when shared. Review standing permissions that include `reference.*` or a broader set before adding a link.

### 0.8.13 (2026-12-15)

**Change your reader address together.** New reader keys use the hybrid seal of [age](https://github.com/FiloSottile/age/releases/tag/v1.3.0). Old packages and log records stay as they were. No signing key changes.

**Check the client before steps 5 and 6.** Both peers need [`bean-deliver` v0.3.0](https://github.com/Conscious-Repository/bean-courier/tree/4bdb0ca5268a7eddff765f6a719c6aacb3906c9e/cmd/bean-deliver) or later to pin hybrid addresses and send hybrid packages. Version 0.2.0 does neither. Until both clients can send hybrid packages, skip those two steps, keep the old pins and exchange sealed files by hand.

1. Both people install bean 0.8.13 or later first. Check with `bean version`. Release 0.8.12 cannot read the new address or open a package sealed to it.
2. Each person runs `bean address -out <new file>` at their own terminal. An assistant never makes this key or sees its passphrase.
3. Keep your old key file for now. It opens every package sealed to its address. Keep its passphrase too.
4. Copy only the text starting with `age1pq1` into a message or a separate file. Never send the key file. Read the eight address words over a call. Both people check the changed address again.
5. With `bean-deliver`, write a new contact file with `me -address <new address> -out <new file>`. Publish your card again if you use one.
6. Get the new contact file. Check the delivery key digits, identity words and new address words by voice first. Move the old pin from `contacts/` to a private folder outside it. Run `bean-deliver contact add` with the new file. If it fails, you can put the old file back. Confirm the current address before sending.
7. Ask for a new address before you send. After the address words, an old address stops each share and each reply. Only typing `classical once` at the terminal allows that one file.
8. The hybrid build refuses to seal under a classical permission. That permission stays in force until you stop it. For each old permission, run `bean permit show <label>`. Note the types, start time and waiting IDs. Run `bean permit stop <label>`. Check its `stopped/` folder and ask the reader which shares arrived. For missing or stopped packages, check the IDs in `context.records` with `bean show <share id>`. Run `bean permit make` yourself with the new address, a new label and a new folder that exists. The old label stays taken. The `-since` cutoff uses observation time. A delivery date can skip records still owed. Keep the old start to cover the same period, or handle earlier records separately. The new permission can repeat records already sent. Check the new list with `bean permit show` before sharing.
9. Remove older builds from your machine. An older bean still seals to an old address without asking about the kind, also with `share -permit`.
10. For an old package, give `-key` the old file. To reply, give `-for` the sender's new address.
11. You decide whether to keep the old key. Whoever gets it and its passphrase can open any copies sealed to that address. Without it you lose that access. A backup can still hold a copy.
12. A script with `-address-words` and `-yes` stops at an old address. Give it the new address and the words you checked.

New shares and replies to addresses record the kind in `context.wrap`. A record without that field makes no claim about the kind. New records use `bean@0.8.13` in `source.adapter`.

### 0.8.12 (2026-12-13)

No record changes, and `bean verify`, `bean ls` and `bean rotate` print the same for an existing log ([DECISIONS 373](docs/DECISIONS.md)).

- **An install by version now builds with Go 1.27.5 too.** `go.mod` asks for it in its `go` line. Go reads that line for `go install ...@latest` as well as in a clone.
- **0.8.11 named go1.27.5 only in its `toolchain` line.** Go reads that line in a clone, and not for `go install ...@v0.8.11`. That build used your own Go, if it was 1.25 or later.
- **An older Go, from 1.21 on, downloads go1.27.5 for the build.** With `GOTOOLCHAIN=local` it stops, and prints `requires go >= 1.27.5`. Then install Go 1.27.5 or later.
- **The `go` line also sets the defaults of Go's `GODEBUG` settings.** They are now those of Go 1.27. bean reaches one: `bean coverage` refuses a URL with a second colon in its host.
- **An example of such a URL is `https://a.b:80:80/`.** 0.8.11 took it, and read its host as `a.b:80`. Now the source selection is refused, as for any other bad URL.
- **A Go module that requires bean must now say `go 1.27.5` or later.**
- **`source.adapter` of a record that bean writes says `bean@0.8.12`.**

### 0.8.11 (2026-12-11)

No record changes, and `bean verify`, `bean ls` and `bean rotate` print the same for an existing log ([DECISIONS 372](docs/DECISIONS.md)).

- **bean builds with Go 1.27.5 in a clone.** `go install ...@v0.8.11` builds with your own Go, if it is 1.25 or later: see 0.8.12. Go 1.27.5 mends two faults in Go's standard library, which a check of 0.8.10 named.
- **One fault is in Go's reader of JSON.** A crafted input can make it use much memory and time. bean reads JSON in `bean import`, in an export, from an assistant over `bean mcp`, and in a coverage source.
- **The other fault is in Go's HTTP/2 code.** bean runs no server and makes no request. The check names it through a path that bean does not take.
- **`source.adapter` of a record that bean writes says `bean@0.8.11`.**
- **Copy the rules for your assistant again.** [ONBOARDING.md](docs/ONBOARDING.md) gained rules 6 and 7 after 0.8.10, for `bean-packs`. They say what an assistant does with `choices`, `-accept-pack` and `-unknown-pack`.

### 0.8.10 (2026-12-04)

No record changes, and `bean verify`, `bean ls` and `bean rotate` print the same for an existing log with no permission. One record gains an optional member: a share under a standing permission ([DECISIONS 370](docs/DECISIONS.md)).

- **New: `bean permit make`, `show` and `stop`, and `bean share -permit <label>`.** [SHARE.md](docs/SHARE.md#a-standing-permission) says what they do. A log with no permission prints as before.
- **A share under a permission holds `context.series`,** 32 hex digits. No rule of a bundle reads it. Release 0.8.9 and `tools/second/checkbundle.py` pass such a bundle, and print nothing of the member.
- **`local/permits/` is new.** It never syncs, and an export does not hold it. Copy a log with its `local/` and it comes along. On a new machine, make each permission again with `-continue`.
- **`bean import` can end with one more line for each permission:** when records wait under one in force, or when one is unreadable. With no permission, it prints as before.
- **`bean help` and the usage line of `bean share` name the new forms.** The usage line of `share` has a second line.
- **`bean share` takes `-permit` and `-again`.** A script that passed either flag to 0.8.9 got exit 2. `-again` without `-permit` still exits 2.
- **`source.adapter` of a record that bean writes says `bean@0.8.10`.**
- **`bean check-bundle -signer` with no `-share` prints one more line,** before `That is all that these lines show`. It says that the check does not show which share it is, whether it is the latest, or whether one is missing. It still asks for the id of the share.
- **`bean append`, `append -corrections`, `append -agent` and `bean add` refuse a record of type `share`.** 0.8.9 wrote one, signed by you. Only `bean share` writes a share record now. A share record that is in a log already reads as before.
- **`bean rotate` prints one more line when a standing permission that is not stopped is on the machine.** It says that none is in force now. With none, `rotate` prints as before.
- **`bean restore` and `bean migrate` print one more line when the log holds shares under a standing permission.** It says that the terms did not come. With none, they print as before.
- **ONBOARDING.md rules 2 and 5 change.** An assistant may run `bean permit show`, and `bean permit stop` on the person's word. It never runs `bean permit make` or `bean share -permit`. It moves a file that went into `sent`. `show` gives it the reader's address, and so the address words.

### 0.8.9 (2026-12-02)

No record changes, and `bean verify`, `bean ls` and `bean rotate` print the same for an existing log. A reader's key file can have a passphrase ([DECISIONS 362](docs/DECISIONS.md)). A plain key file reads as before, with the same lines and exits.

- **`bean address -out` asks twice for a passphrase on a terminal,** and protects the new file as `age -p` does. It prints `wrote the key file <path>, with a passphrase`, and the lines for such a file.
- **With no terminal, `bean address -out` makes no key, and exits 1.** A script adds `-plain`, which writes the plain file of 0.8.8 with the same lines. bean's own scripts do so.
- **`bean address -key`, `check-bundle -key`, `reply -to -key` and `accept -key` read a protected key file.** They ask for its passphrase on a terminal only. With no terminal they refuse, and read nothing.
- **`-yes` never gives or skips a passphrase.** `bean accept -yes -key` is still an error of use.
- **A refusal of a key file is now one whole line.** Before, `check-bundle` and `reply -to` printed `<package> was not opened: ` before it. Now the line starts `the key file <path>`.
- **An age file that no passphrase opens, given as a key file, gets new words.** One that is sealed to a key says so. One in armor, or with two stanzas, says why, and what bean reads. 0.8.8 said of each: `it is an encrypted age file`.
- **A build before 0.8.9 refuses a protected key file.** It prints `it is an encrypted age file. A key file that is protected with a passphrase is one, and this bean does not open such a key file`.
- **A sender's review says one line in other words.** `bean share -for` and `bean reply -for` said that a program that runs as the reader opens the file with no word typed. Now that holds only if the reader's key file has no passphrase, and bean cannot tell.
- **`tools/second/unseal.py -key` reads a protected key file,** with the passphrase as one line on standard input.
- **Two errors of use come earlier.** `check-bundle -unpack` into a folder that is there now stops before the check, with exit 1, and asks for no words. `reply -to` refuses an id that is no id, or an empty note, before it asks for anything.
- **The usage line of `bean address` does not name `-plain`.** `bean help` and the documents do.
- **`go.mod` names `golang.org/x/sys` as a direct need.** It was already needed, at the same version. bean calls it for one call to the Linux kernel.
- **`bean accept` takes `-signer` and `-reply`,** matching `check-bundle -signer -share`. They name the signer and reply id that you expect. On a mismatch, bean shows no note, takes nothing, and exits 1 with `reply REFUSED`. Without the two flags `accept` prints what it printed before. `bean reply` prints one more line telling the sender to share the whole reply id out of band.
- **`bean accept` parses `-words` and `-label` more strictly.** `-words` given twice exits 2, where the last one counted before. An empty `-words` or `-label` exits 2.
- **`bean compare -pack <file>` shows a pack's menu without a log.** Running it in an empty folder prints the pack's digest, measures and cohorts, and writes nothing. Comparing readings still requires an initialized log.
- **`bean check-words` checks your 24 paper words without rotating.** It reads them on one line from a terminal only, with echo off, and checks your identity secret and chain commitments. With no terminal it refuses and checks nothing.
- **`bean coverage` adds `-list`, shows reading values and cohort spreads, and improves errors.** `-list` verifies all pinned packs and guides and prints available cohorts without needing a log. Plain output now prints each reading's value and the cohort's median and 25th to 75th range (`p25`, `p50`, `p75` in `-json`). Missing asset and cohort errors name what is missing and list available cohorts. Empty flag values exit 2.
- **A row of `bean coverage` has a new shape.** It was `<id>  <test>  <type>  (<status>)`. It is now `<id>  [<test>]  <type>  <value>  (<status>)`, and the test is left out when there is none. Each match line has `(median <p50>, 25th-75th <p25>-<p75>)` before `, by the pack`. A script that reads these lines must change. `-json` only adds `p25`, `p50` and `p75`.
- **`examples/coverage/stele.sources.json` no longer pins the 13- and 20-measure core packs** (`a646d6ec…` and `7460c20c…`). It keeps the 23-measure one. A selection of your own is not changed. A claim that names a dropped pack still names its digest: fetch that digest to replay it.
- **Interactive `bean rotate`, `bean restore` and `bean init -nostr -` hide typed secrets via kernel ioctl.** `bean` no longer calls `stty` from `PATH`, flushes typeahead, and restores echo on Ctrl-C.
- **`bean rotate` and `bean restore` refuse a terminal on standard input when standard error is not one.** In 0.8.8 they read the 24 words with the echo on, and the prompt went elsewhere. Now they do nothing, and exit 1. `-list` works as before. Words from a file or a pipe read as before. `bean init -nostr -` refuses in the same case, and makes no log.
- **A flag given with an empty value exits 2,** as from a shell variable that is not set. Before, most of them counted as not given, and some failed later. `compare -pack ""` was already an error of use. The refusal says that the value was empty. These are the flags:
  - before the command: `-dir`. It no longer falls back to `$BEAN_DIR`.
  - `add`: `-unit`, `-at`, `-about`, `-corrects`, `-photo`. `-note ""` is still taken.
  - `ls`: `-type`, `-since`, `-until`, `-author`. `share`: `-type`, `-since`, `-until`.
  - `init`: `-nostr`. `rotate` and `restore`: `-no-seal`, `-no-seal-file`, `-nostr`, `-identity`, `-export`. `rotate` refuses the last two with any value. `migrate`: `-also`, `-also-file`, `-nostr`.
  - `purge`: `-reason`. `agent`: `-label`, `-identity`. `mcp`: `-label`. `accept`: `-label`, `-words`.
  - `compare`: `-pack`, `-cohort`. `coverage`: `-assets`, `-cohort`, `-report`. `check-bundle`: `-unpack`.
- **Three commands take their flags in another way.** `bean purge` accepts `-reason` after the id, `bean mcp -label` requires `-write`, and `bean agent pair` refuses `-identity`. MCP `log_entry` also refuses `comparison`, `reply`, `person.sex` and `person.birth` even with a custom `vocabulary.md`. For `person.sex` and `person.birth` the refusal says that the person adds them with `bean add`.
- **`bean agent init` with no `-label`, on a copy with no personal key, prints `bean agent pair <npub>`.** 0.8.8 printed `bean agent pair <npub> -label ""`, which the new build refuses.

### 0.8.8 (2026-11-28)

No record changes, and `bean verify` and `bean ls` print the same for an existing log. Three small changes to `bean check-bundle -pack` and its documents ([DECISIONS 357](docs/DECISIONS.md)), and two new flags. Without the new flags and without `-pack` the check prints what it printed before.

- **The last line for a bundle with no comparison has new words.** It states both exits: 3 with `-pack`, and 0 without it. A script that looks for `Without -pack, its exit is 0` finds it no longer.
- **That line says also when a file was refused, or a flag did not count.** In 0.8.7 only a line above said so.
- **`bean check-bundle` takes `-signer` and `-share`** ([DECISIONS 358](docs/DECISIONS.md)). They name the signer and the share that the reader expects. A package that is not that one ends with `bundle REFUSED`, exit 1. Without the two flags the check prints what it printed before, byte for byte.
- **`bean share` prints one more line,** after the start of the share's id. A share with six words, and a plain bundle, say also that the check page in a browser takes no such flag. It tells the sender to send the whole id by another way, for a reader's `check-bundle -share`.
- **`go.mod` asks for Go 1.25, where it asked for 1.24** ([DECISIONS 359](docs/DECISIONS.md)). Two libraries that bean does not call directly are newer. Go still downloads the toolchain that `go.mod` names. A build with Go 1.24 and `GOTOOLCHAIN=local` stops, and names the Go that it needs.
- **A record of the type `comparison` alone is `CANNOT CHECK`,** as one of another type `comparison.*` is since 0.8.7. `tools/compare/reproduce.py` fails for it too.

### 0.8.7 (2026-11-27)

No record changes, and `bean verify` and `bean ls` print the same for an existing log. `bean compare -pack` gets one flag ([DECISIONS 351](docs/DECISIONS.md)), and `bean check-bundle` gets two.

- **`-accept-pack <sha256>` uses a pack that bean has no record of, when the file has that SHA-256.** Pass the SHA-256 that the pack's publisher states.
- **When the file has another SHA-256, bean stops with exit 1, and prints both values.** A value that is not 64 lower-case hex digits is an error of use, with exit 2. So is an empty value, and so is a second `-accept-pack` ([DECISIONS 354](docs/DECISIONS.md)).
- **The results are those of `-unknown-pack`.** Each row says `pack NOT on record`, the warning stays, and a saved claim holds the same texts. bean stores nothing of the flag.
- **`-unknown-pack` works as before.** The two flags together are an error of use, with exit 2. With a pack on record, `-accept-pack` checks the SHA-256 too, and changes nothing else.
- **The cohort from two records is still for a pack on record only.** `-accept-pack` does not change that.
- **The refusal of a pack with no record has new words.** It names `-accept-pack <sha256>` first, then `-unknown-pack`. A script that looks for `pass -unknown-pack` finds it no longer.
- **The list of a pack with no record names `-accept-pack`.** Its last line, the WARNING, now ends with two sentences that name the flag ([DECISIONS 354](docs/DECISIONS.md)). It is still one line, and still the last.
- **`bean check-bundle -pack <file>` computes each comparison by a pack again** ([DECISIONS 353](docs/DECISIONS.md)). Without `-pack` the check prints what it printed before, byte for byte.
- **With `-pack`, lines follow `bundle ok`.** Exit 3 means the bundle passed, and a comparison did not compute again or was not checked. Exit 1 still means a bundle that failed. A bundle with no comparison exits 3 with `-pack`.
- **A pack that bean has no record of counts only with `-accept-pack <sha256>`,** as in `compare`. With a pack on record, that flag fails the check, as in `reproduce.py`.
- **Without the flag, the comparison's own line says so:** `computes again, with a pack NOT accepted` ([DECISIONS 355](docs/DECISIONS.md)).
- **A record of another type `comparison.*` is `CANNOT CHECK`,** and the check does not pass ([DECISIONS 356](docs/DECISIONS.md)). `tools/compare/reproduce.py` now fails for such a record too. Before, it did not read it.
- **`bean compare` with `-cohort`, `-accept-pack` or `-unknown-pack` and no `-pack` names what is missing.** Before, it printed only the usage. The exit is still 2.

### 0.8.6 (2026-11-26)

No record changes, and `bean verify` and `bean ls` print the same for an existing log. Only `bean share` changes ([DECISIONS 350](docs/DECISIONS.md)).

- **A share no longer carries a `person.sex` or `person.birth` record because another record is `about` it.** In 0.8.5 it did. Any record can name one with `about`: `bean add -about`, `bean append`, or an assistant's `log_entry`.
- **Such a record now stays home, and the share says so.** A line names it: `not shared: <id>, which <id> is about: it is your person.birth record, which goes only when you choose it. Name it by its id, or pick it with -type person.birth.` A record that was corrected or deleted stays home with the line of 0.8.5.
- **It goes when you choose it.** Name it by its id, or pick it by a type that matches its own: `*`, `person.*` or `person.birth`.
- **A share of 0.8.5 cannot be taken back.** Only a share that held a record `about` one of the two can hold it. `bean ls -type share` lists your shares. `bean check-bundle <folder or file>` lists what one holds. A sealed file needs its six words or your key.
- **Nothing else changes.** Any other record still brings the record it is about, one step.

### 0.8.5 (2026-11-26)

No record changes, and `bean verify` and `bean ls` print the same for an existing log. `bean compare -pack` can take each reading's cohort from two records that you state ([DECISIONS 348](docs/DECISIONS.md)).

- **With `-cohort`, a run that compares prints the same lines** and saves the same claim, with the new version in its adapter. It reads neither of the two records. An error of usage shows a new usage line.
- **With only `-pack`, nothing changes.** bean lists what the pack holds.
- **`bean compare -pack` with readings and no `-cohort` was an error, with exit 2.** It started with the words `name a cohort of the pack with -cohort:`. In three cases it is still that error, with a sentence more. They are: with `-save`, with a pack that is not on record, and when no `person.sex` or no `person.birth` record counts.
- **The new way is for a pack on record, with no `-save`.** bean then checks the selection and reads the log, as it does with `-cohort`. An error there comes first. Record ids beside `-type` give exit 2. No reading that matches gives exit 1. As every read, it writes the cache in `local/cache`.
- **That way can now delete a saved comparison.** As every `bean compare` with readings, it first deletes the saved comparisons of a reading that was corrected or deleted. In 0.8.4 this command stopped before that. It does so also when it then stops for a record.
- **With both records, that command prints a table.** Each row has the cohort of the age on the reading's own date, in a new COHORT column. [REFERENCE.md](docs/REFERENCE.md#the-cohort-from-two-records) has the rules. It saves no comparison.
- **Which records count.** A record counts when your identity signed it about you, with the source `self` and no import ref. A comment about another record does not count. `bean add` with no `-agent` and no `-about` writes a record that counts.
- **If your log already has a record of type `person.sex` or `person.birth`,** bean now reads it. Until now bean gave these types no meaning. `bean ls -type 'person.*'` shows what your log holds. A record that breaks a rule stops that command with exit 1, and not 2. The stop names the record by id. With `-cohort`, bean reads neither.
- **The two records are optional, and they are ordinary records.** Whoever reads your log reads them: a copy, an export, a share of `*`, and an assistant with `bean mcp`. A share of `lab.*` or of a comparison does not carry them.
- **An earlier release gives the two records no meaning.** It lists them with `bean ls`, like any record. There, `bean compare -pack` with readings and no `-cohort` stays an error.
- **Copy the rule for your assistant again.** [ONBOARDING.md](docs/ONBOARDING.md) now tells it not to ask for your sex or birth, not to add these records, and not to choose a cohort for you. A record that it adds with a plain `bean add` is signed under your identity.
- **The usage line of `compare -pack` changes.** It shows that `-save` needs `-cohort`, and that readings can come with no `-cohort`.
- **bean builds with Go 1.27.4.** Go downloads it on the first build. It mends a fault in Go's HTTP server. bean runs no server, and a check of the built programs named that fault for 1.27.3.
- **No saved comparison reads differently.** No text of a claim changes, and the two packs on record are the same two.

### 0.8.4 (2026-11-25)

No record changes, and `bean verify` and `bean ls` print the same for an existing log. bean reads three more pack formats, and `bean coverage` prints more ([DECISIONS 346](docs/DECISIONS.md)).

- **bean reads `pack/2`, `pack/3` and `pack/4`.** Release 0.8.3 refuses each: `unsupported pack format: expected "pack/0" or "pack/1"`. A pack that 0.8.3 reads compares the same. [REFERENCE.md](docs/REFERENCE.md#the-file) says what each format adds.
- **A `pack/2` match can need signed fields of the reading.** They are the source system and context fields, such as the test, the panel and the fasting state. A reading without them gets no percentile. bean prints the fields that the pack requires.
- **A `pack/3` table can hold a reported zero.** A comparison with such a table has method version 2. Every other table keeps version 1.
- **A `pack/4` pack can match a ratio that a report prints with no unit.** The reading must have no `unit` member. The pack must name the source system, the test and the panel.
- **bean has no record of any pack in these formats.** `bean compare -pack` takes one only with `-unknown-pack`, and each result says so. The two packs on record are the same two as before.
- **Release 0.8.3 lists a comparison that it cannot compute again.** It shows a comparison that 0.8.4 saved with a `pack/3` or `pack/4` pack, and `bean verify` passes its signature. It cannot read that pack.
- **`bean coverage` is new since 0.8.3.** Its plain output names the caveats of each percentile by number, and says what a percentile means. A caveat or a source name of a pack is a quote, with the SHA-256 of the pack. So are the words of an assay guide. A quote is cut at 400 bytes. A measure id of a pack is not a quote. Its formats are drafts and can change.
- **A pack with the same number of measures can be another file.** [EXTERNAL-PACKS.md](docs/EXTERNAL-PACKS.md) lists packs of 13, 20 and 23 measures in `pack/2`. Each has another SHA-256 than the two on record, and bean has no record of them.
- **`bean compare -pack` shows a caveat that the pack states as a quote:** `the pack says: "..."`. Only the other caveats are bean's words. The cohort's text is in quote marks too, and the list of a pack starts with `The pack's title:`. A saved comparison holds the same texts as before.
- **A refusal names the fields that a pack requires.** It starts with `required signed fields:` or `required signed evidence:`. Release 0.8.3 said only that the source, test or panel does not match. `bean add` writes no such fields: import the report.
- **`tools/compare/reproduce.py` refuses a saved comparison with another source system, or with a member more.** One that bean saved passes as before. The `reproduce.py` of release 0.8.3 prints `DIFFERS` for a comparison with a `pack/2`, `pack/3` or `pack/4` pack, since it cannot read the pack.
- **`bean coverage` refuses a selection or a guide with a key in upper case.** [COMMANDS.md](docs/COMMANDS.md) names two new members of its `-json` output.
- **Tell your assistant not to run `bean coverage`** unless you ask. It prints your values. [ONBOARDING.md](docs/ONBOARDING.md) has the rule to copy again.

### 0.8.3 (2026-11-23)

Bean reads both `pack/0` and `pack/1`. A `pack/1` publisher can require the signed source system, printed test name and panel alongside the type and unit.

- The two packs that bean has on record use `pack/0`: 13 measures (`10555d67…`) and 20 measures (`5cae07db…`). You can keep using the copies you already have.
- The 23-measure iron pack uses `pack/1`. Check its [external publisher digest](docs/EXTERNAL-PACKS.md) before using `-unknown-pack`.
- A Quest “% SATURATION” row compares only when its signed fields match the iron panel rule. A missing or different panel yields no percentile.
- Existing imports already contain their signed fields. Run the comparison on your existing log.

### 0.8.2 (2026-11-21)

A reference pack may have a cell of any number of people. Nothing in a log changes, and no saved comparison reads differently ([docs/REFERENCE.md](docs/REFERENCE.md), DECISIONS 333).

- **A pack with a cell of fewer than 30 people is read.** Until 0.8.1 bean refused the whole pack. A result from such a cell has the caveat of a small cohort, and N shows the number.
- **Whoever builds such a pack, and whoever reads it, both need 0.8.2.** An earlier bean refuses the pack: `… has an n that is not a whole number from 30 to 2147483647`. The `check.py` of an earlier release refuses it too: `… has an n that is not from 30 to 2147483647`. Its `reproduce.py` cannot compute a comparison that was saved with such a pack.
- **With only the survey's packs, there is nothing to do.** Update before you open a pack with a small cell.
- **The survey's packs do not change.** Their builder still leaves out a cell of fewer than 30 people. `bean compare` without `-pack` still gives no number for a cohort of fewer than 30.
- **One line changes.** For a cohort that a pack has no table for, bean says: `the pack has no table of this measure for this cohort`. It gave a reason before, which was one of several.
- **`tools/pack/check.py` reads the same packs.** Its line for an n that the format does not take is now: `… has an n that is not a whole number from 1 to 2147483647`.

### 0.8.1 (2026-11-18)

A reply can be sealed to the address of the person who shared. Nothing in a log changes. `bean share` and a reply with six words are as before ([docs/SHARE.md](docs/SHARE.md#a-reply-to-an-address), DECISIONS 330).

- **New flags.** `-for <address>`, `-address-words` and `-yes` on `bean reply`, and `-key <file>` on `bean accept`. No flag that existed changes its meaning.
- **`-yes` does not go with `-key` on `bean accept`.** It is a usage error, exit 2. `bean accept -key` asks on a terminal.
- **Both people update first.** Release 0.8.0 does not take a reply that is sealed to an address. `bean accept` prints `this file is sealed to a key. bean accept takes a reply, and this bean seals a reply with words: nothing was taken`, exit 1. With `-key` it prints its usage line, exit 2. Its `bean reply -for` prints `A note that starts with - is read as an option. Put -- before the first id.` and its usage line, exit 2.
- **One line of `bean accept` changes.** For a file that is sealed to a key, without `-key`, it now says: `this file is sealed to a key. Open it with bean accept -key <your key file>: nothing was taken`. Exit 1, as before.
- **`bean check-bundle` on a reply that a key opened** names `bean accept -key <their key file>`. For any other reply it names `bean accept`, as before.
- **A `reply` record can say `"seal": "recipient"`.** It names no address. An earlier bean reads it as any other `reply` record: no check reads that member.

### 0.8.0 (2026-11-18)

A package can be sealed to a reader's address. Nothing in a log changes, and `bean share -seal` with its six words is as before ([docs/SHARE.md](docs/SHARE.md), DECISIONS 327).

- **New commands and flags.** `bean address` makes a reader's key file, or shows its address. `bean share -for <address>` seals to it. `-key <file>` on `bean check-bundle` and on `bean reply -to` opens such a package. No flag that existed changes its meaning.
- **Both people update first.** A reader with release 0.7.2, or with its page, cannot open a package that is sealed to an address. What they say is wrong for such a file. A bean that has `bean address` can open one.
- **What `bean check-bundle` of release 0.7.2 prints for such a file.** First `Type the six words of this package, then Enter:`, and such a package has no words. With no words typed it prints `problem: <file> is sealed: it opens with the six words that its sender gave you`. With six words of the list it prints `problem: <file> was not opened: it is not sealed with words: this is another kind of age file`. Then `the package did not open: nothing was checked`, exit 1.
- **What the page of release 0.7.2 shows for such a file.** The box `This file is sealed. Type the six words that its sender gave you, with a space between them:`. After six words it says `This file did not open.` Then it says `Nothing is known about “<file>”. Check the six words and type them again. If they are right, the file was changed on the way: ask the sender for a new one.`
- **Nothing is read wrongly.** Release 0.7.2 opens no such file, and shows no record of one.
- **A share record can say `"seal": "recipient"`.** It names no address. An earlier bean reads such a record as any other share record: no check of a log or of a bundle reads that member.
- **What changes for a file that you have.** A package with six words opens as before, with the same lines. An `age` file that is not such a package is now refused before bean asks for words. bean says what the file asks for: a key, or something that bean does not open. The page asks its check what a file asks for, before it shows the box for words.
- **A place that reaches your log's folder through a link is now refused.** So is one that names the folder in other capitals, on a disk that does not tell them apart. That holds for a bundle, a reply and a key file. Before, bean judged the path as it was written. `check-bundle -unpack` has no such check, as before.
- **An `age` file in armor is refused by name.** Before, bean said that it could not read it as a zip file.
- **A key file is not in your log.** `bean restore`, `bean export` and a copy of the log do not hold it. If you lose the file, you cannot open what was sealed to it.
- **A reply still makes six words.** `bean accept` takes no file that is sealed to a key.

### 0.7.2 (2026-11-17)

One fault is mended, and one table changes. Nothing in a log changes.

- **A share with `-files` carried a kept file as a public file by its record's type alone.** A record of the type `reference.file` can name any file. `bean append` writes such a record, and you or an assistant of yours could have run it. With `-files`, a share took the file of each such record that a shared record was about, and the review called it "the public file". Nobody had to name the record. A review of the plan for reference data found this (DECISIONS 321, 322).
- **Now a file is public only when bean has its SHA-256 on record:** a file of the survey as CDC serves it. bean checks the bytes against that SHA-256 before the file leaves. Any other kept file goes only when you name its record by its id.
- **What changes for you.** A kept copy of a survey file that is not the one on record no longer goes with a comparison. That is a copy that `bean compare` uses only with `-unknown-files`, or a file of a data set that bean has no SHA-256 for. `bean share` names each such file and says what to add to the command: the id of its record. A script that shared such files does not fail. It sends fewer files, and says so on stderr.
- **Whether a file of yours left this way.** If you kept files only with `bean import`, no private file left: `bean import nhanes` keeps only a file that reads as a file of the survey. A `reference.file` record that names another kind of file comes from `bean append`. To be sure, look at each share that you made with `-files`. Run these yourself, or ask your assistant to.
  1. `bean ls -type share` lists your shares.
  2. `bean show <id>` shows a share. Under `context`, `files` has one entry for each file that the share carried, with the `sha256` of its bytes and the id of its `record`. A share that carried no file has no entry there.
  3. Compare each `sha256` with the list below. A file with one of these is a file of the survey, as CDC serves it.
  4. Any other file went because you named its record, or by this fault. What a record says of itself, such as a `dataset`, proves nothing here: `bean append` writes that too.

  If a share carried a file that you did not mean to send, its reader has that file. bean cannot take it back: ask the reader to delete it.

  ```
  c0b46e0345ea19404928656277c8b0d10b0cca348a9b2fe4fc3c67e8b7ee73ec  DEMO_J
  0291a6a4f6d82dac8392c8c992b519946824dfeda01647935520cf506ed9f4ab  TCHOL_J
  9f4eb41b89f0c9f3d6262f873e671eeb2f2eb40581a8426b2a3c8fd4fc19439e  HDL_J
  35f07094573a0061a03ed609a5a363b34eb1b1c7065d1623b43d72e132a8a654  GHB_J
  00f964098dc91272e415344554cbf1b627ecaeb2eda201518527446a7d81e742  CBC_J
  8d675e42d8826ac98714b2c3dd4c5138a5e353fb4424f7eff5e6db4a01ce838a  BMX_J
  390ae5205acfbcb87e0ca3d9aabd1c801b60657d3f2802ac08d5b3ed93f0af6d  DR1TOT_J
  5bcd5722c1892883b96a9d7fed0befadabacae313f800fadc0133cd5dd00c4c6  BIOPRO_J
  6bc5775797aafbd627316b6208418275fb8951cd571276e1a64436769afa16d5  FERTIN_J
  ```
- The table of `bean compare` starts each row with the date the sample was taken, as `bean ls` shows it. The rows are in order of that date, then of type. A script that read the table by column, or by a line that starts with `lab.`, reads it one column off. Saved comparisons do not change.

### 0.7.1 (2026-11-16)

One fault is mended. Nothing in a log changes.

- A comparison that you saved with a pack that was not on record says so in its caveats. When a later bean put that pack on record, a check of the comparison said `the claim MISSTATES this pack`, and `tools/compare/reproduce.py` said that it differs. Both were wrong: the caveat was true on its day. Now such a comparison reads with no mark, and computes again. Release 0.7.0 has this fault for a comparison that an earlier build saved with the pack of 20 measures.

### 0.7.0 (2026-11-16)

The first release with a tag. Nothing in a log changes.

- `bean version` says 0.7.0, and names the commit that the program was built from. Two builds of one version are told apart by it.
- A record that bean writes itself says `bean@0.7.0` in `source.adapter`. A comparison that you saved with 0.6.0 is not saved a second time.

- `bean compare` compares seven more tests: six of the biochemistry profile, and ferritin. It needs the files `BIOPRO_J` and `FERTIN_J` in the log ([docs/COMPARE.md](docs/COMPARE.md)). Without them, a reading of such a test now says `not comparable: needs BIOPRO_J`. Before, its type was named under `No reference data`. The line that lists the types with reference data is longer.
- A second reference pack is on record: 20 measures, from eight files. The first pack stays on record, and a comparison that you saved with it still checks.
- `bean import lab` keeps a report that it cannot read, with none of its values, and asks first. Before, it wrote nothing. `bean purge <id>` takes the file out, and bean then refuses that same file.

### 0.6.0

- `purge` no longer writes the import ref of the deleted record into the tombstone. Anyone with your identity secret could test guesses of the deleted reading against it. Only `local/purged-refs.jsonl` keeps the ref. Back that file up. Without it, a new import of the same source data brings the reading back. Tombstones from the build of 2026-10-30 keep `context.purged_ref`. Nothing reads it.
- `bean sync -max-mb` is gone. Sync only from your own copies.
- A rotation can no longer name a current or earlier signing key as its next recovery key. Nor can it name a recovery key already on the chain (`key reuse` or `recovery not advanced`, SPEC 5.8). bean never writes such a rotation. If another tool did, that rotation and the rotations after it stop counting. The key that it would have retired stays the head key, so its later records become valid. The records of the new key become invalid (`key not in chain`).
- `bean version` says 0.6.0. `export` writes `"spec": "bean-v0"` in `manifest.json`. Nothing reads that string.
- On an agent-only copy, `verify` fails with `own identity missing` when the person's genesis is gone.
- `gc` erases a target whose first tombstone became invalid while another valid tombstone still deletes it. It waits 7 days from that other tombstone's hold.
- A record of a too-new identity gets no `hidden pending gc` warning.

### Compare and share (2026-11-10)

- `sync` refuses a folder that is not a copy of your log. Read a bundle that someone sent with `check-bundle`.
- A correction or deletion of a reading deletes the saved comparisons of that reading. `purge`, `add -corrects`, `append`, `import`, `sync`, `import-export` and `verify` do this, and say how many.
- `verify` and `gc` refuse extra arguments with exit 2. Before, they ignored them.
- `bean-import-lab` 0.5.0 reads Quest Diagnostics reports.

### Rules N1 to N4 (2026-10-30)

Four rules changed. bean never wrote a record that the new rules reject. Most effects make records invalid, but some make records valid. A record of an unknown version that is not in canonical form no longer halts its identity. The records and tombstones of that identity count again. A deletion with a small-order signature is now invalid, so its target comes back. The check above shows both kinds.

- N1: one time syntax (SPEC 3.5). A time is `YYYY-MM-DDTHH:MM:SS`, an optional dot and 1 to 9 digits, then `Z` or `±HH:MM`, with real ranges. A comma, the offset `+24:00`, the year 0000 and more than 9 fraction digits are now invalid. `bean add -at`, `bean mcp` and `bean-import-csv` take only this form. The CSV importer keeps other time text in `context.raw_time`.
- N2: Ed25519 as libsodium checks it (SPEC 4.4, 4.5). A key that is not the canonical encoding of a curve point, or that has small order, is `bad key`. A signature whose R has small order is `bad signature`. Random keys never hit these cases. The object cache of an older build is dropped once.
- N3: the canonical check comes before the version check (SPEC 3.8 steps 13 and 14). A file of a newer `v` that is not in canonical form is `not canonical`. It does not sync and cannot halt an identity.
- N4: a signing key is never a recovery key (SPEC 5.8). A genesis whose `value.key` is its own recovery key is `key reuse`. So is a succession whose `value.key` is the key that signs it or its own next recovery key.

### Too new and output (2026-10-30)

- `verify` exits 3, and `gc` refuses, only when your own identity has records from a newer bean. Another too-new identity, for example a stranger's genesis of a newer format, only prints `too new: <id>`.
- `reindex` and `local/cache/index.json` are gone. Nothing read the file. You can delete it.
- Verify output changed, but no record changed between valid and invalid:
  - a correction with missing targets prints one `held` line, and none when it is invalid;
  - a retired key's deletion that the rotation did not seal is `not sealed`, also when the identity is frozen;
  - a too-new identity gets no other lines;
  - a tombstone with blobs names `blobs`;
  - a record of an `hlog.*` core type says only `old format`.

### Lab importer and onboarding (2026-11-09)

- `bean import labcorp` is now `bean import lab`, and the binary is `bean-import-lab` (adapter `bean-import-lab@0.4.0`). Readings keep `source.system` `labcorp`, so an import made before dedupes with one made now.
- `bean import` shows what it read and asks before it saves. In a script, pass `-yes`. Without a terminal and without `-yes` it writes nothing.
- `bean mcp` offers `read_blob` only with `-blobs`, and `log_entry` refuses lab results. `bean restore -export` rebuilds a log from an export.

### Seventh audit (2026-11-07)

Reads change only on frozen logs and for a reading whose correction is hidden; no record changes between valid and invalid (DECISIONS 203 to 224).

- `purge` says when a file stays: `the file <id> is kept: N other records name it`, and a second line for deleted records that wait for `gc`, records about someone else and damaged files. It can now purge a record of a newer format.
- `purge` and `gc` remove a sync tool's conflict copy of the deleted record (`name (conflicted copy).json`, `.sync-conflict-…`). A file under such a name never keeps a blob.
- `export` lists `withheld_records` (damaged files a deletion names, left out) and `missing_blobs_of_others` (a count). A record of a newer format unlocks a file only when the right key signed it. That key is the key of the chain head, or a recovery key the chain commits to.
- `import-export` reads `manifest.json` as a stream: at most 1 MiB per JSON token, nesting at most 16.
- `bean import` exits 128 plus the signal number when stopped, and stops the importer's whole process group. The Labcorp importer reads a report by a strict grammar (0.3.0). It refuses lines it does not know, including tabs and non-ASCII. It also refuses a name that may hold its value, and a value it does not know. Try it on your own report first.
- A key paired under two names, from two of your machines, answers to either name.

- On a frozen log, a deletion signed by a key below the fork no longer hides every record it names. A record that no freeze rule puts in doubt, such as an agent's reading, stays visible.
- A reading whose only correction is hidden shows again, with a status that says why.
- `sync` fails with `no log in <src>` when the source holds no log, and exits 1 with `skipped N bad record files, M bad blobs` when the source is damaged. It judges deletions on both copies together, and it repairs a damaged file even when its size and time are unchanged.
- `export` writes record files that fail their checks to `invalid/`, and files no record names to `blobs/` (`unreferenced_blobs`). It decrypts a file only for a record of yours or of a paired agent. A file that only a stranger's record names is listed in `not_exported_blobs`.
- `import-export` needs `manifest.json`, refuses an export of another identity, and refuses records you purged (`refused N purged`). Hand-made export folders need a manifest.
- A `changed:` line names the input's type, and says why when `-corrections` cannot write it either.
- One agent key per machine has one label. `mcp -write -label B` or `agent pair -label B` on a key paired as A is refused; use the same label or none. `mcp -write` without `-label` keeps the key's name.
- `blob put` refuses a file over 256 MiB. A bad time in `ls -since`, `ls -until` or `add -at` exits 2. `ls` shows a kept file as `file <media type> <hex>`, not `series`.
- Importers: Labcorp 0.2.0, Apple Health 0.2.0 and CSV 0.6.0 name the kept file by digest (`report_sha256`, `export_sha256`, `file_sha256`), not in `blobs`. So purging the file record erases the file. Readings from older versions still name the file in `blobs`, so the file stays until they are purged too. Labcorp refuses a name that runs into the result column, rows before the header, and a duplicate test that differs in comment or lab. Apple Health keeps exports with correlations, and stores percentages as fractions with unit `1`. `bean import csv` works.
- `bean import` checks the importer's first record and your deletions before it stores the file, so a file you purged is not stored again.

### Re-audit fixes (2026-11-07)

No validity rule changes: `bean verify` prints the same lines for the same files. Commands change:

- `rotate` and `restore` need `-seal-all` once the old key has signed anything. Without it they show what the old key signed and stop. A wrong `-no-seal` id is now an error. Update your scripts.
- An import with a new value for a reading you already have now says so and exits 1. It used to skip it in silence. `append -corrections` writes it.
- `ls`, `show`, `export` and the MCP tools exit 3 for a too-new identity instead of showing nothing. For a frozen identity they warn and exit 4.
- `export` writes everything it can, also past a missing stored file, and records of a newer format.
- For a frozen identity, reads show what both sides kept, and `ls -all` marks the rest. New: `bean migrate`, for a frozen identity only.

### Change notes C25 to C29 and K1 (builds from 2026-10-30)

If you never ran `rotate` or `restore` on your log, nothing changes for you.

- C25: erasure follows record files, not validity. `purge` and `gc` erase a blob only when they erase a record that names it and no other record file names it.
- C26: a retired key writes nothing valid. A succession seals every record of the outgoing key. A record of an older key that the next succession does not seal is `not sealed`. On a log that was rotated with an earlier build, the records of the old key were not sealed, so they are now `not sealed`.
- C27: duplicate groups include the author. A record of one key is never a duplicate of a record of another key.
- C28: seal continuations. A rotation that must seal more than about 200,000 records writes `bean.seal` parts. Builds before C28 cannot read such a rotation.
- K1: only the head key, or a recovery key that the chain commits to, can make an identity too new. Other records of a newer format are `ungated`.
- C29: `rotate` and `restore` go past a halt by the head key.

### The rename to bean (2026-10-28)

A log from before the rename (types `hlog.*`) fails with `old format`. Make a new log with `bean init`.
