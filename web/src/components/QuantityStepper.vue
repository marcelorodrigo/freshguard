<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

/**
 * The batch quantity: `− 1 +` around a numeric input, floored at one because
 * the API refuses a zero (ADR 0005, decision 9). The input stays an ordinary
 * integer field above the floor, and no ceiling is invented here: the API's
 * `quantity: max` token is announced on the field like any other rule.
 */
const props = defineProps<{
  modelValue: number;
  inputId: string;
  inputTest: string;
  invalid?: boolean;
  describedBy?: string;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: number];
  blur: [];
}>();

const { t } = useI18n();

const value = computed(() => (Number.isFinite(props.modelValue) ? props.modelValue : 1));

function set(next: number): void {
  emit('update:modelValue', Math.max(1, Math.trunc(next)));
}

function decrement(): void {
  set(value.value - 1);
}

function increment(): void {
  set(value.value + 1);
}

function onInput(event: Event): void {
  const raw = Number((event.target as HTMLInputElement).value);
  emit('update:modelValue', raw);
}

function onBlur(): void {
  if (!Number.isInteger(props.modelValue) || props.modelValue < 1) {
    set(props.modelValue);
  }
  emit('blur');
}
</script>

<template>
  <div class="flex min-h-11 items-stretch">
    <button
      type="button"
      class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-l-control border border-line-strong bg-surface text-lg font-semibold text-ink-strong hover:bg-surface-muted"
      :aria-label="t('common.decreaseQuantity')"
      :data-test="`${inputTest}-decrement`"
      @click="decrement"
    >
      −
    </button>
    <input
      :id="inputId"
      :value="modelValue"
      type="number"
      inputmode="numeric"
      min="1"
      step="1"
      class="w-20 min-w-0 border-y border-line-strong bg-surface px-2 text-center text-sm tabular-nums focus:border-accent-focus focus:outline-none"
      :aria-invalid="invalid === true"
      :aria-describedby="describedBy"
      :data-test="inputTest"
      @input="onInput"
      @blur="onBlur"
    >
    <button
      type="button"
      class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-r-control border border-line-strong bg-surface text-lg font-semibold text-ink-strong hover:bg-surface-muted"
      :aria-label="t('common.increaseQuantity')"
      :data-test="`${inputTest}-increment`"
      @click="increment"
    >
      +
    </button>
  </div>
</template>
