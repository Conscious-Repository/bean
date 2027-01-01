# A first exchange between two people

This is one page for two people who each run bean in a terminal. One shares records, the other reads them and answers, and then the two change places. Then each compares with a pack from a host. No six words are read out. [SHARE.md](SHARE.md) has the reasons for each step.

**bean is not a diagnosing tool.** A note from a peer is that person's word, and not medical advice.

**Each person runs every command here at their own terminal.** A check prints the other person's values. So no assistant runs these commands, and no assistant sees a key file ([ONBOARDING.md](ONBOARDING.md)).

**A step marked (passphrase) asks for the passphrase of your key file.** Type it only at a terminal that no assistant reads, never in a chat. A terminal inside an AI app is one that an assistant can read.

In the examples, Ben shares and Ana answers.

## Before the call

1. **For hybrid addresses, both need bean 0.8.13 or later.** `bean version` prints the release. Release 0.8.9 protects reader key files with a passphrase, which is required before putting sealed packages on any hosted courier. Release 0.8.8 adds `check-bundle -signer` and `-share`. Release 0.8.7 adds `check-bundle -pack` and `-accept-pack` ([UPGRADING.md](../UPGRADING.md)).

   ```
   go install github.com/Conscious-Repository/bean/cmd/...@latest
   bean version
   ```

2. **Each has a log,** made with `bean init` ([ONBOARDING.md](ONBOARDING.md)), and one reading or more. A reading comes from an import, or you enter it by hand:

   ```
   bean add lab.cholesterol-total 187 -unit mg/dL -at 2026-11-01 -note "typed from my report"
   ```

   A value that you entered by hand reads like a lab's result. Say so in the note.

3. **Each makes a key file and an address, once (passphrase).** The folder must be there. bean writes over no file.

   ```
   mkdir -p ~/keys && chmod 700 ~/keys
   bean address -out ~/keys/bean.key
   ```

   From 0.8.9 bean asks twice for a passphrase, and protects the file with it. Choose one that you keep: nothing brings it back. An earlier bean writes a plain file.

   It prints your address, which starts `age1pq1`, and eight address words. Neither is a secret. Save both now. Copy only those 1959 characters into a message or a separate file. Never send the key file. Showing it again takes the passphrase. The key file is a secret. An export and the 24 words do not hold it. If you lose it, or its passphrase, no package that was sealed to its address opens again.

4. **Each sends their address to the other,** in a message. Do not send the address words in that message.

## The call

One call, by voice. Each writes down what the other reads.

- **Your eight identity words.** `bean whoami` shows them. They say which identity signs your records.
- **Your eight address words,** as you wrote them down. `bean address -key ~/keys/bean.key` shows them again (passphrase). They let the other person catch a wrong or swapped address.
- **Whether your key file has a passphrase.** Ask each other, and say it by voice. bean cannot check the other person's file. No package of yours goes on a public host while the reader's key file has none ([DECISIONS 362](DECISIONS.md)).

## Ben shares

```
bean ls
bean share -for <Ana's address> -note "my lipids" -out for-ana.bean <id> <id>
```

- `bean ls` shows the id at the end of each row.
- bean asks for Ana's eight address words. Type the ones from the call.
- bean shows what leaves, and what a seal to an address means. Read it, then answer `y`.
- bean prints the start of the share's id, and the whole id after `share record`. Tell Ana both, by another way than the package, such as a message in the call.
- Send `for-ana.bean` by a channel that you two already use. Do not put it on a public host.

## Ana reads, and answers

```
bean check-bundle -key ~/keys/bean.key for-ana.bean
bean reply -to for-ana.bean -key ~/keys/bean.key -for <Ben's address> -out reply-to-ben.bean <id> "Looks fine to me."
```

- Each of the two commands asks for your passphrase (passphrase).
- The check shows the signer's identity words. They must be the words that Ben read in the call. If they are not, stop.
- The check shows the start of the share's id. It must be the one that Ben told you.
- bean compares both for you. Add `-signer "<Ben's eight identity words>" -share <Ben's whole share id>` before the file's name. bean refuses a package that is not that one, and shows none of its records. If it refuses, stop.
- The check lists each record with its id. A note is about one record: give its id, or the first 6 digits or more.
- A comparison is shown as Ben claims it. With the pack it names, `bean check-bundle -pack <file> -key ~/keys/bean.key for-ana.bean` computes it again. That shows the arithmetic, not that the value is true. A pack that bean has no record of also needs `-accept-pack` with its publisher's SHA-256. Without `-pack`, the check names `tools/compare/reproduce.py` for this step. `-pack` does it with bean.
- `bean reply` asks for Ben's eight address words, says that you cannot open the reply again, and asks. Answer `y`.
- bean prints the start of the reply's id, and the whole id after `reply record`. Tell Ben both, by another way than the file.
- Send `reply-to-ben.bean` to Ben.

## Ben takes the notes

```
bean accept -key ~/keys/bean.key -signer "<Ana's eight identity words>" -reply <Ana's whole reply id> -label Ana reply-to-ben.bean
bean ls
```

- bean asks for your passphrase first (passphrase).
- `-signer` and `-reply` check Ana's identity words and reply id before showing any note. If either differs, bean refuses the reply and takes nothing.
- `-label` is the name under which Ana's notes show. `bean ls` then shows each note with `[peer Ana]`.

Then change places: Ana shares, and Ben answers.

## Or send through a courier (`bean-deliver`)

**Both need `bean-deliver` v0.4.1 or later.** Version 0.4.0 can miss a notice on a full public inbox. Older ones do not read a notice that names a separate store.

