# Trial 1 of the delivery client, on one machine

```
make delivery
```

One sealed package goes from one sender to one reader. The package goes to a blob host, and one encrypted notice of it goes to a relay. [DECISIONS 364](../../docs/DECISIONS.md) records the trial as it was cut, and what it showed.

The client is two functions of `run.sh`: `send` and `receive`. They are shell around `nak` and `curl`. They handle sealed bytes and public text only. They never run bean, and never see a key of a log or a key file of an address. bean is not on their `PATH`.

The script also plays the two people. They are made up, and so are their readings. Each person runs bean with `-dir` in a scratch folder. They pass `-yes`, `-address-words` and `-plain` to bean, as a person at a terminal answers. **Do not copy those flags into real use.**

It is not in CI, and nothing in bean depends on it. bean does not diagnose. Nothing here says whether a value is healthy.

For two people with no host, the exchange by hand of [FIRST-RUN.md](../../docs/FIRST-RUN.md) stays the way.

## What it needs

- Go, `curl` and Python 3. Python checks the JSON from the relay, as in `examples/pool`, and plays a second test host. It needs no package.
- `nak`, a command-line tool for Nostr, from `github.com/fiatjaf/nak`. You install it yourself. The author ran version 0.22.3, and the script prints the version that it runs.

The ports are 10548, 10549 and 10550. Set `DELIVERY_PORT` for another first port.

## What it runs on your machine, and what stays

- It builds bean from this checkout into a scratch folder, with no fetch. So it runs on a build that is not released.
- It starts `nak serve --blossom --auth` on 127.0.0.1: a test relay and blob host that ask for AUTH. A second test host on the next port serves bytes that the script puts there. Nothing listens on the third port.
- It stops both servers and removes the scratch folder at its end, also after Ctrl-C.
- It refuses every address that is not one of its own three. It uses no proxy, whatever your environment says.

## The parts

- **A delivery key.** Each person has one Nostr key for delivery, used for nothing else. It is never their social Nostr key, and never a key of a log. In this trial each is a plain file of the scratch folder.
- **A pinned contact.** The sender pins the reader's delivery key. The reader pins the sender's delivery key, the sender's eight identity words, and one blob host. Each is an argument. There is no contact file.
- **The notice.** A rumor of kind 29945, this project's own kind, inside a NIP-59 seal and wrap. Its content is JSON with exactly four members: `{"v":0,"sha256":"…","size":…,"share":"sha256:…"}`. It holds no link, no identity id, no address and no name. It is a trial format, and it promises nothing.
- **No link.** The reader fetches by the hash, from the one host that they accepted for that sender. So a notice cannot make the reader's machine call an address.
- **An upload key.** `send` makes a key for each upload. It keeps that key in its folder, beside the hash, the host and the time that the notice expires. With it, the sender can take the package back.

## How the wrap is built

`nak gift wrap` has no flag for an `expiration`. So `send` builds the three layers itself, with `nak event` and `nak encrypt`:

1. The rumor: `nak event --no-sign` of kind 29945, with the sender's delivery key as its author.
2. The seal: kind 13, its content the rumor encrypted to the reader by NIP-44, signed by the sender's delivery key.
3. The wrap: kind 1059, its content the seal encrypted to the reader, signed by a key made for that one wrap. It has a `p` tag with the reader's delivery key.

The seal and the wrap carry the same `expiration`, one hour after the send: a default of this trial, no rule of a format. The seal and the wrap each have their own time, up to two days in the past. NIP-59 says that a seal has no tags, but its own text and NIP-17 add an `expiration` to the seal. An expiration in the seal bounds the time in which a copied seal can be wrapped again.

## send, receive and take_back

`send <my folder> <relay> <host> <reader's delivery key> <file> <share id>`:

1. It computes the SHA-256 and the size of the file.
2. It writes the upload key on record, then uploads with that key.
3. It reads the file back by its hash, and compares. If the bytes differ, it takes the upload back and sends no notice.
4. It builds the notice and the wrap, and publishes the wrap.
5. If the relay does not take it, it takes the upload back, and says what each host answered.

`receive <my folder> <relay> <host> <sender's delivery key> <sender's eight identity words> <out folder>`:

1. It does AUTH as the delivery key, and asks for kind 1059 tagged to it.
2. For each wrap: kind 1059, a good signature, exactly a `p` tag that is its own key and an `expiration` that has not passed. A wrap seen before is skipped.
3. The seal: kind 13, a good signature, and only the same `expiration` tag.
4. The rumor: the project's kind, no tags, and the seal's key as its author. That key must be the pinned sender.
5. The notice is hostile input. It must be at most 512 printable ASCII characters, with exactly the four members, each in its form. A member twice, a float or NaN is refused. The size is at most 64 MiB.
6. It fetches by the hash from the pinned host, and reads no more than the stated size plus one byte. The bytes must have the size and the SHA-256 of the notice.
7. It writes a new file, `<hash>.bean`, over no file. It deletes nothing, on the relay or on the host.
8. It prints the `bean check-bundle` command. The person runs it.

