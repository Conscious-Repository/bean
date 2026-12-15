# A first host for the survey's packs

This is for anyone who sets up, or reviews, a publisher's first host. This plan records the original design and its reviews (DECISIONS 337). For the [live example](EXTERNAL-PACKS.md#find-and-fetch-with-bean-packs), see DECISIONS 383. On 2026-12-15 a publisher served a signed file and a read-only relay under the same name. The relay reads a reviewed file of events. It accepts no network writes. The public check used HTTPS for the pack and a separate local trial used Blossom.

**It changes nothing in bean.** bean fetches nothing. It signs no upload and no pointer. A host and a relay are programs that exist. A publisher chooses its own network address, terms and keys. The reader has no default operator.

**A host is a convenience, and never a gate.** A file and its SHA-256 on a page is a full publication ([REFERENCE.md](REFERENCE.md)). Any web server does that, and it is the cheapest way. A file host of the Blossom kind and a relay are additions. The owner wants the relay (DECISIONS 318), and said that the lab's server can host both. A person can also build each pack from the survey's files, with no host at all. That way stays.

**bean does not diagnose.** A pack says where a value lies in a sample, and not whether it is healthy.

## The need

The owner asked for this plan on 2026-11-19, and said where it can run:

```
we have a server in the lab we can host a relay + blossom on
```

This plan records the stages of the first host trial. Each publisher runs its own deployment. The sharing trial in [ROADMAP.md](ROADMAP.md) can start with a local inbox.

## What was known when the host trial was planned

**H1. The steps ran on one machine.** `examples/pool/run.sh` uploads a file, publishes an event of kind 1063, finds it, and fetches the file. It uses the test server of `nak` 0.22.3. That server keeps everything in memory, and is no host. Of the rules below, the trial tried only the first.

**H2. Caddy served both packs on loopback.** The checks covered a restart and a second local server with the first stopped. Private TLS also passed on loopback. A live lab, outside reader and production TLS still await a trial.

**H3. The two packs are in no repository as files.** A person builds each with `bean-pack-nhanes` from the survey's files. REFERENCE.md states the SHA-256 of each, and bean has both on record.

**H4. No second person has stated the digests of the survey's files.** `tools/receipts` tallies such statements, and has had no real one.

**H5. Nothing ties a pack to a publisher.** A record of a publisher's bean identity is not built. A pointer shows a key, and no more. Under DECISIONS 371 a publisher signs its pointers with a key that it keeps, and states that key on its own page. No publisher does so yet. That ties a pointer to the page, and not to a bean identity.

## What was decided before, and by whom

**By the owner.**

- **A relay is in the first setup** (DECISIONS 314, 318). The reviews said that a file host is enough to begin. He wants the relay and its pointers tried from the start. The earlier Blossom trial includes it at stage 2 and opens it at stage 4. The read-only path below can run first (DECISIONS 344). Nothing depends on the relay.
- **He gave the word to host the two packs of the survey** (DECISIONS 314). He had read the survey's terms. They limit how the data is used, and say nothing on handing it on (DECISIONS 313).
- **The first data on a publisher's host is those two packs** (DECISIONS 325).
- **No package of his goes on a public host** before a key file can have a passphrase (DECISIONS 328). bean can protect one from 0.8.9. He asks each reader by voice whether their file has one, since bean cannot check it (DECISIONS 362).
- **No publisher is special, and the documents name none** (DECISIONS 318).
- **The address is a name under the publisher's own domain** (DECISIONS 338). Which name is open.

**By the reviews of DECISIONS 313 and 317.**

- **A publisher's own key waited** for a design that says how a reader knows the publisher when a key is lost. DECISIONS 371 overrides that condition for the key that signs pointers. The design for a lost key is still open.
- **A rehearsal with a throwaway identity comes before any real key.** Whether a real key is made after it, and when, is the owner's to decide.

**The rehearsal (DECISIONS 371).** It runs the pointers of stage 4 with a key that is thrown away, and publishes nothing. It also shows whether `nak` asks for a passphrase at a terminal. Nobody tried that. The file host's stages are a publication all the same: the packs are the real ones, and what they make public cannot be taken back. No stage rehearses a bean identity of a publisher, recovery words or a successor.

## What goes on the host

The two packs of the survey, each under its SHA-256.

**What never goes there.** The author proposes this list. The owner's rule of DECISIONS 328 is narrower: it covers his own packages.

