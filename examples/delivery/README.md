# Trial 1 of the delivery client, on one machine

```
make delivery
```

One sealed package goes from one sender to one reader. The package goes to a blob host, and one encrypted notice of it goes to a relay. [DECISIONS 364](../../docs/DECISIONS.md) records the trial as it was cut, and what it showed.

The client is two functions of `run.sh`: `send` and `receive`. They are shell around `nak` and `curl`. They handle sealed bytes and public text only. They never run bean, and never see a key of a log or a key file of an address.

The script also plays the two people. They are made up, and so are their readings. Each person runs bean with `-dir` in a scratch folder. They pass `-yes`, `-address-words` and `-plain` to bean, as a person at a terminal answers. **Do not copy those flags into real use.**

It is not in CI, and nothing in bean depends on it. bean does not diagnose. Nothing here says whether a value is healthy.

For two people with no host, the exchange by hand of [FIRST-RUN.md](../../docs/FIRST-RUN.md) stays the way. Do not send a real package with this trial. For that, use [`bean-deliver`](https://github.com/Conscious-Repository/bean-courier/tree/main/cmd/bean-deliver).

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
- **An upload key.** `send` makes a key for each upload. It keeps that key in its folder, beside the hash and the host. With it, the sender can take the package back.

## How the wrap is built

`nak gift wrap` has no flag for an `expiration`. So `send` builds the three layers itself, with `nak event` and `nak encrypt`:

1. The rumor: `nak event --no-sign` of kind 29945, with the sender's delivery key as its author.
2. The seal: kind 13, its content the rumor encrypted to the reader by NIP-44, signed by the sender's delivery key.
3. The wrap: kind 1059, its content the seal encrypted to the reader, signed by a key made for that one wrap. It has a `p` tag with the reader's delivery key.

The seal and the wrap carry the same `expiration`, one to two hours after the send. That is a default of this trial, no rule of a format. It is in clear text on the wrap. So it is rounded up to a whole hour, and gives only the hour of the send. The seal and the wrap each have their own time, up to two days in the past. NIP-59 says that a seal has no tags, but its own text and NIP-17 add an `expiration` to the seal. An expiration in the seal bounds the time in which a copied seal can be wrapped again.

## send, receive and take_back

`send <my folder> <relay> <host> <reader's delivery key> <file> <share id>`:

1. It refuses a file that is not an age file sealed to an address. Plain text is refused, and so are a key file with a passphrase and a package sealed with words. It cannot tell one package sealed to an address from another. It computes the SHA-256 and the size.
2. It writes the upload key on record, then uploads with that key.
3. It reads the file back by its hash, and compares. If the bytes differ, it takes the upload back and sends no notice.
4. It builds the notice and the wrap, and publishes the wrap.
5. If the relay does not take it, it takes the upload back, and says what the host answered.
6. It prints a command that takes the package back, with the keys on record. The command shows no key. A send that fails half way prints such a command too.

`receive <my folder> <relay> <host> <sender's delivery key> <sender's eight identity words> <out folder>`:

1. It does AUTH as the delivery key, and asks for kind 1059 tagged to it.
2. For each wrap: kind 1059, a good signature, exactly a `p` tag that is its own key and an `expiration` that has not passed. A wrap seen before is skipped.
3. The seal: kind 13, a good signature, and only the same `expiration` tag.
4. The rumor: the project's kind, and the seal's key as its author. Its tags are not read. That key must be the pinned sender.
5. The notice is hostile input. It must be at most 512 printable ASCII characters, with exactly the four members, each in its form. A member twice is refused. A number must be whole: a float, NaN or a bool is refused. The size is at most 64 MiB.
6. It fetches by the hash from the pinned host, and reads no more than the stated size plus one byte. The bytes must have the SHA-256 of the notice.
7. It writes a new file, `<hash>.bean`, over no file. A write that fails says so, and is no file that is there already. It deletes nothing, on the relay or on the host.
8. It prints the `bean check-bundle` command, and the person runs it. The command asks for the share id that the sender told them by another way. It shows the first 12 digits of the notice's share id apart, as bean shows the start of an id. That id shows only that the sender's delivery key named it.

A wrap goes on the list of wraps seen, in the reader's folder, only at an end that a later run should not change. That is a refusal for what the notice is, a file that is there already, or a package written. A fetch or a write that fails leaves it off. So do an expiry by this machine's clock, a key that is not the pinned sender, and a stop half way. The next run then tries that notice again. So a host that was down, or served the wrong bytes once, cannot use up a notice. The list grows, and nothing prunes it.

The out folder's name may hold only letters, digits and `. _ / + @ -`, and may not start with `-`. So the printed command is safe to copy.

At its end it says how many notices it refused, by class. It shows nothing of their content.

`take_back` is the script's own way to delete a package with the keys on record. Only an answer of 404 counts as gone: `nak blossom delete` exits 0 also when it deleted nothing. After a failed send, `send` deletes with that one upload's key. An earlier upload of the same file stays.

## The cases

Each case prints a line that starts `held:`, or the script stops with `FAILED`.

| Case | What happens |
|---|---|
| 1 | The whole path: `bean check-bundle -signer -share` says `bundle ok`, with the line for the signer and the line for the share. The wrap on the relay shows no hash, share id, sender key, host, address or identity words. A third key file does not open the package. |
| 2 | `receive` runs again, and skips the notice that it saw. |
| 3 | The same package comes again. `receive` writes over no file. |
| 4 | A package with another share id than its own: bean says `bundle REFUSED`. |
| 5 | A host serves changed bytes, fewer bytes and more bytes: `receive` refuses each before bean runs. The next `receive`, from a host that serves the right bytes, writes the package once. A host serves other bytes back to the sender: `send` sends no notice, and takes back that upload only. |
| 6 | A forged notice: a stranger signs the seal, and the rumor claims the sender's key. Refused. |
| 7 | A notice from a key that is not the pinned sender. Refused, and nothing of it is shown. The notice is not used up: once that key is pinned, as after a typo is put right, `receive` takes it. |
| 8 | Hostile notices from the sender's own key: a bad hash, a huge size, an extra member, control characters, a member twice, floats and bools. A seal has a changed signature, and one has another expiration than its wrap. One more has expired, and the next run counts it again. One does not open with the reader's key. Each is refused, nothing is fetched, and nothing of them is printed. |
| 9 | A host and a relay that are not there, for `send` and for `receive`. Each says so. A `send` whose relay fails takes the package back. The next `receive` tries the notice again, and gets the package. |
| 10 | The sender takes a package back, with the command that `send` printed. `receive` then says that the blob is gone. |
| 11 | `send` refuses the made-up readings as plain text, an age file with a passphrase, and a symbolic link. |
| 12 | A host's error with control characters prints as printable text only. `receive` refuses an out folder whose name is not safe to copy, or starts with `-`. The mode for a real host does not run with no terminal. |
| 13 | A stand-in for the relay hands over a wrap with a changed signature, and a wrap for another key. A host serves more bytes than the notice states, under their own hash. `send` and `receive` get an address that is none of the script's own. Each is refused. |
| 14 | The reader's out folder cannot be written. `receive` says so, and the next run writes the package. |

Some things have no case. The cap of 512 characters on a notice, the check of a wrap's kind, and the exact tags of a wrap are not tested. Nor are the branches of the mode for a real host, apart from the need for a terminal. The flags that make `curl` use no proxy and follow no redirect are not tested. Nor is a relay that refuses a notice, rather than one that is not there. A file system where a hard link fails, such as exFAT, makes each write fail. A `nak` command has no time limit, so a host that never answers holds the run until Ctrl-C. A stop by TERM waits for the `nak` command that runs.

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

It runs case 1 and the probes with made-up data, against a relay and a blob host that you name. It takes only `wss://` and `https://`. It runs only at a terminal, and goes on only at Enter on an empty line. So you read what it leaves before it starts. It uses no proxy, whatever your environment says, so both hosts see this machine's own network address. It sends to those two and to no other address. `curl` follows no redirect. Nor does `nak blossom` on an upload or a delete: the author tried a 307. It takes any name or address that you give, also a private one. No name of a host goes into this repository.

Before it starts, it prints what it leaves, and waits for Enter at a terminal:

- On the host: one sealed package of made-up readings, about 4 KB, and one probe blob of random bytes. The host keeps each until it is deleted. The script deletes both at its end, also after Ctrl-C, and says what the host answered. It also asks `/list` for a made-up key, and asks a second made-up key to delete.
- On the relay: one notice to a made-up delivery key. It stays until it expires, one to two hours later, or until the relay deletes it. Three made-up keys do AUTH: the reader's and a third key ask for it, and the wrap's key publishes it.
- In the logs of both: times, sizes, the made-up keys and this machine's network address.

- On this machine, only when the host keeps a blob that the script asked it to delete: a file with the keys of those uploads.

When the host keeps a package that the script asked it to delete, the script keeps the keys of the uploads. It copies them to a file outside its scratch folder, prints that file's name and a command that deletes the package, and exits 1.

Some hosts take no upload from a key that they have never seen. Some relays refuse a wrap from one. Either stops the run with a clear line, and that is a fact about the host. What a real host must do is set in [DECISIONS 365](../../docs/DECISIONS.md). The probes check two parts of it.

## What each party learns

- **The relay:** the reader's delivery key, from the `p` tag. The time, the hour of the expiration, the size, a key made for one wrap, and the network address of each end. With AUTH, it ties the reader's network address to the delivery key.
- **The blob host:** a hash, a size, the times of the upload and the fetch, a key made for one upload, and two network addresses. Nothing that names a person.
- **One operator of both:** who shares with whom, by time and network address.
- **Anyone else:** from the host, sealed bytes to whoever knows the hash. From the relay, nothing, if it serves a wrap only to its reader. The test relay does not.
- **The reader:** all that the package holds, as with any share. The sender's delivery key, from the seal.
- **The sender:** nothing about whether the reader fetched.
- **A thief of the reader's delivery key:** each notice, each sender's delivery key, and the sealed bytes. Not the content today: that needs the reader's key file.
- **A thief of the sender's delivery key:** can send an older genuine package of that sender, with its own share id in the notice. bean then says `bundle ok`. Only a share id that came by another way, or trial 2's list of share ids seen, tells it apart. They can also wrap a seal of theirs again, until the expiration that they put in it.
- **A relay or a host that turned:** can drop a notice or a package, and neither person learns of it.

## What it leaves out

- A receipt to the sender, and a delete after the fetch. The reader's client deletes nothing.
- A list of share ids seen before, so that an old genuine package sent again is known.
- The envelope of a delivery key, and what binds a delivery key to a person.
- Contact files, more than one relay or host, a sender that sends again, and a client that stays running. Two runs of `receive` at once, in one folder, share their files: do not run two.
- The rules for an assistant. From trial 2, the person runs `send` and `receive`, since `send` releases bytes and both use the delivery key.
- A flood of notices, which is trial 2's work with the catch-up after an outage. `receive` asks for at most 1000, and many relays give at most 500. A flood of junk wraps can hide a genuine notice, and the reader is not told. Each wrap costs `receive` about a quarter of a second.
- An upper bound on a notice's expiration, and a rumor that carries an `id`, as some NIP-59 clients send. That rumor is refused as not well formed. So is every notice from a relay that adds a member to an event.
- Any change to bean.
