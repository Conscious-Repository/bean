# External reference packs

`bean` never fetches packs over the network and does not privilege any single publisher. Any organization, lab, or future peer pool can serve public reference packs as plain static files.

Release 0.8.4 and later read `pack/2`, `pack/3` and `pack/4`. Release 0.8.3 reads `pack/0` and `pack/1` ([UPGRADING.md](../UPGRADING.md)). `-accept-pack` needs release 0.8.7 or later.

## How external pack catalogs work

A static pack host publishes content-addressed files over HTTPS:

- `GET /catalog.json` lists available packs, their SHA-256 digests, measures, units, review pages, and rebuild recipes.
- `GET /<sha256>` serves the exact pack bytes under its SHA-256 digest.
- No account, API key, or JavaScript is required. Any static web server works (see [examples/pack-host](../examples/pack-host/README.md)).

Discovery gives you candidates only. Always verify downloaded bytes locally against a digest you chose, or rebuild the pack from primary source files.

### Quickstart: compare a full lab report against a pack set

To replay every lab reading in your log against a pinned multi-pack set at once, use `bean coverage`. Download and verify the pinned files into a local folder first, then inspect them with `-list` (needs no log):

```sh
python3 -I examples/coverage/fetch.py examples/coverage/stele.sources.json ~/bean-packs --origin https://stele.aion.bio
bean coverage -sources examples/coverage/stele.sources.json -assets ~/bean-packs -list
```

Then run the offline replay against your log at your own terminal, naming your cohort:

```sh
bean coverage -sources examples/coverage/stele.sources.json -assets ~/bean-packs -cohort male-30-39
```

Add `-report <pdf sha256>` to replay one report, or `-json` for machine-readable output. See [examples/coverage/README.md](../examples/coverage/README.md) to copy and edit your own selection file.

### Single pack: inspect, save, or share a comparison

Use `bean compare -pack` to inspect one pack file, or to save signed `comparison.percentile` claims (`-save`) that a peer can verify with `bean check-bundle -pack`:

```sh
curl -fsS "<origin>/<sha256>" -o pack.json
printf '%s  pack.json\n' "<sha256>" | shasum -a 256 -c -
bean compare -pack pack.json
bean compare -pack pack.json -accept-pack "<sha256>" -cohort <cohort> -type 'lab.*'
```

The person runs the last line, at their own terminal. They pass the SHA-256 that the publisher states on its own page, and not the one that `bean` prints.

When future peer pools publish packs, they use the same static layout and SHA-256 verification model.

## Find and fetch with bean-packs