- A pack of made-up people, also in a trial. On a host it can mislead.
- A sealed package of a person, or a record of a person.
- A key of bean, or a Nostr key.

The rules below keep other files off the file host. The relay is different: the content of a pointer is free text. The owner reads its words before it is signed.

## The rules of the host

The first three come from the reviews of DECISIONS 313 and 317. The author proposes the others.

- The file host serves a file under its SHA-256.
- The logs hold no network address of a person, and are kept for a week at most. That is the publisher's word: nobody can check it.
- A pointer is a hint for finding a pack. It does not show who the publisher is, and puts no pack on record.
- **Proposed:** the file host and the relay answer anyone. A reader needs no account and no key, and for a pack only a web client.
- **Proposed:** the file host takes the two packs, and no other file. Then uploads are closed. A new pack opens them again, by the owner's word.
- **Decided for him by the paragons (DECISIONS 371, changing 337 (f)).** The relay takes events of kind 1063 from the publisher's key for pointers, whenever it announces a pack. It takes no event of another key. So no other person's event is kept there.
- **Proposed:** the address is served with TLS.
- **Proposed:** when no program can hold a rule, the owner decides. He takes another program, or the rule changes in this document first. No rule is worked around.

The static example allows exactly two paths and has no upload endpoint. A Blossom trial must test its upload rules separately.

A reader can check the bytes that they fetch, and that TLS answers. What the host takes and what it keeps are settings of the publisher. A reader cannot check those.

A second publisher copies what it wants of this, and asks nobody. It reads the terms of its source itself: the word to host its copies is its own. The two packs of the survey are on record for anyone who serves them. A pack of another source is not, and compares only with `-accept-pack` or `-unknown-pack`. The list is in bean's code, so a new pack gets on it only by a change to bean. REFERENCE.md says that this falls short of the rule that no publisher is special.

## The keys

The author proposes this part, and the owner decides.

No secret key of bean and no secret Nostr key of a person is on the server. A person signs on another machine. The server has secrets of its own: the key of the TLS certificate, and what asks for that certificate. Whether a program makes a key of its own is not known.

- **The upload key** is made at stage 3 for the two uploads, and is not kept after the last try with it. A program that takes uploads without a key needs none.
- **The rehearsal's key** signs the pointers of the rehearsal, and is not kept after the last try with it. It is the throwaway identity of the rule above.
- **The key for pointers is kept (DECISIONS 371).** It is made once, after the rehearsal and on the owner's word. It is encrypted with a passphrase, and is never on the server. `nak` signs with it, at the publisher's own terminal.
- **`nak key encrypt` takes the secret and the passphrase on its command line.** So the key is made in a shell that keeps no history. If the rehearsal shows that `nak` asks for no passphrase at a terminal, no real key is made with it.
- **The trial of stage 2 has keys of its own, and so has each try that must be refused.** They are made the same way as the rehearsal's key, and are not kept.
- **Each key that is thrown away is made as `examples/pool/run.sh` makes one:** by a command, into a variable of a shell, and into no file. Other users of a machine can see a key that a command gets. So the signer uses a machine that is theirs alone.
- **Nobody can show that a key is gone.** A copy from before can sign again, on any relay. So a key that is thrown away means nothing to a reader. The kept key does: a reader records it from the publisher's page.
- **The cost of a kept key: it cannot be changed.** A thief of the key can announce made-up packs under a key that readers recorded. Nothing calls such an event back. Only the publisher's page can then say which key is new.
- **DECISIONS 313 calls a note under a throwaway key a test, and no more.** A pointer on an open relay is more: it is public, and it stays.

## The read-only host

The first lab publishes the two packs. Another lab can run the [same example](../examples/pack-host/README.md) with its own domain and operator.
The shared interface is an anonymous HEAD or GET at the digest path. The read-only stages for this choice are:

1. Build both packs and check their SHA-256 against REFERENCE.md. Keep the source files and build tools outside the served directory.
2. Rehearse on loopback, then on an isolated lab machine behind private TLS. Serve only the two digest paths. Check reads, restart, missing paths and refusal of writes.
   The operator checks the logs and retention at every layer. Check from outside that the closed trial is unreachable.
3. On the owner's word, enable the public HTTPS endpoint. An outside reader checks both packs using digests obtained apart from the host.
   The operator records the actual settings, versions and results, apart from the generic example.
   If any check fails, close the endpoint and investigate.

