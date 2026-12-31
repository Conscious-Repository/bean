# Join with your own AI assistant

One page for a person who was invited, and whose assistant runs most commands. The end is one made-up reading shared with one person, and one signed reply. Use made-up readings until that works.

**What you need.** A Mac or Linux, a terminal that no assistant reads, pen and paper, and one person to do this with. The person who invited you gives you a courier address, privately. Treat it like a password.

**What the courier's operator can see.** Your network address, when you connect, your delivery key, and the size of each package. The operator cannot open a package. Read the operator's public statement first.

## Give this to your assistant

> Help me join bean with docs/JOIN.md. First read docs/ONBOARDING.md, and keep its nine rules for the whole session. Then read `bean-deliver help`, and keep its rules too. Do the steps marked **Assistant**. For a step marked **You**, show me the command, say in one line what it does, and wait. I run it in a terminal that you cannot read. Never ask for my 24 words, a passphrase, the courier address or a key file.

## Steps

| | Who | What |
|---|---|---|
| 1 | Assistant | Install Go, then both programs (below). Check `bean version` and `bean-deliver help`. |
| 2 | You | `bean init -nostr new`. Write the 24 words and the identity id on paper. |
| 3 | You | `bean add weight 70 -unit kg -note "made up"`. Then `bean ls`. |
| 4 | You | `mkdir -p ~/keys && chmod 700 ~/keys`, then `bean address -out ~/keys/bean.key`. Keep the address and its eight words. |
| 5 | You | `bean-deliver init`, then `bean-deliver host`. Paste the courier address at the hidden prompt. |
| 6 | Assistant | `bean-deliver me -address <your address> -out me.contact`. You send that file to the other person. |
| 7 | You | One voice call. Read out your eight identity words (`bean whoami`), your eight address words and the first 16 digits of your delivery key. |
| 8 | You | `bean-deliver contact add <name> <their file>`. Type the words that you heard. |
| 9 | You | Share, receive, reply and accept, as in [FIRST-RUN.md](FIRST-RUN.md#or-send-through-a-courier-bean-deliver). |

Step 1 is these two lines:

```
go install github.com/Conscious-Repository/bean/cmd/...@latest
go install github.com/Conscious-Repository/bean-courier/cmd/bean-deliver@latest
```

Steps 2 to 5 happen once. For each new person, repeat 6 to 8.

## When something stops

Give the assistant the error line, not your values. A refusal is often the program doing its job. Do not add a flag to get past it.

Report a fault as an issue on GitHub, with the versions and the error line. Never put a reading, a key, a package or the courier address in an issue. For a security fault, use the private way in [SECURITY.md](../SECURITY.md#report-a-problem).

## Before real readings

- The exchange above worked in both directions.
- Both reader key files have a passphrase.
- You have a backup that `bean verify` accepts ([ONBOARDING.md](ONBOARDING.md#8-back-up)).
- You know that a person who opened a package keeps a copy for good.
