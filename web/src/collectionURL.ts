import { watch } from 'vue';
import type { RouteLocationNormalizedLoaded, Router } from 'vue-router';

import {
  readCollectionState,
  writeCollectionState,
  type CollectionState,
  type CollectionURLRules,
  type CollectionURLState,
} from './collection';

/** One URL query as a comparable string, with its keys and values ordered. */
function queryKey(query: Readonly<Record<string, unknown>>): string {
  const pairs: [string, string][] = [];

  for (const [name, value] of Object.entries(query)) {
    if (typeof value === 'string') {
      pairs.push([name, value]);
    } else if (Array.isArray(value)) {
      for (const item of value) {
        if (typeof item === 'string') {
          pairs.push([name, item]);
        }
      }
    }
  }

  return pairs
    .map(([name, value]) => `${encodeURIComponent(name)}=${encodeURIComponent(value)}`)
    .sort((left, right) => left.localeCompare(right))
    .join('&');
}

/** What a collection screen needs to keep its state in the URL (ADR 0004 §9). */
export interface CollectionURL<Sort extends string, Filter extends string = string> {
  /** What the URL named when the screen opened: search, order, filters and page. */
  readonly initial: CollectionURLState<Sort, Filter>;
  /** Puts a collection — and optionally the page it is showing — in the URL. */
  readonly write: (state: CollectionState<Sort, Filter>, cursor?: string) => void;
  /** Adopts `initial` and canonicalizes the URL it came from. Call on mount. */
  readonly start: () => void;
}

/**
 * Keeps one screen's collection in the URL: the search, the order, its filters
 * and the cursor. The router is passed in rather than read from a module, so
 * the same rules are provable on all three list screens without a global.
 *
 * A change to what the collection is — the search, the order, a filter —
 * replaces the entry, so Back does not walk through keystrokes; reading another
 * page pushes one, so Back returns to the page it left (ADR 0004 §9).
 */
export function useCollectionURL<Sort extends string, Filter extends string = string>(
  route: RouteLocationNormalizedLoaded,
  router: Router,
  rules: CollectionURLRules<Sort, Filter>,
  applyState: (state: CollectionURLState<Sort, Filter>) => void,
): CollectionURL<Sort, Filter> {
  const initial = readCollectionState(route.query, rules);

  // The last query this screen wrote, so two state changes in one tick do not
  // queue two identical navigations before the route catches up.
  let lastWritten = '';

  function write(state: CollectionState<Sort, Filter>, cursor?: string): void {
    const query = writeCollectionState({ ...state, ...(cursor === undefined ? {} : { cursor }) });
    const key = queryKey(query);
    if (key === lastWritten || key === queryKey(route.query)) {
      return;
    }

    lastWritten = key;
    void (cursor === undefined
      ? router.replace({ query })
      : router.push({ query }));
  }

  // Adopt a URL the browser moved to — Back, Forward or a pasted address.
  watch(
    () => route.query,
    (query) => {
      // This screen's own write is already in the collection; anything else —
      // Back, Forward, a pasted address — is a state to adopt.
      const key = queryKey(query);
      if (key === lastWritten) {
        return;
      }

      lastWritten = '';
      applyState(readCollectionState(query, rules));
    },
    { deep: true },
  );

  function start(): void {
    applyState(initial);

    // The URL is canonicalized once: the legacy `dir` the Android digest writes
    // is folded into `sort`, and never forwarded to the API (ADR 0008 §5).
    const canonical = writeCollectionState(initial);
    if (queryKey(route.query) !== queryKey(canonical)) {
      lastWritten = queryKey(canonical);
      void router.replace({ query: canonical });
    }
  }

  return { initial, write, start };
}
