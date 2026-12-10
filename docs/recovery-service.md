---
title: "Firebird database recovery service: diagnosis and data extraction"
description: "Remote recovery of damaged Firebird 2.5–5.0 databases by the author of fbrescue: diagnosis on a copy, data extraction and a report of what was lost."
lang: en
---

# Firebird database recovery service

When `gfix` and `gbak` cannot get past the damage, I can do the recovery for you. I am Roman, the author of [fbrescue](https://github.com/formeo/fbrescue), a free, open-source (MIT) tool that reads damaged Firebird 2.5–5.0 files without the engine. I work remotely, only on a copy of the file, and tell you in writing what was recovered and what was lost.

## Write to me first, without the database

Send to [{{ site.contact_email }}](mailto:{{ site.contact_email }}):

- the exact error text, copied, not retyped;
- the Firebird version and the size of the file;
- what happened before the failure (power cut, full disk, copy during work);
- whether there is an older backup or the script that created the database.

Do not attach the database. We agree on how to transfer a copy, or on remote access to your machine, after the first review. I reply within one working day.

## How the work goes

1. **Review of the error text, free.** 15–20 minutes. You learn whether the case is worth paying for, and what to avoid doing to the file meanwhile.
2. **Diagnosis of a copy, paid.** The engine's own tools on separate copies, then `fbrescue info` and `scan`. You get the list of tables, what is damaged and an estimate for the next stage.
3. **Data extraction.** CSV, SQL or JSON Lines, or a new database filled with `fbrescue load`. With it comes a report: rows per table, what could not be read and why.
4. **Your check.** You compare balances, totals and documents in your application. I delete my working copies on the agreed date.

## Prices

| Service | What you get | Price |
|---|---|--:|
| Diagnosis | What is damaged, by table; a forecast and an estimate | from $75 |
| Data extraction | Every readable row in CSV, SQL or JSON Lines; the list of losses | from $300 |
| New database | Tables and data loaded into a new Firebird database, row counts checked | from $700 |
| Full schema | Indexes, constraints, generators, triggers, procedures from your DDL | quoted separately |

The diagnosis fee is credited against the extraction if you go on. Each stage is paid in advance by invoice.

## Sample report

A synthetic test database, not a customer's: the `shop` database from the fbrescue test corpus, Firebird 5.0, three tables, 21 230 rows. One 64 KB block in the middle of the file is zeroed, as a bad disk area or an interrupted copy leaves it. [tools/sample/sample.sh](https://github.com/formeo/fbrescue/blob/main/tools/sample/sample.sh) rebuilds it.

**The engine's tools.** `gfix -v -full` reports 8 data page errors and 17 database page errors; it only reports. `gbak -b -g` stops in the middle of the backup:

```
gbak: ERROR:database file appears corrupt
gbak: ERROR:    page 776 is of wrong type (expected data, found purposely undefined)
gbak:Exiting before completion due to errors
```

**fbrescue export**, compared with an export of the intact database:

| Table | Rows before | Exported | Same values | Notes |
|---|--:|--:|--:|---|
| CUSTOMERS | 2 000 | 2 000 | 2 000 | |
| ORDERS | 5 000 | 4 688 | 4 650 | 312 orders (ID 3797–4108) were on the 8 zeroed pages and are lost; 38 have an empty NOTE, its text was on a zeroed page |
| ITEMS | 14 230 | 14 230 | 14 230 | 888 items belong to the lost orders |

20 918 of 21 230 rows exported (98.5%), none changed without a warning. All 46 problems are listed in `_errors.jsonl` with the page and the reason. The SHA-256 of the damaged file is the same before and after.

**What the owner would have to decide**: re-enter the 312 orders from paper or another system, or load the 888 items without their orders; recreate the indexes and constraints in the new database.

## What I do not promise

- **All of the data.** Rows on pages that are zeroed or overwritten are gone; how much comes back is known after the diagnosis, not before.
- **A working application right after the export.** fbrescue gets tables and rows; indexes, triggers, procedures and users are separate work.
- **Firebird 1.5 or InterBase.** Only after a separate check.
- **Emergency response.** I answer within one working day and work in the evenings, UTC+5.

## Your data

- I work only on a copy and record the SHA-256 of what I received.
- For sensitive data I can work through remote access to your machine, so the file never leaves it.
- NDA on request.
- Working copies are deleted 14 days after the work ends, unless we agree otherwise; I confirm the deletion in writing.
- Your data never appears in examples or publications.

## Try it yourself first

fbrescue is free: the [recovery steps]({{ '/' | relative_url }}) and the [error pages]({{ '/errors/' | relative_url }}) are often enough. If they are not, [write to me](mailto:{{ site.contact_email }}).
