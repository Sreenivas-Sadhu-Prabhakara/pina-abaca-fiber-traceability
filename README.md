# Pina & Abaca Fibre Traceability

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, offline tools for micro and small businesses in India and the Philippines.

A single Go binary for pina, jusi and abaca weaving communities. Record every hop a fibre batch passes through into one **append-only, hash-chained** custody log on your own machine, and produce a **provenance sheet** a buyer or a government uniform tender can read. It records facts; it certifies nothing.

## What it does

Open a **batch** (a lot, an order, a bolt) and record each **hop**: the stage (fibre source, stripping, knotting, spinning, weaving, finishing), the place, the hands, the date, and the quantity in and out. The record is append-only — an entry is never edited or deleted; a mistake is fixed by a **correction** that supersedes the original, which stays visibly on the record.

The provenance sheet for a batch shows, and refuses to hide a gap in:

- **The RA 9242 place-facts** — where the fibre was produced, spun or knotted, woven or knitted, and finished, each with the place recorded and whether it was marked as being in the Philippines. These are facts, never a pass mark.
- **A quantity reconciliation** — a hop that puts out more than it took in, or takes in more than the previous hop passed on, is flagged loudly (material was added the record does not explain). A change of form (grams of fibre to centimetres of cloth) is stated as *not reconciled*, never read as clean. Amounts are exact integers (whole grams, centimetres, pieces) — never binary floats.
- **Look-alike names** — two spellings of one place or one person shown side by side, so a provenance never quietly splits or merges.
- **Record integrity** — each entry carries a SHA-256 hash of its own contents and of the entry before it (canonical version `pina-trace-v1`). Any edited field is detected and the first broken entry is named. The CSV export carries the hashes so a buyer can re-verify the chain independently.

## Who it's for

Pina and abaca weaving communities and cooperatives in the Philippines, PhilFIDA-linked groups, and small tropical-fabric suppliers whose buyers and government uniform tenders ask where a cloth came from and who made it. One person, one laptop, one trustworthy record.

## The named rules it implements

| Rule | What this tool does with it | Source | Checked |
|------|------------------------------|--------|---------|
| **Republic Act No. 9242 (2004)**, Philippine Tropical Fabrics Law — defines a tropical fabric as natural fibres *produced, spun, woven or knitted, and finished in the Philippines*; requires such fabrics for government uniforms, bought locally; sets **no** minimum fibre percentage. | Records fibre-source, spinning/knotting, weaving and finishing **places** as separate facts and shows them. Prints **no** fibre-content percentage, **no** pass mark, **no** PhilFIDA certification claim. | [lawphil.net](https://lawphil.net/statutes/repacts/ra2004/ra_9242_2004.html) | Confirmed unchanged as of 2026-12-22 (Open MSME `law_check`). |
| **RA 9242 implementing rules; PhilFIDA licensing & grading rules** (incl. any fibre-content percentage). | Not asserted. The place-facts are shown as a record to check, marked *implementing rules not verified* in the UI and here. | — | **Not verified.** Confirm against the current rules before relying on a sheet. |

Nothing in the tool invents a section number, form number, rate or threshold. Where a rule is unverified it is labelled so in the interface, not only in this file.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o pina-abaca-fiber-traceability .
./pina-abaca-fiber-traceability            # then open http://127.0.0.1:8080/

go run .                                    # or run from source
./pina-abaca-fiber-traceability -addr 127.0.0.1:8137 -data ~/fibre.json
go test ./...
```

It binds to the loopback address; it is not reachable from your network unless you change `-addr`. Data is one JSON file (`-data`), written atomically with owner-only permissions. An empty or truncated file is refused rather than opened as a new log.

## Scope and accuracy — what it does *not* do

- Does **not** certify, grade, or make anyone RA 9242-compliant — it records facts and shows gaps.
- Does **not** print a fibre-content percentage or a pass mark, and makes **no** PhilFIDA claim.
- Does **not** check that a place marked "in the Philippines" really is — that is the maker's assertion, recorded as such.
- Does **not** sync between devices or machines — one record, one file, one machine; copy the file to move it.
- Does **not** upload or store any document or photograph.
- Makes **no** outbound network call of any kind: no account, telemetry, update check, third-party script or font, or connection to any government portal.

## Privacy

The record holds the names and places of a community's growers and weavers — sensitive personal data. It stays in one local file, readable by whoever can read that file and nobody else. No name or identifier appears in an exported filename or in any log line.

## Licence

MIT. See [LICENSE](LICENSE).
