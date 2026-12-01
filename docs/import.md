---
title: Data migration
summary: "The record of the one-shot move from the Laravel install into SQLite, and of the tooling that was deleted afterwards."
audience: developer
section: Rewrite
specs: []
screens: []
order: 60
---

# Data migration

The household moved from one production Laravel install running against MariaDB into a fresh `freshguard.db`, once, during a cutover window. This document is the record of that run. The tools that performed it — the Laravel export command, the `freshguard import` subcommand and a temporary browser screen for the host with no reachable shell — are deleted, so nothing in the repository can move data from Laravel any more.

## What moved

Five tables were read from the old install and written into the new schema in one transaction: `users`, `locations`, `items`, `tags` and `batches`. Original ids and timestamps were kept, so a link to an item outlived the port. Tags came out of the old JSON column and were normalized into `tags` + `item_tags`; batches carried the stored quantity, which was compared against `SUM(batches.quantity)` per item to prove the old observer had not drifted.

## What was repaired

The old database could carry states the new schema forbids. The run dropped or repaired them rather than inventing data, and counted every case:

| State in the export | Handling |
| --- | --- |
| `batches.quantity <= 0` | Dropped, counted. |
| `batches.location_id` or `batches.item_id` pointing at a missing row | Dropped, counted. |
| `locations.parent_id` pointing at a missing location or forming a cycle | Set to `NULL`, counted. |
| Duplicate tag names differing only by case | Merged into the first seen, counted. |
| `expires_at` that is not `YYYY-MM-DD` | Dropped, counted. |
| `items` with no batches | Kept, quantity 0. |

## How it was verified

The run produced a report before committing: exported, imported and dropped counts per table, the quantity check above, orphan checks for batches without an item or a location, and a batch count per location. Every count was re-read inside the transaction, so an insert that silently did nothing showed up as a failure and rolled the whole run back. A dry run printed the same report and rolled back unconditionally; the import only ran for real once the dry run was clean.

## Why the passwords were not imported

`password_hash` was exported for the record and never imported: carrying the old hash format forward would have been a permanent compatibility burden for one household. Every imported account was created flagged for a password reset, and the run minted one single-use reset link per account inside the same transaction, so a committed database could never be one nobody could sign in to.

## Evidence

The transfer was a one-off, and it is untagged: the `0.0.1` and `v1.0.0` planned here never named the transfer, and `releases.md` numbers from `v0.0.1` instead. The household's writes live only in `freshguard.db`, and no step in the repository repeats the transfer.
