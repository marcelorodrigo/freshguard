import { onBeforeUnmount, ref, type Ref } from 'vue';

import { localDate } from './notifications';

/** One second past the next local midnight, so the day has certainly turned. */
function untilTomorrow(now: Date): number {
  const next = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  return next.getTime() - now.getTime() + 1000;
}

/**
 * The local calendar day as a ref that changes when midnight passes. A screen
 * stayed open across midnight would otherwise keep yesterday's date, and with
 * it a row's expiry state. Each caller owns its timer and disposes it with its
 * scope, so the module holds nothing.
 */
export function useToday(): Ref<string> {
  const today = ref(localDate());
  let timer: ReturnType<typeof setTimeout> | null = null;

  function schedule(): void {
    timer = setTimeout(() => {
      today.value = localDate();
      schedule();
    }, untilTomorrow(new Date()));
  }

  schedule();

  onBeforeUnmount(() => {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  });

  return today;
}
