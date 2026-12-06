<script setup lang="ts">
import {
  Collapsible,
  CollapsiblePanel,
  CollapsibleTrigger,
} from '@ui-sdk/vue/collapsible';

/**
 * One panel behind one button, on the ui-sdk `Collapsible`: the trigger carries
 * `aria-expanded` and opens with Enter or Space, and the panel stays mounted so
 * a closed disclosure does not lose its fields (ADR 0006).
 */
const props = defineProps<{
  label: string;
  open: boolean;
  triggerClass?: string;
  triggerTest?: string;
  panelClass?: string;
}>();

const emit = defineEmits<{
  'update:open': [open: boolean];
}>();

function onOpenChange(open: boolean): void {
  emit('update:open', open);
}
</script>

<template>
  <Collapsible
    :open="props.open"
    @open-change="onOpenChange"
  >
    <CollapsibleTrigger
      :class="props.triggerClass"
      :data-test="props.triggerTest"
    >
      {{ props.label }}
    </CollapsibleTrigger>
    <CollapsiblePanel
      :class="props.panelClass"
      keep-mounted
    >
      <slot />
    </CollapsiblePanel>
  </Collapsible>
</template>
