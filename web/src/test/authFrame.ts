import { expect } from 'vitest';
import type { VueWrapper } from '@vue/test-utils';

/** The one auth frame all four authentication routes draw (ADR 0007 §9). */
interface FrameMessages {
  language: { en: string; ptBR: string };
}

/**
 * Asserts a mounted auth screen renders the shared frame, not a card, and no
 * scheme or language control: both preferences already apply from storage.
 */
export function expectAuthFrame(wrapper: VueWrapper, messages: FrameMessages): void {
  expect(wrapper.find('[data-test="auth-frame"]').exists()).toBe(true);
  expect(wrapper.find('[data-test="auth-card"]').exists()).toBe(false);
  expect(wrapper.find('[data-test^="theme-"]').exists()).toBe(false);
  expect(wrapper.text()).not.toContain(messages.language.en);
  expect(wrapper.text()).not.toContain(messages.language.ptBR);
}
