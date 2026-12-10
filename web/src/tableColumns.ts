/*
  The column tracks a wide table's decorative header and its rows share.

  A wide table here is two independent grids — the `aria-hidden` header and the
  `<ul>` of rows — so the two only line up when they spell the same tracks. They
  import the same string so they cannot drift apart by editing one of them.

  Every track is fixed or fractional on purpose. An intrinsic track (`auto`,
  `max-content`, `fit-content`) is sized from its own cell's content, so a
  header cell holding "Actions" resolves a narrower track than a row cell
  holding an Edit and a Delete button, the `1fr` track absorbs the difference,
  and every column to its right moves. `tableColumns.test.ts` fails on one.
*/

/** Items: name/tags, quantity, first expiry, batches, actions. */
export const ITEM_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_4.5rem_11rem_5.5rem_6rem]';

/** Locations: name/path, stock, notification window, actions. */
export const LOCATION_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_9rem_9rem_10rem]';

/** Users: name, email, role, actions. */
export const USER_COLUMNS = 'lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_9rem_10rem]';
