# Start with your own AI assistant

For a person whose assistant runs most commands. Part one needs nobody else and no server. Stop there if that is all you want. Parts two and three share with one person.

**You need** a Mac or Linux, a terminal that no assistant reads, and pen and paper. Use made-up readings until each part works.

**bean is not a diagnosing tool.** It shows where a number lies in public data. It does not say whether that is healthy.

## Give this to your assistant

> Help me start with bean by docs/JOIN.md in github.com/Conscious-Repository/bean. First read docs/ONBOARDING.md, and keep its nine rules for the whole session. Before part three, read `bean-deliver help`, and keep its rules too. Do the steps marked **Assistant**. For a step marked **You**, show me the command, say in one line what it does, and wait. I run it in a terminal that you cannot read. Never ask for my 24 words, a passphrase, a write line or a key file.

## Part one: alone

| | Who | What |
|---|---|---|
| 1 | Assistant | Install Go and bean: `go install github.com/Conscious-Repository/bean/cmd/...@latest`. Check `bean version`. |
| 2 | You | Choose a folder and make your log ([step 2 of ONBOARDING](ONBOARDING.md#2-create-your-log)). Write the 24 words and the identity id on paper. |
| 3 | You | `bean add weight 70 -unit kg -note "made up"`, then `bean ls` and `bean verify`. |
| 4 | You | Import a lab report ([step 4](ONBOARDING.md#4-import-a-lab-report)). Check each value before you save. |
| 5 | You | Compare with public data ([step 5](ONBOARDING.md#5-compare-with-public-data)). The data comes to you. Your reading goes nowhere. |
| 6 | You | Make a backup, and check it ([step 8](ONBOARDING.md#8-back-up)). |

## Part two: share a sealed file

This needs one other person who runs bean, and one voice call. It needs no server.

Follow [FIRST-RUN.md](FIRST-RUN.md). You send the sealed file by any app that you two already use. A person who opened a package keeps a copy for good.

## Part three: deliver through a relay and a store

Do part two first: this part uses its addresses and its call. A relay carries a sealed notice. A store holds the sealed file for some days. Each of you chooses your own, and can change it later. No list of them is built in. The person who told you about bean may name some.

**Choose three things.**

- **An inbox:** a Nostr relay that takes kind 1059, and asks each reader to sign in.
- **A store:** a Blossom server that lets you upload. It must take files of any type, and many do not. Some operators give a write line first. Your reader needs none.
- **A card relay:** any public relay that both of you ask for cards.

**What becomes public.** A card says that your delivery key uses bean, a tool for health records, and names your address and inbox. It holds no name. It is public for good. Do not want that? Stay with part two.

**What operators see.** Your network address, times, sizes, and the reader's delivery key. They cannot open a package. Read each operator's statement first.

| | Who | What |
|---|---|---|
| 1 | Assistant | `go install github.com/Conscious-Repository/bean-courier/cmd/bean-deliver@latest`. Check that `bean-deliver help` names `-inbox`. |
| 2 | You | `bean-deliver init`. Then write your card relay alone on one line in `~/.bean-deliver/card-relays`. |
| 3 | Assistant | `bean-deliver me -address <your address> -out me.contact`. You send that file to the other person. |
| 4 | You | In the call, compare identity words, address words and the first 16 digits of the delivery key. |
| 5 | You | `bean-deliver contact add <name> <their file>`. |
| 6 | You | `bean-deliver card publish -address <your address> -inbox wss://<your inbox>` |
| 7 | Assistant | `bean-deliver card find`, when you ask. It must show the other person's inbox. |
| 8 | You | `bean-deliver send -inbox wss://<their inbox> -store https://<your store> <name> <file> <share id>`. With a write line, add `-write` after `send`. |
| 9 | You | `bean-deliver receive -inbox wss://<your inbox> -store https://<their store> -out <folder>` |
| 10 | You | Run the line that `receive` prints for your file. Treat it as untrusted until `bundle ok`. |

Tell the other person the share id and your store by another way, such as the call. For a reply, change places.

## When something stops

When a store refuses an upload, nothing was sent. Choose another store.

Give the assistant the error line, not your values. A refusal is often the program doing its job. Do not add a flag to get past it.

When an inbox or a store is full or gone, you lose no record. Your file is still with you. Choose another, publish a new card, and send again.

Report a fault as an issue on GitHub, with the versions and the error line. Never put a reading, a key, a package or a write line in an issue. For a security fault, use the private way in [SECURITY.md](../SECURITY.md#report-a-problem).
