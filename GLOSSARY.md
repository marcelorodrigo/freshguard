# FreshGuard

A household's inventory: what is in the house, where it is, and when it goes off. One deployment is one household.

## Language

**Household**:
The people who share one deployment. Created while it is empty, with the first account an administrator, and every further member invited by an administrator rather than by signing up.
_Avoid_: tenant, team, organisation, workspace

**Item**:
The thing a household tracks — "Whole milk" — identified by a name, an optional barcode, a description and its **Tags**. An **Item** holds no stock of its own: its stock is its **Batches**.
_Avoid_: product, article, SKU, stock entry

**Batch**:
A quantity of one **Item**, at one **Location**, going off on one **Expiry** date. A **Batch** always has at least one unit: consuming the last unit ends it rather than leaving an empty row.
_Avoid_: lot, line, stock row, entry

**Quantity**:
How many units are in stock. Never stored on an **Item**: an **Item**'s **Quantity** is the sum of its **Batches**.
_Avoid_: count, amount, on hand, level

**Location**:
Where a **Batch** lives — Fridge, Freezer, Pantry — optionally inside another **Location**, forming a tree. A **Location** that still holds **Batches** cannot be deleted.
_Avoid_: place, bin, storage, area, shelf

**Expiry**:
The calendar date a **Batch** should be used by, as a date with no time of day. A **Batch** expiring today has not expired yet.
_Avoid_: best-before, due date, deadline, expiration date

**Consume**:
Take one unit out of a **Batch**. Consuming the last unit ends the **Batch**; nothing is kept afterwards.
_Avoid_: use, remove, decrement, check out, eat

**Tag**:
A free-form label shared across **Items** — dairy, frozen — used to narrow a list. Not a hierarchy and not a **Location**.
_Avoid_: category, label, keyword, group

**Tiered search**:
The ordering behind **Quick Consume**: exact barcode, then barcode prefix, then name prefix, then description prefix, then a substring match anywhere — each tier exhausted before the next, never interleaved, and only **Items** that still have a **Batch**.
_Avoid_: fuzzy search, ranked search, full-text search

**Quick Consume**:
The screen built on **Tiered search**: type a term, get the **Items** that match, and **consume** one unit of a **Batch** without opening the **Item** first.
_Avoid_: search page, scanner, checkout, fast track
