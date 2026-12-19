import { computed, nextTick, ref, type ComputedRef, type Ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { expiryMarkClass, expiryMarkTone } from '../expiryMark';
import { formatDate } from '../format';
import type { TodayRow } from '../today';

/** State, copy and focus for the in-row Consume 1 confirm (ADR 0005 D14). */
export interface ConsumeRow {
  confirming: Ref<boolean>;
  confirmButton: Ref<{ focus: () => void } | null>;
  consumeButton: Ref<{ focus: () => void } | null>;
  markClass: ComputedRef<string>;
  statusTone: ComputedRef<string>;
  statusWord: ComputedRef<string>;
  consumeLabel: ComputedRef<string>;
  confirmation: ComputedRef<string>;
  start: () => Promise<void>;
  cancel: () => Promise<void>;
  confirm: () => void;
  onKeydown: (event: KeyboardEvent) => void;
}

/** Shared by Today's rows and Quick Consume's row: one owner for the confirm flow. */
export function useConsumeRow(
  row: () => TodayRow,
  onConsume: (consumed: TodayRow) => void,
): ConsumeRow {
  const { t } = useI18n();

  const confirming = ref(false);
  const confirmButton = ref<{ focus: () => void } | null>(null);
  const consumeButton = ref<{ focus: () => void } | null>(null);

  const markClass = computed(() => expiryMarkClass(row().kind));
  const statusTone = computed(() => expiryMarkTone(row().kind));

  const statusWord = computed(() => {
    if (row().kind === 'expired') {
      return t('today.statusExpired');
    }
    return row().kind === 'today' ? t('today.statusToday') : t('today.statusSoon');
  });

  /** The target identity is complete before activation: item, location, quantity, date. */
  const consumeLabel = computed(() =>
    t('today.consumeLabel', {
      item: row().item.name,
      location: row().location.name,
      quantity: row().quantity,
      date: formatDate(row().expiresAt),
    }),
  );

  const confirmation = computed(() =>
    t('today.confirmConsume', {
      item: row().item.name,
      location: row().location.name,
      date: formatDate(row().expiresAt),
      quantity: row().quantity,
    }),
  );

  async function start(): Promise<void> {
    confirming.value = true;
    await nextTick();
    confirmButton.value?.focus();
  }

  async function cancel(): Promise<void> {
    confirming.value = false;
    await nextTick();
    consumeButton.value?.focus();
  }

  function confirm(): void {
    confirming.value = false;
    onConsume(row());
  }

  function onKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape' && confirming.value) {
      event.preventDefault();
      void cancel();
    }
  }

  return {
    confirming,
    confirmButton,
    consumeButton,
    markClass,
    statusTone,
    statusWord,
    consumeLabel,
    confirmation,
    start,
    cancel,
    confirm,
    onKeydown,
  };
}
