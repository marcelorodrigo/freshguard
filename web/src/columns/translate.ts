import type { useI18n } from 'vue-i18n';

/**
 * The translator a column table takes: the `t` a component gets from
 * `useI18n`, so every label goes through the catalogue and a missing key is a
 * `vue-tsc` failure rather than English leaking into another locale.
 */
export type Translate = ReturnType<typeof useI18n>['t'];
