<script setup lang="ts">
import { Radio, RadioGroup } from '@ui-sdk/vue/radio';
import { useI18n } from 'vue-i18n';

import { THEMES, type Theme } from '../theme';
import { useTheme } from '../useTheme';

withDefaults(
  defineProps<{
    /** Draw the scheme names beside the icons; the header has no room for them. */
    labels?: boolean;
    /** Prefix for the `data-test` hooks, so two mounts on one page stay distinct. */
    testPrefix?: string;
  }>(),
  { labels: false, testPrefix: 'theme' },
);

const { t } = useI18n();
const { theme, choose } = useTheme();

/** The catalogue key a preference reads; the return type keeps `vue-tsc` honest. */
function labelKey(option: Theme): 'theme.system' | 'theme.light' | 'theme.dark' {
  return `theme.${option}`;
}
</script>

<template>
  <!--
    One tab stop, arrows between the three segments: the behaviour belongs to
    the component layer (ADR 0006), and ADR 0003 §7 counts the header stop.
  -->
  <RadioGroup
    v-model:value="theme"
    :aria-label="t('theme.group')"
    class="flex min-w-0 items-center gap-1 rounded-xl border border-line bg-surface p-1"
    :data-test="`${testPrefix}-switch`"
    @value-change="choose($event as Theme)"
  >
    <label
      v-for="option in THEMES"
      :key="option"
      class="flex min-h-11 min-w-11 items-center justify-center rounded-lg text-sm font-medium"
      :class="theme === option ? 'bg-accent-surface text-accent-strong' : 'text-ink-subtle hover:bg-surface-muted hover:text-ink-strong'"
    >
      <Radio
        :value="option"
        class="flex size-full items-center justify-center rounded-lg"
        :aria-label="t(labelKey(option))"
        :data-test="`${testPrefix}-${option}`"
      >
        <svg
          class="size-4"
          viewBox="0 0 20 20"
          fill="currentColor"
          aria-hidden="true"
        >
          <path
            v-if="option === 'system'"
            fill-rule="evenodd"
            d="M2 4.25A2.25 2.25 0 0 1 4.25 2h11.5A2.25 2.25 0 0 1 18 4.25v8.5A2.25 2.25 0 0 1 15.75 15h-3.105a3.501 3.501 0 0 0 1.1 1.677A.75.75 0 0 1 13.26 18H6.74a.75.75 0 0 1-.484-1.323A3.501 3.501 0 0 0 7.355 15H4.25A2.25 2.25 0 0 1 2 12.75v-8.5Zm1.5 0a.75.75 0 0 1 .75-.75h11.5a.75.75 0 0 1 .75.75v7.5a.75.75 0 0 1-.75.75H4.25a.75.75 0 0 1-.75-.75v-7.5Z"
            clip-rule="evenodd"
          />
          <path
            v-else-if="option === 'light'"
            d="M10 2a.75.75 0 0 1 .75.75v1.5a.75.75 0 0 1-1.5 0v-1.5A.75.75 0 0 1 10 2ZM10 15a.75.75 0 0 1 .75.75v1.5a.75.75 0 0 1-1.5 0v-1.5A.75.75 0 0 1 10 15ZM10 7a3 3 0 1 0 0 6 3 3 0 0 0 0-6ZM15.657 5.404a.75.75 0 1 0-1.06-1.06l-1.061 1.06a.75.75 0 0 0 1.06 1.06l1.06-1.06ZM6.464 14.596a.75.75 0 1 0-1.06-1.06l-1.06 1.06a.75.75 0 0 0 1.06 1.06l1.06-1.06ZM18 10a.75.75 0 0 1-.75.75h-1.5a.75.75 0 0 1 0-1.5h1.5A.75.75 0 0 1 18 10ZM5 10a.75.75 0 0 1-.75.75h-1.5a.75.75 0 0 1 0-1.5h1.5A.75.75 0 0 1 5 10ZM14.596 15.657a.75.75 0 0 0 1.06-1.06l-1.06-1.061a.75.75 0 1 0-1.06 1.06l1.06 1.06ZM5.404 6.464a.75.75 0 0 0 1.06-1.06l-1.06-1.06a.75.75 0 1 0-1.061 1.06l1.06 1.06Z"
          />
          <path
            v-else
            fill-rule="evenodd"
            d="M7.455 2.004a.75.75 0 0 1 .26.77 7 7 0 0 0 9.958 7.967.75.75 0 0 1 1.067.853A8.5 8.5 0 1 1 6.647 1.921a.75.75 0 0 1 .808.083Z"
            clip-rule="evenodd"
          />
        </svg>
        <span
          v-if="labels"
          class="ml-1 py-1 text-sm"
        >{{ t(labelKey(option)) }}</span>
      </Radio>
    </label>
  </RadioGroup>
</template>