Instead of passing `.bean` files manually, two peers can route sealed packages and replies through any [bean-courier](https://github.com/Conscious-Repository/bean-courier) host using `bean-deliver`. `bean` stays offline; `bean-deliver` handles only sealed bytes and encrypted notices.

1. **Install `bean-deliver`** (Go 1.21 or later; it downloads Go 1.27.5 for the build). If you have a build before v0.1.2, read "A line of an earlier build" in its README first:

   ```
   go install github.com/Conscious-Repository/bean-courier/cmd/bean-deliver@latest
   ```

2. **One-time setup (both peers, at your own terminal):**
   - Read the courier operator's public statement before sending real health records.
   - Run `bean-deliver init` to create a passphrase-protected delivery key.
   - Run `bean-deliver host` and paste the courier address from the operator at the hidden prompt. With no private host, skip this. Then `send` and `receive` take `-inbox` and `-store`, as in [Use a signed inbox](https://github.com/Conscious-Repository/bean-courier/blob/main/cmd/bean-deliver/README.md#use-a-signed-inbox).
   - Run `bean-deliver me -address <your age1 address> -out me.contact` and exchange contact files.
   - In the voice call, also compare the first 16 digits of each delivery key, then pin each other: `bean-deliver contact add <name> <peer.contact>`.

3. **Send a share or reply:**
   - Create `for-ana.bean` with `bean share -for` (or `reply.bean` with `bean reply -for`). Note the printed `share record` or `reply record` id.
   - Run `bean-deliver send <name> <file> <share or reply id>`. Send that id to your peer out of band.

4. **Receive and verify (at your own terminal):**
   - Run `mkdir -p ~/inbox`, then `bean-deliver receive -out ~/inbox`.
   - For a share, run the printed `bean check-bundle` line with your key file and the sender's share id.
   - For a reply, run `bean accept -key ~/keys/bean.key -signer "<their eight identity words>" -reply <their whole reply id> -label=<name> <file>`. `bean-deliver` v0.1.0 prints this line without `-signer` and `-reply`.

See [bean-deliver's README](https://github.com/Conscious-Repository/bean-courier/blob/main/cmd/bean-deliver/README.md) for `take-back`, `list`, a second host, and assistant safety rules.

## Each compares with a pack

Each does this alone, at their own terminal: `bean compare` prints your own values. bean fetches nothing, so you download the pack yourself ([REFERENCE.md](REFERENCE.md)).

For current clinical-panel packs and open `catalog.json` discovery across public pack hosts, see [EXTERNAL-PACKS.md](EXTERNAL-PACKS.md). The example below fetches the baseline 20-measure pack from one public example host and verifies it by SHA-256:

```
digest=5cae07db64295d565ffae7c251c17fdb9f043dc0638868557275f8b0b0311efa
origin=https://stele.aion.bio
curl -fsS "$origin/$digest" -o nhanes.pack &&
  printf '%s  nhanes.pack\n' "$digest" | shasum -a 256 -c - &&
  bean compare -pack nhanes.pack
```

The digest above is the one bean records for the 20-measure pack. On Linux, use `sha256sum -c -` in place of `shasum -a 256 -c -`. Continue once the file passes and bean lists its cohorts.

```
bean compare -pack nhanes.pack -cohort male-30-39 -type 'lab.*'
```

- If Stele is down, set `origin=https://codex-reference-library-preview-aionbio.me-3ff.workers.dev` and repeat the download and check with the same digest. Both hosts use Cloudflare. Any lab can serve the same digest path. The [host check](../examples/pack-host/README.md) also works with either origin.
- The host sees your network address, the pack path and the time of the fetch. The reading and the choice of cohort stay on your machine.
- `bean compare -pack nhanes.pack` must say that bean has the pack on record. It lists the cohorts, and the type names and units that the pack takes.
- Choose your own cohort. A reading in another unit gets no number.
- One run sets every reading against the one cohort that you name, also an old reading. For a reading from when you were in another age group, run again. Name that cohort, and the reading by its id.
- From 0.8.5, bean can give each reading the cohort of its own date. It needs two records that you state once ([REFERENCE.md](REFERENCE.md#the-cohort-from-two-records)). You do not have to state them: `-cohort` needs neither.
- What bean checks here, and what no check shows: [ARCHITECTURE.md](ARCHITECTURE.md#what-bean-checks-in-a-comparison).
- With no host, build the same pack from the survey's files (REFERENCE.md). Its SHA-256 is the same.

## When a file does not open

| bean says | What to do |
|---|---|
| `is sealed to a key, not with words` | Add `-key ~/keys/bean.key` before the file's name. |
| `sealed to another address, or it was changed on the way` | `bean address -key ~/keys/bean.key` shows your address. Compare it with the one that the sender used. |
| `these are not the address words of this address` | You mistyped a word, or the address is not the one from the call. Ask again. |
| `-yes does not go with -key` | Run `bean accept -key` yourself, at a terminal. |
| `this is not its passphrase, the file was changed, or it is not a key file` | Run the command again, and type the passphrase again. Check that `-key` names your key file. |
| `there is no terminal to ask on` | Run the command yourself, at a terminal, and redirect neither standard input nor standard error. No flag takes a passphrase. |
| bean asks for six words | You run an earlier bean, or the sender sealed with `-seal`. Update, or ask the sender for the six words. |

**The way back to six words.** `bean share -seal` and `bean reply` without `-for` work as before. bean prints six words, and you read them out in a call.

## Keep, and write down

- **Keep your key file, and each package that you want to read again.** A backup of the log and an export hold neither ([README](../README.md#backups-and-a-lost-laptop)).
- **Write down how long the run took, from the install on, and where you were stuck.** The status of 0.9 is written from that ([ROADMAP.md](ROADMAP.md)).