This path uses local file placement. It needs no upload key, account or relay.
A second operator can repeat it and verify the same offline comparison with the first host unreachable.
Mirroring the two packs is a test of availability. A new source and a publisher's signature are separate work.

## The stages

### Blossom uploads and relay pointers

For a trial of uploads or relay pointers, the author proposes this gate. Each stage starts on the owner's word at that time. Stage 3 needs his word a second time, before the first act that cannot be taken back. Stage 4 needs it before its file goes public, and a third time before the relay opens. The owner, or a person whom he names, does each act on the server. The stages are written with the keys of DECISIONS 371.

Without that word, an assistant does nothing on the server or on the lab's network. It does none of these for this plan:

- install a program, or run a command that listens on a network;
- open a port, change a firewall, or register or change a name;
- put the setup document into a repository;
- ask for a certificate;
- upload a file, sign, or make a key;
- announce the packs.

1. **Build the two packs.** This needs no server. A person fetches the survey's files first: at most 21 MB, and [COMPARE.md](COMPARE.md) says from where. Then `bean-pack-nhanes -out <new file> <the survey's files>`: six files for the first pack, and those six with two more for the second. REFERENCE.md names them. `bean compare -pack <file>` must print that bean has the pack on record. `shasum -a 256 <file>` must give the SHA-256 in REFERENCE.md.
2. **Choose the programs, and try them closed.** First the owner says how the server is kept apart from the lab's other machines. One file host, one relay, and what serves TLS before them. The programs listen only inside the lab's network. The server must have no public name, and no certificate from a public authority. TLS is tried with a certificate that the lab makes itself. A person tries from outside the lab, and nothing must answer. Each rule above is tried with files of random bytes, and no pack goes on the server yet. Each way in which a program takes a write is tried, and not only an upload and an event. The person who does the trial writes the setup down as it is made, in a new document, apart from this plan. It starts from the part below on what is known. It names each program, its version, and its settings. It stays out of every repository until stage 3. Then whoever holds the server removes the trial's files and events, and takes the trial's keys out of the settings. The trial's keys are not kept. The stage is done when each rule held, or the owner decided on one that did not, and the document is written.
3. **Open the file host.** The owner gave the word to host (above). In this order:
   1. When the program takes uploads by key, a person makes the upload key. Its public half goes into the settings on the server, and into no repository.
   2. The two packs go up while the server is still closed.
   3. Uploads are closed, and the public half leaves the settings. A person inside the lab tries an upload of random bytes with another key, and one with the upload key when there is one. The host must refuse each. Then the upload key is not kept.
   4. **The owner's word, a second time.** What follows is a publication. He reads the setup document first.
   5. The setup document goes into this repository. It holds no key, no publisher's name, and no address inside the lab.
   6. The server gets its name, its public certificate, and an open port for the file host. To get a certificate, a port can have to be open first. The relay stays closed: it answers nothing from outside.
   7. A person outside the lab fetches each pack, and compares its SHA-256 with REFERENCE.md. They try an upload of random bytes under a key of their own, and the host must refuse it. They try the relay, and nothing must answer.

   The first three acts can be undone: whoever holds the server removes the files. From the fifth on they are a publication, and cannot be taken back. A check that fails stops the stage. A port that is open closes first, and the owner decides what is next.
4. **One pointer for each pack: first as a file, then on the relay (DECISIONS 371).** In this order:
   1. A script of the publisher reads its own catalog, and writes one unsigned event for each pack that it announces. Each is a whole event of NIP-94, with `url`, `m`, `x`, `ox` and `size`, and the tag `t` with `bean-pack`. Its `content` is the pack's title, in ASCII. A reader sees at most 120 characters of it.
   2. The rehearsal runs the next three acts with its own key, and publishes nothing.
   3. The owner reads the words of each event before it is signed. The title is free text, and it stays public.
   4. `nak event --sec <the encrypted key>` signs the events, and prints them to a file. No relay is named yet.
   5. `bean-packs find -file <that file>` and `bean-packs fetch` run a reader's path against the hosts. The `choices` of that run holds only the key that the page will state. So an event of another key gets no entry: `nak` signs with a default key when it gets none. An event with no mark gets no entry, and is counted as of another form.
   6. **The owner's word, a second time.** The block for readers goes on the publisher's own page, with the key and each host, and no relay yet. The file of signed events goes on the pack host, beside the catalog, and the page links it. It gets there by the lab's own means, at an exact path that the host's settings name. From here the key and the pointers are public.
   7. The relay is tried on loopback, then closed in the lab. It must take events of kind 1063 from the key for pointers, and refuse each other key.
   8. **The owner's word, a third time.** The relay's port opens for reading, and `nak event <relay>` sends each signed event to it. Then the block on the page gains its `relay` line. A `relay` line for a relay that does not answer makes each reader's `find` fail.
   9. A person outside the lab runs `bean-packs find` and `fetch` against the relay and the hosts. They try to publish an event under a key of their own, and the relay must refuse it.

   The first five acts publish nothing. From the sixth on, a copy can be elsewhere: whoever holds the relay or the host removes only their own copy. A check that fails stops the stage. A port that is open closes first, and the owner decides what is next.

The author proposes that the relay uses the name and the certificate of the file host. Then stage 4 makes no new name.

A try from outside is one try from one network. It is a sample, and no proof.

The setup document names each setting that changes after the trial: where each key that may write goes, and the files that the host takes. It holds no key.

**What cannot be taken back, by stage.**

- **Stage 3:** the setup document in this repository is public for good. A name is public when it is set. A certificate from a public authority puts the name in public logs for good. A file that was fetched stays fetched.
- **Stage 4:** the key that the page states, the file of events, and each event on a relay. To delete an event is a request to each relay, and a copy can stay elsewhere.

**Not stages of this plan.**

- **A record of the publisher's bean identity that vouches for the key for pointers.** It waits for a design of its own (DECISIONS 338 (c), 371). So does the sealed copy of its recovery words, for which the owner named a second person (DECISIONS 318).
- **A second place for the digests.** A second person fetches the survey's files from their own connection, and sends receipts ([tools/receipts](../tools/receipts/README.md)). They build each pack, and state its SHA-256. That needs no server. Until then one hand holds the host, the relay and this repository.
- **A second host,** and who keeps a copy of the survey's files for the day that their host is gone. ROADMAP has both under "Later".

No stage needs a change to bean. The owner decided that the host comes first (DECISIONS 339). The proof of concept in ROADMAP, "Now", fetches a pack from the host, so it waits for stage 3. The read-only stages above also meet the pack-host need of the first run.

## The setup, as far as it is known

**Known, from the trial run on one machine.**

- **An upload:** `nak blossom --server <host> upload <file>`, with a key in `NOSTR_SECRET_KEY` for that one command. The host answers with a SHA-256, and the uploader compares it with their own.
- **A pointer:** one event of kind 1063. Its tags are `url`, `m` with `application/json`, `x` with the SHA-256, and `size`. The trial's reader refuses a pointer that has `url`, `x` or `size` twice.
- **With no key, `nak` signs with a default key of the machine.** Each command that signs gets its key in `NOSTR_SECRET_KEY`.

**Decided since, for a pointer (DECISIONS 371).** A pointer is a whole event of NIP-94, with the tag `t` and `bean-pack`, as stage 4 says. `bean-packs` reads only its key, its `x` tag, the mark and its `content`. An event with `x` twice names nothing. A host lists its pointers as a file of signed events, one on each line, and not as an event of kind 30063.

**Read in the settings of two public programs, and not tried.**

- **`nostr-rs-relay`** has a list of the keys that may publish, and a list of the kinds that it takes. So it may hold the relay's rule alone.
- **`blossom-server`** removes a file that none of its rules keeps. A setup with it needs a rule that keeps the two packs for good.

**Not known.**

- Which programs run, their versions, and whether each can hold the rules above.
- How the logs are held to a week, and to no network address. A candidate: a timer on the server does it, and no person.
- Limits of size and of rate, and who patches the server.
- Whether the host's setup is one declared file, with a check of free disk space before each deploy.

## What each party learns

- **The file host, and what serves TLS before it:** the network address and the time of each fetch, and which of the two packs.
- **The network of the lab:** the address and the time of each fetch. The size of an answer can show which pack.
- **The relay:** the network address of whoever asks, and what they ask for. One hand holds the relay and the file host, and can tie the two together.
- **Whoever answers for the name, and the reader's own network:** that a reader asked for the name. The reader's network also sees the size of the answer.
- **The public logs of certificates:** the name, for good.
- **Anyone:** where the server is, and from that a guess at the publisher.
- **A reader can show less.** They take the file from a person who has it, and check its SHA-256. Or they build the pack from the survey's files.

## What a reader may conclude

- The host served them, that one time, the bytes that they got. A host can serve other bytes to another reader.
- **The SHA-256 to hold a pack to is the one in REFERENCE.md.** The one in a pointer is the pointer's word. bean computes the SHA-256 of a pack, and says whether the pack is on record.
- **The key of a pointer says what the publisher's page says, and no more.** A reader records the key from that page. A pointer that verifies shows that the holder of that key named the digest. It ties the pack to no bean identity (H5).
- **Anyone can publish a pointer** to any file, under any key, on any relay. Nothing in a pointer tells such a one apart. `bean-packs` shows only the keys that a reader recorded. bean's list does the rest: a pack that is not on record compares only with `-accept-pack` or `-unknown-pack`.
- Not that a second person checked the digests. One hand holds the host, the relay and this repository (H4).

## The owner's to decide

DECISIONS 338 has his answers of 2026-11-19. Each line below says what is decided, what the author proposes, and what is open. A proposal is no decision.

- **The address.** Decided: a name under the publisher's own domain. Open: which name, how long it is held, and who renews it.
- **The relay.** Decided for him by the paragons (DECISIONS 371): the publisher's own, and `nostr-rs-relay` if the trial on loopback shows that it holds the rule. If not, the choice comes back to him.
- **The file host.** Proposed: a public program, so that a second publisher can get it. Open: which one.
- **Who acts.** Proposed: the owner, or a person whom he names, does each act on the server. An assistant writes the settings and the commands as files, and he reads them first. Open: who patches the server.
- **The person outside the lab,** who tries and fetches at stages 2, 3 and 4. Proposed: the peer of the first run, who states what they fetched as receipts.
- **The keys.** Decided for him by the paragons (DECISIONS 371): the upload key and the rehearsal's key are thrown away, and the key for pointers is kept. Whether it is made after the rehearsal, and when, is his.
- **A pack of made-up people on this host.** He said: maybe. Proposed: never on a public address. A test server that only the lab's network reaches does the same for a demonstration.
- **The order with the first run with a peer.** Decided: the host first (DECISIONS 339). The peer run needs only the file host (DECISIONS 341).
- **More packs.** He wants more packs that are worth a host. A search for sources is proposed as work of its own.
- Whether the relay uses the name of the file host. Proposed: yes.
- How the server is kept apart from the lab's other machines. The limits of size and of rate.
- Where the packs are announced. Decided for him by the paragons (DECISIONS 371): a file on the pack host, then his own relay. No relay of another operator for now. Open: how long the host stays up.
- A second host.
- **A package between two peers on this host.** Not in this plan. DECISIONS 341 says what it needs first.
- **What the setup document names.** Proposed: only what was run, as it was run. A public program that nobody tried is named as one that was read and not tried.

## Known weak points

- **The live lab setup still needs a trial** (H2).
- **One hand holds everything** until a second person states the digests.
- **What is published stays published.** A pack, a name, a stated key and a pointer cannot be called back. A stolen key cannot be called back either.
- **The key comes from a page under the same TLS as the bytes.** Whoever holds that name can change the key, the pointers and the page together. A reader who recorded the key before finds no announcement of that key for a digest that a changed page adds, and can stop. A new reader cannot.
- **A server in a lab has no promise of being up.** When it is down, each pointer leads nowhere. The packs can still be built from the survey's files.
- **A name can pass to a stranger.** It lapses, or another takes it, or whoever answers for it turns. Each pointer keeps its `url` for good. The stranger sees each fetch, can get a certificate, and can serve other bytes. A reader who compares the SHA-256 with REFERENCE.md can tell whether the bytes are the ones that this repository names.
- **The survey's files are on the survey's own host.** Nobody here keeps a copy for the day that it is gone (ROADMAP, "Later").
- **A host on a network can be attacked.** It serves two files. Closed uploads and a closed relay keep its surface small. The setup document names its programs and versions, and an attacker reads that too.
- **Whoever holds the server can open uploads again.** Closed is a setting, and no proof.
- **The rules of the logs are a word.** Nobody outside can check them. They name the logs of the file host, of the relay, and of what serves TLS. What the lab's own network keeps is not said here.