At its end it says how many notices it refused, by class. It shows nothing of their content.

`take_back <my folder> <hash> [host [key]]` deletes a package with the key of each upload of it on record. Only an answer of 404 counts as gone: `nak blossom delete` exits 0 also when it deleted nothing.

## The cases

Each case prints a line that starts `held:`, or the script stops with `FAILED`.

| Case | What happens |
|---|---|
| 1 | The whole path: `bean check-bundle -signer -share` says `bundle ok`, with the line for the signer and the line for the share. The wrap on the relay shows no hash, share id, sender key, host, address or identity words. A third key file does not open the package. |
| 2 | `receive` runs again, and skips the notice that it saw. |
| 3 | The same package comes again. `receive` writes over no file. |
| 4 | A package with another share id than its own: bean says `bundle REFUSED`. |
| 5 | A host serves changed bytes, fewer bytes and more bytes: `receive` refuses each before bean runs. A host serves other bytes back to the sender: `send` sends no notice, and takes back that upload only. |
| 6 | A forged notice: a stranger signs the seal, and the rumor claims the sender's key. Refused. |
| 7 | A notice from a key that is not the pinned sender. Refused, and nothing of it is shown. |
| 8 | Hostile notices from the sender's own key: a bad hash, a huge size, an extra member, a control character, a member twice. One more has expired. Each is refused, nothing is fetched, and nothing of them is printed. |
| 9 | A host and a relay that are not there, for `send` and for `receive`. Each says so. A `send` whose relay fails takes the package back. |
| 10 | The sender takes a package back. `receive` then says that the blob is gone. |

Two checks of `receive` have no case. A wrap whose `p` tag is another key gets through only from a relay that ignores the filter, and the test relay does not. A wrap whose signature fails does not reach the script: `nak req` drops it first.

## The probes

At its end the script asks three things of the relay and the host. They check the server, not the client, and the run passes whatever they show.

- Does the relay give the reader's notice to a third key that asks for it?
- Does `/list` name a key's blobs to anyone?
- Does the host let a key that did not upload a blob delete it?

The test server of `nak` 0.22.3 answers yes to each. So this trial shows the client's side only. It shows nothing of how a real relay or host keeps its rules.

## The mode for a real host

```
examples/delivery/run.sh -real-host -relay wss://<relay> -host https://<blob host>
```

It runs case 1 and the probes with made-up data, against a relay and a blob host that you name. It takes only `wss://` and `https://`. It talks to those two and to no other address. No name of a host goes into this repository.

Before it starts, it prints what it leaves, and waits for Enter at a terminal:

- On the host: one sealed package of made-up readings, about 4 KB, and one probe blob of random bytes. It deletes both at its end, also after a stop, and says what the host answered.
- On the relay: one notice to a made-up delivery key. It stays until it expires, an hour later, or until the relay deletes it.
- In the logs of both: times, sizes and this machine's network address.

Some hosts take no upload from a key that they have never seen. Some relays refuse a wrap from one. Either stops the run with a clear line, and that is a fact about the host. What a real host must do is the owner's decision ([DECISIONS 364](../../docs/DECISIONS.md)).

## What each party learns

- **The relay:** the reader's delivery key, from the `p` tag. The time, the size, a key made for one wrap, and the network address of each end. With AUTH, it ties the reader's network address to the delivery key.
- **The blob host:** a hash, a size, the times of the upload and the fetch, a key made for one upload, and two network addresses. Nothing that names a person.
- **One operator of both:** who shares with whom, by time and network address.
- **Anyone else:** from the host, sealed bytes to whoever knows the hash. From the relay, nothing, if it serves a wrap only to its reader. The test relay does not.
- **The reader:** all that the package holds, as with any share. The sender's delivery key, from the seal.
- **The sender:** nothing about whether the reader fetched.
- **A thief of the reader's delivery key:** each notice, each sender's delivery key, and the sealed bytes. Not the content today: that needs the reader's key file.

## What it leaves out

- A receipt to the sender, and a delete after the fetch. The reader's client deletes nothing.
- A list of share ids seen before, so that an old genuine package sent again is known.
- The envelope of a delivery key, and what binds a delivery key to a person.
- Contact files, more than one relay or host, retries and a client that stays running.
- The rules for an assistant. From trial 2, the person runs `send` and `receive`, since `send` releases bytes and both use the delivery key.
- More than 1000 notices in one run: `receive` asks the relay for at most that many.
- Any change to bean.
