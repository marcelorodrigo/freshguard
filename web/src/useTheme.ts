import { onMounted, onUnmounted, ref, type Ref } from 'vue';

import { initialTheme, setTheme, THEME_EVENT, type Theme } from './theme';

/** What a switch needs: the live preference, and the one way to change it. */
export interface ThemeControl {
  theme: Ref<Theme>;
  choose: (next: Theme) => void;
}

/**
 * The header switch and the Profile switch share one rule: each keeps its own
 * `ref`, and the broadcast `setTheme` already sends is the only way one learns
 * of a change made in the other. The listener arrives and leaves with the
 * component, so nothing outlives the screen that drew it.
 */
export function useTheme(): ThemeControl {
  const theme = ref<Theme>(initialTheme());

  const onBroadcast = (event: Event): void => {
    theme.value = (event as CustomEvent<Theme>).detail;
  };

  onMounted(() => {
    document.addEventListener(THEME_EVENT, onBroadcast);
  });
  onUnmounted(() => {
    document.removeEventListener(THEME_EVENT, onBroadcast);
  });

  return { theme, choose: setTheme };
}
