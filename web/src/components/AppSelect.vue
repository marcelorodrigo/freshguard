<script setup lang="ts">
import { Check, ChevronDown } from '@lucide/vue';
import {
  // Aliased: Sonar's input-label rule reads a `Select` tag as a native select
  // and asks a root that renders no element for an id and a label.
  Select as SelectRoot,
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectTrigger,
  SelectValue,
} from '@ui-sdk/vue/select';

/**
 * One choice out of a list, on the ui-sdk `Select`: the trigger announces the
 * label, Arrow/Home/End/Enter/Escape work in the popup, and the chosen option
 * is what the trigger reads back (ADR 0006). Options carry their own labels, so
 * a value the list no longer offers still draws what was asked for.
 */
const props = defineProps<{
  modelValue: string;
  label: string;
  options: readonly { value: string; label: string }[];
  placeholder?: string;
  triggerTest?: string;
  triggerId?: string;
  invalid?: boolean;
  describedBy?: string;
  disabled?: boolean;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: string];
  blur: [];
}>();

function onValueChange(value: string | null): void {
  emit('update:modelValue', value ?? '');
}
</script>

<template>
  <!-- The trigger is labelled by the aria-label below; the rule cannot see
       through ui-sdk's parts to the button it renders. -->
  <!-- eslint-disable-next-line vuejs-accessibility/form-control-has-label -->
  <SelectRoot
    :value="props.modelValue === '' ? null : props.modelValue"
    :items="[...props.options]"
    :disabled="props.disabled === true"
    @value-change="onValueChange"
  >
    <SelectTrigger
      :id="props.triggerId"
      :data-test="props.triggerTest"
      :aria-label="props.label"
      :aria-invalid="props.invalid === true"
      :aria-describedby="props.describedBy"
      :disabled="props.disabled === true"
      class="inline-flex min-h-11 w-full min-w-0 items-center justify-between gap-2 rounded-control border border-line-strong bg-surface-raised px-3 text-sm text-ink-strong hover:bg-surface-muted disabled:opacity-60"
      @blur="emit('blur')"
    >
      <SelectValue :placeholder="props.placeholder ?? ''" />
      <ChevronDown
        class="size-4 shrink-0 text-ink-muted"
        aria-hidden="true"
      />
    </SelectTrigger>

    <SelectContent
      class="z-50 max-h-72 min-w-48 overflow-y-auto rounded-container border border-line bg-surface-raised p-1 shadow-raised"
    >
      <SelectItem
        v-for="option in props.options"
        :key="option.value === '' ? 'any' : option.value"
        :value="option.value"
        class="flex min-h-11 cursor-pointer items-center justify-between gap-2 rounded-control px-3 text-sm text-ink-strong data-[highlighted]:bg-surface-muted"
      >
        {{ option.label }}
        <SelectItemIndicator>
          <Check
            class="size-4 text-accent-ink"
            aria-hidden="true"
          />
        </SelectItemIndicator>
      </SelectItem>
    </SelectContent>
  </SelectRoot>
</template>
