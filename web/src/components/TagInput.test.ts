import { flushPromises, mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';

import type { Tag } from '../api';
import { en } from '../locales/en';
import TagInput from './TagInput.vue';

let wrapper: VueWrapper | undefined;

function makeTags(names: string[]): Tag[] {
  return names.map((name, index) => ({ id: `tag-${index}`, name, item_count: index + 1 }));
}

function mountInput(
  modelValue: string[] = [],
  suggestions: Tag[] = makeTags(['apple', 'apricot', 'banana']),
): VueWrapper {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } });
  wrapper = mount(TagInput, {
    props: { modelValue, suggestions, inputId: 'item-tags' },
    global: { plugins: [i18n] },
  });
  return wrapper;
}

function input(): DOMWrapper<HTMLInputElement> {
  return wrapper!.find<HTMLInputElement>('#item-tags');
}

async function focus(): Promise<void> {
  await input().trigger('focus');
}

/** The suggestion names on offer, in the order the component filtered them. */
function options(): string[] {
  return wrapper!.findAll('[data-test="tag-suggestion-label"]').map((label) => label.text());
}

/** The tags currently selected, in the order they were added. */
function chips(): string[] {
  return wrapper!.findAll('[data-test="tag-chip"]').map((chip) => chip.text());
}

function suggestionsShown(): boolean {
  return wrapper!.find('[data-test="tag-suggestions"]').exists();
}

/** The emitted array of the latest `update:modelValue`, or undefined. */
function lastEmit(): string[] | undefined {
  const events = wrapper!.emitted('update:modelValue');
  return events?.[events.length - 1]?.[0] as string[] | undefined;
}

afterEach(() => {
  wrapper?.unmount();
  wrapper = undefined;
  vi.useRealTimers();
});

describe('TagInput', () => {
  it('shows every selected tag with its own remove button', () => {
    mountInput(['apple', 'banana']);

    expect(chips()).toEqual(['apple', 'banana']);
    expect(
      wrapper!.findAll('[data-test="tag-remove"]')[0]?.attributes('aria-label'),
    ).toBe(`${en.common.delete} apple`);
  });

  it('removes the tag whose button was pressed', async () => {
    mountInput(['apple', 'banana', 'cherry']);

    await wrapper!.findAll('[data-test="tag-remove"]')[1]?.trigger('click');

    expect(lastEmit()).toEqual(['apple', 'cherry']);
  });

  it('offers the unselected suggestions once the field is focused', async () => {
    mountInput(['apple']);
    await focus();

    expect(options()).toEqual(['apricot', 'banana']);
  });

  it('narrows the suggestions to the draft, ignoring case', async () => {
    mountInput();
    await focus();
    await input().setValue('APR');

    expect(options()).toEqual(['apricot']);
  });

  it('offers nothing when the draft matches a tag already selected', async () => {
    mountInput(['apricot']);
    await focus();
    await input().setValue('apr');

    expect(suggestionsShown()).toBe(false);
  });

  it('caps the list at eight suggestions', async () => {
    mountInput([], makeTags(['a1', 'a2', 'a3', 'a4', 'a5', 'a6', 'a7', 'a8', 'a9', 'a10']));
    await focus();

    expect(options()).toHaveLength(8);
  });

  it.each([
    { name: 'Enter', event: { key: 'Enter' } },
    { name: 'a comma', event: { key: ',' } },
  ])('adds the draft on $name and clears the field', async (row) => {
    mountInput();
    await input().setValue('  citrus  ');
    await input().trigger('keydown', row.event);

    expect(lastEmit()).toEqual(['citrus']);
    expect(input().element.value).toBe('');
    expect(suggestionsShown()).toBe(false);
  });

  it('ignores a draft that is already a tag, whatever its case', async () => {
    mountInput(['Citrus']);
    await input().setValue('citrus');
    await input().trigger('keydown', { key: 'Enter' });

    expect(wrapper!.emitted('update:modelValue')).toBeUndefined();
    expect(input().element.value).toBe('');
  });

  it('ignores an empty draft', async () => {
    mountInput();
    await input().setValue('   ');
    await input().trigger('keydown', { key: 'Enter' });

    expect(wrapper!.emitted('update:modelValue')).toBeUndefined();
  });

  it('adds the suggestion that was picked', async () => {
    mountInput();
    await focus();

    await wrapper!.findAll('[data-test="tag-suggestion"]')[2]?.trigger('mousedown');

    expect(lastEmit()).toEqual(['banana']);
    expect(input().element.value).toBe('');
  });

  it('drops the last tag on a backspace in an empty field', async () => {
    mountInput(['apple', 'banana']);
    await input().trigger('keydown', { key: 'Backspace' });

    expect(lastEmit()).toEqual(['apple']);
  });

  it('leaves the tags alone on a backspace that edits a draft', async () => {
    mountInput(['apple']);
    await input().setValue('ba');
    await input().trigger('keydown', { key: 'Backspace' });

    expect(wrapper!.emitted('update:modelValue')).toBeUndefined();
  });

  it('leaves the tags alone on a backspace when none are selected', async () => {
    mountInput();
    await input().trigger('keydown', { key: 'Backspace' });

    expect(wrapper!.emitted('update:modelValue')).toBeUndefined();
  });

  it('waits for a click before closing the list on blur', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout'] });
    mountInput();
    await focus();
    expect(suggestionsShown()).toBe(true);

    await input().trigger('blur');
    expect(suggestionsShown()).toBe(true);

    vi.advanceTimersByTime(150);
    await flushPromises();

    expect(suggestionsShown()).toBe(false);
  });
});