`bean-packs` is a separate program in [bean-courier](https://github.com/Conscious-Repository/bean-courier/blob/main/cmd/bean-packs/README.md). It finds a publisher's signed announcements of packs on Nostr relays. It fetches a pack by its SHA-256 from hosts that you chose. It holds no key, signs nothing, never runs `bean` and reads no log. `bean` itself stays offline (DECISIONS 369, 371).

**A live example, 2026-12-15.** Aion Biosciences published [13 signed Stele announcements](https://stele.aion.bio/stele-2026-12-15.jsonl) and its [publisher key](https://stele.aion.bio/#publisher). Its read-only Nostr relay is `wss://stele.aion.bio/nostr`. The file host is `https://stele.aion.bio`. You can use the relay, file or host separately. Neither program has a default publisher.

To [start with one relay](#start-with-one-relay), the only line you need for this example is `relay wss://stele.aion.bio/nostr`. Check the full key with the publisher through another channel before you choose it. A page and a relay run by one operator give you one source.

`find` needs a `publisher` line and either a `relay` line or `-file`. For example, save the signed file and use `bean-packs -dir <folder> find -file stele-2026-12-15.jsonl` offline. `fetch` needs a `host` line. A URL in a signed event never chooses that host for you.

An announcement is a Nostr event of kind 1063, signed by a key that the publisher keeps. It has one `x` tag with the pack's SHA-256, and the tag `t` with `bean-pack`. `find` shows the digest, the key, and the event's text as the key's own title.

`bean-packs help` has the form of the file and the rules for an assistant. The steps in bold are yours, at your own terminal.

1. **Write the file `choices` with an editor,** in a folder that you make: `mkdir -m 700 ~/.bean-packs`. Use `publisher <full-key> <your-name-for-it>` after checking the key. Choose a relay or a local file for `find`. Add `host <address>` separately for `fetch`.
2. **Run `bean-packs list`,** and check each key whole against the publisher's page.
3. Ask your assistant to run `bean-packs find`, and point at an entry. Then ask it to run `bean-packs fetch <sha256>` with that digest. `fetch` prints a line for `bean`, `bean compare -pack '<file>'`, with the path of the file. When you ask, the assistant may run it: it shows the pack's cohorts and types, and reads no log.
4. **Compare the digest with the SHA-256 on the publisher's own page.** When they differ, or the page does not list it, stop and ask the publisher. Never copy a digest from `find`: a stolen key makes the same entry, and a relay can show one that its publisher withdrew.
5. **Run the comparison,** with the SHA-256 from the page and a cohort that you pick from the pack's menu: `bean compare -pack <file> -accept-pack <sha256> -cohort <cohort> -type 'lab.*'`. The `sha256` that `bean` prints is the file's own, and not a value to pass.

When you ask, an assistant may install the tool with `go install github.com/Conscious-Repository/bean-courier/cmd/bean-packs@v0.1.1`. Rules 6 and 7 of [ONBOARDING.md](ONBOARDING.md) say what it never does.

A signature that verifies says which file a key names. It does not say that a pack's numbers are true. The page and the announcement are one publisher's word, by two ways. The key, the hosts and the digests all come from one page: a new reader cannot tell a page that another changed. A relay or a host can leave an announcement out. `find` shows no date, and still shows an announcement that its publisher withdrew. Only the page says what is current. With `find` over the network, each relay learns every key you recorded. A host learns each digest you ask it for. The tool's README says more.

**Two folders with near names.** `~/bean-packs` in the quickstart above is a folder for `fetch.py`. `~/.bean-packs` is the folder of `bean-packs`, with `choices` and `packs/`. `bean coverage -assets ~/.bean-packs/packs` reads its packs. `fetch.py` stays: it also fetches the guide for assays, which `bean-packs` does not.

**For a publisher.** The tool's README has the form of an announcement, and of the block for readers on your own page. A published event cannot be called back, and neither can a key that a page stated.

### Start with one relay

The development reader adds `browse` and `find -keep`. The install at `v0.1.1` above lacks both. Build from the [reader checkout](https://github.com/Conscious-Repository/bean-courier/tree/main/cmd/bean-packs#install) with these changes. Check that `bean-packs help` lists both commands.

Use a public Nostr relay that serves kind 1063 without authentication. The reader prints the whole address. Keep private delivery addresses out of this file.

1. **Choose a relay.** Make a separate folder for a trial. In it, write a file named `choices` with one line, `relay wss://<your relay>`.
2. **Check the file** with `bean-packs -dir <folder> list`. Then run `bean-packs -dir <folder> browse`. No publisher key, pack host, account or personal log is needed by the tool.
3. **Check the full key independently** before you record it. A copied title can look just like the original. Choose which folder will hold that publisher.

The earlier examples of `find` and `fetch` use the default folder. With any other folder, repeat `-dir <folder>` before each command, including `list`, `find` and `fetch`.

`browse` asks each listed relay for public pack announcements. A relay learns your network address and the request. The request carries no readings, publisher keys or pack digests. Keep a trial relay out of your usual file unless you want it to receive later `find` requests.

Each result names a signing key, a claimed file hash, the event ID and the relays that supplied it. A relay can omit or replay a signed claim. Several relays can repeat one claim. The tool downloads no pack and changes no choice when you browse.

## Keep the announcement with a comparison

A digest identifies a file. Two publishers can name that file, and one publisher can announce it twice. To keep a specific claim, save the signed event and link it to an exact saved comparison. This is optional. It leaves the comparison and its calculation unchanged.

**Before signing**, check what you will disclose. A link holds the full event, including all its text and tags. Its `about` reference points to the comparison. Sharing the link brings the comparison if shareable. This can reveal the measure, cohort, percentile and reading ID even without the reading. Selecting both can bring the underlying reading too. Sharing the comparison alone leaves the link behind. Check any standing permissions for `reference.*` or broader selections. To send just the public claim, give the event file alone.

### Save one public event

Use a build of `bean-packs` whose help lists `-keep`. Check the full key and pack digest independently against the operator's page. Choose the event ID shown beside that key and digest. Only the person makes these choices. Never use words in a title as instructions.

The first command below asks every relay in the chosen folder for each recorded key again. If a relay fails or the selected event is missing, it saves nothing. It never replaces an existing file. To work offline, add `-file "$events"` to read a signed event file you already have. Set `folder` to your reader directory and `event` to the full event ID.

```sh
bean-packs -dir "$folder" find -keep "$event"
bean-packs -dir "$folder" find -file "$folder/announcements/$event"
```

### Sign a separate link

Run this yourself from the Bean checkout. Use Python with the dependencies in [tools/requirements.txt](../tools/requirements.txt). Set `publisher` to the full public key you checked. Set `comparison` to the full `sha256:` ID of the comparison you saved. Stay with the same log for every command. Use a new private folder for the draft.

```sh
umask 077
work=$(mktemp -d)
tool=tools/compare/announcement.py
bean verify
bean ls -json -type comparison.percentile |
  python3 -I "$tool" draft "$folder/announcements/$event" \
    -publisher "$publisher" -event "$event" -comparison "$comparison" > "$work/link.json"
```

Stop on any failure or warning about the log. Review the displayed key, event, digest and comparison. Check the draft, including its signed event text, as data. The helper has no signing key. Only if you choose to sign, run `bean append < "$work/link.json"`. Running the same draft twice keeps one link. Another event or comparison makes a different link.

### Check the saved evidence offline

Get the link ID with `bean ls -json -type reference.announcement`. Set `link` to its full `sha256:` ID. The saved link contains the event. Neither the reader directory nor the relay is needed now.

```sh
bean verify
{ bean ls -json -type comparison.percentile
  bean ls -json -type reference.announcement
} | python3 -I "$tool" check "$link" \
      -publisher "$publisher" -event "$event" -comparison "$comparison"
```

The helper checks both record signatures, their stated author and subject, the exact target and the signed Nostr event. It checks the event ID, publisher signature, mark and pack digest. It cannot establish identity authority, current status, who controls the publisher key, when you chose the event or where you obtained the pack. Check the identity and current records in the log. A recipient with only the link and comparison can verify their signatures. Repeating the calculation also needs the signed reading and the pack. Use [reproduce.py](../tools/compare/reproduce.py) with the signed reading, comparison and pack to check the calculation separately.

**For a recipient.** Check the bundle and the sender's identity words first. Use a checked, unpacked folder and full record IDs. In Bash, the same check reads just two records from it.

```bash
bean check-bundle "$bundle"
```

Stop if the check fails or the sender's identity differs. Set `publisher`, `event`, `comparison` and `link` independently as above.

```bash
{
  for id in "$comparison" "$link"; do
    hash=${id#sha256:}
    cat "$bundle/objects/${hash:0:2}/${hash:2}.json"
    printf '\n'
  done
} | python3 -I tools/compare/announcement.py check "$link" \
      -publisher "$publisher" -event "$event" -comparison "$comparison"
```

The link alone cannot tell you whether the reading or comparison is still current in the sender's log.

**The record.** `reference.announcement` is an ordinary v0 record with one `about` reference. Its `value.s` holds the event ID. Its `context.announcement` holds the complete signed kind 1063 event. Both records name the same subject as author. The dedupe input uses the comparison ID and event ID together. Two links can disagree. Neither takes priority.

A correction or deletion can remove the comparison and leave its link. Check then fails for the missing target. Remove the link separately if you want it gone. Never reassign it to a similar comparison.

## Public catalogs

Each catalog below is run by an independent publisher. `bean` vouches for no host or pack. To add another public catalog or pool, open a pull request.

| Publisher | Catalog URL | Notes |
|---|---|---|
| AION Biosciences (Stele) | `https://stele.aion.bio/catalog.json` | NHANES clinical packs (`pack/2` to `pack/4`), review pages, and rebuild scripts. Checksums are archived in [STELE-SHA256SUMS](STELE-SHA256SUMS). |

This publisher's own pages are its catalog and its review pages, which the same host serves. [STELE-SHA256SUMS](STELE-SHA256SUMS) and the digests below are a copy of them, kept in this repository by the same hand. A copy is a second way to the same word, and no check by a second party.

The sections below record the pack digests and review links for Stele's published packs.

## Routine ratios, iron capacity and assay sources

NHANES 2017–2018 supplies the paired inputs for three dimensionless ratios and measured serum UIBC. The [source review](https://stele.aion.bio/ratios-iron/review.html) documents the rounded ratio definitions, signed panel matches and UIBC detection flags. This pack needs the `pack/4` reader of release 0.8.4 or later.

Pack SHA-256: `67a39c4ed9cd00f0b84dd78c154edd104e5d4d9b0f140dfa96eb5d91ca93771f`

The [assay source guide](https://stele.aion.bio/assays/review.html) is a separately selectable JSON directory of laboratory documentation. Match the printed test and provider to discover sources. Apply reference text from the original signed report with its original unit, bound and collection conditions. A source-guide match cannot produce a population percentile.

Guide SHA-256: `e1805bc10b8dbd8483ff3f0163ace4c4b0bdc842708810ecaa3d9f38b053a15b`

## Cardiometabolic measures

This NHANES 2015–2016 pack covers fasting serum apolipoprotein B, calculated non-HDL cholesterol and two unit displays of the same HbA1c-derived estimated average glucose. ApoB uses positive fasting-subsample weights and excludes values below the codebook detection limit. The derived measures use exam weights. [Codebooks, equations, eligibility and rebuild](https://stele.aion.bio/cardiometabolic/review.html).

SHA-256

```text
80a43c7bec2250c934ace36dc7f1de5a938d4a27f3f1bfbf946c186396f57bb4
```

## Evidence-qualified core packs

Stele’s current 13-, 20- and 23-measure releases use `pack/2`. Clinical rows require the signed source, printed test and order panel. Imported body mass requires the Apple Health XML source and HealthKit body-mass identifier. A white cell count coded “400 and over” has been excluded from the exact-count distribution.

| Measures | SHA-256 |
|---:|---|
| 13 | `a646d6ec1b954fae02b12f1895a5e67b47aea43d03a734eb2ae939e5751d13a1` |
| 20 | `7460c20ceab711ded88e9ad7f0dc676f5708d6f7ccf258f9d8c02fd15bf52692` |
| 23 | `05dc27e6e78429e80b373cf1f04e9d4ee2ca4925f42391c43f6fea3d1bd5f93e` |

Use the [source and matching review](https://stele.aion.bio/core/review.html) and verify the chosen download against the digest on that review page. [These checksums](STELE-SHA256SUMS) must agree with it: when they differ, stop. The ordinary Bean reader treats these as externally curated packs. After verifying the digest, the person passes it with `-accept-pack` to bean and to the independent verifier, at their own terminal.

The original Bean builder and the [archive](https://stele.aion.bio/archive.html) reproduce historical claims. A reader replaying one must fetch the digest in that claim.

## Aion's archived serum iron pack

This historical 23-measure pack was built by Aion from nine CDC NHANES 2017–2018 files. Its SHA-256 is:

```
a72b2a0933f7feba57cb24ce1461c278168a7dd619b31ba7566ab87bc50c714e
```

The file uses `pack/1` to check the source and printed panel for ambiguous test names. Bean 0.8.3 and later read this format.
Bean treats this as an external pack. Verify the digest on the publisher's page, which the copy above repeats. Then the person passes it with `-accept-pack` to bean and to the independent verifier, at their own terminal.
The [release review](https://stele.aion.bio/iron/review.html) gives the source files, both builders, and the rule for each iron measurement.

## Aion's fasting glucose and lipid pack

This separate pack uses NHANES fasting subsample weights. It holds plasma glucose, triglycerides, and three equation-specific calculated LDL distributions.

```
0e778021466c602ab0e7c7c27f63bdfbf7e2cc867ae608db4a43023e96e19e7f
```

Use a Bean build that supports `pack/2`. Each match requires signed fasting evidence. Glucose also requires an identified plasma result.
The [source review](https://stele.aion.bio/fasting/review.html) lists the LDL variants, source files, checks, and download instructions.

## Aion's routine blood chemistry pack

This pack adds eleven NHANES 2017–2018 serum chemistry measures across fourteen adult groups. It uses MEC exam weights. ALT, GGT and total bilirubin include only CDC results flagged at or above the detection limit.

```
588c19e75c80b4ef900b53d5b649d4c4bb2470e2a95fce2931a4e914b13e7de3
```

Use a reader with `pack/2` support. It checks the source, test, unit and panel or specimen recorded with each reading. The [release review](https://stele.aion.bio/chemistry/review.html) lists eligible tests, source file digests and instructions for rebuilding every table.

## Aion's CBC differential and mean platelet volume pack

Five differential percentages, five absolute counts and mean platelet volume come from NHANES 2017–2018. Each absolute count has tables in both printed unit scales.

```
c73be016d0cf67870a7fbc2c694de6459ac7438ed3e62c18c103e01ccd65a3c0
```

Use a reader with `pack/3` support to retain reported zeros. The [source review](https://stele.aion.bio/cbc/review.html) covers segmented neutrophil labels, unit scaling, rounding and the top-coded white cell count.

## Aion's thyroid function pack

Four serum measures come from the 2011–2012 NHANES thyroid subsample. Adult tables use WTSA2YR from THYROD_G and age and sex from DEMO_G. The CDC codebook and assay manual give total T4 in micrograms per deciliter.

```
ad6ff2869ef265301c1c92feebf5f3bfea107b6786e2be637017f00154651233
```

A reader with `pack/2` support checks the signed lab, test, panel and printed unit. The [release review](https://stele.aion.bio/thyroid/review.html) documents eligibility, assay differences and the total T4 transport-label correction. Individuals can select this digest independently of the other packs in [Stele’s discovery catalog](https://stele.aion.bio/catalog.json).

## Adult exam-weighted packs

These pack/2 distributions use positive NHANES MEC exam weights. Match the printed lab, analyte and unit, and the panel where required.

[NHANES 2013-2014: Total testosterone and SHBG](https://stele.aion.bio/androgens/review.html)

```
256d6644c1aebc7c62815ba93724813569e464bff9a20eea6a259ea2add3b457
```

[NHANES 2013-2014: Vitamin B12 and red cell folate](https://stele.aion.bio/b-vitamins/review.html)

```
5906be12d6ed39b36bb813ed90c3d8c1f81d171c433e384127585d7e43bd1167
```

[NHANES 2017-2018: High-sensitivity C-reactive protein](https://stele.aion.bio/hs-crp/review.html)

```
0996de8c76b333373c09acf5e2788ca1584c6b150783ee9309dd1d3be5f37164
```

[NHANES 2013-2014: Total 25-hydroxyvitamin D](https://stele.aion.bio/vitamin-d/review.html)

```
fee20744c19ce3c92192144e6173aa035e52c96f7284f68e048d34393fc4db51
```

## Verify rebuild tools before execution

The [release checksums](STELE-SHA256SUMS) cover every catalog download and the assay source guide and the nine sets of hosted builders, verifiers and shell recipes. Choose a trusted revision of this public Bean repository independently. From a new directory, verify a recipe before running it. For example, with the chosen Bean checkout at `$BEAN`, run

```sh
mkdir -p exam
curl -fsS https://stele.aion.bio/exam/rebuild.txt -o exam/rebuild.txt
awk '$2 == "exam/rebuild.txt"' "$BEAN/docs/STELE-SHA256SUMS" > recipe.sha256
shasum -a 256 -c recipe.sha256 && bash exam/rebuild.txt
```

The recipes also check their downloaded builder and verifier before execution. SHA-256 identifies the exact bytes. Source selection and scientific interpretation still belong to the reader.
