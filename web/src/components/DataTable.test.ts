import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import DataTable from './DataTable.vue';

describe('DataTable', () => {
  it('renders one semantic table: scoped headers over a colgroup', () => {
    const wrapper = mount(DataTable, {
      props: {
        columns: [
          { key: 'name', label: 'Name' },
          { key: 'quantity', label: 'Quantity', width: '4.5rem' },
          { key: 'actions', label: 'Actions', width: '6rem', align: 'right' },
        ],
        listTest: 'things-list',
      },
      slots: { default: '<tr><td>Milk</td><td>3</td><td>Delete</td></tr>' },
    });

    const headers = wrapper.findAll('th');
    expect(headers.map((h) => h.text())).toEqual(['Name', 'Quantity', 'Actions']);
    for (const header of headers) {
      expect(header.attributes('scope')).toBe('col');
    }
    expect(headers[2]?.classes()).toContain('text-right');

    const cols = wrapper.findAll('col');
    expect(cols).toHaveLength(3);
    expect(cols[0]?.attributes('style')).toBeUndefined();
    expect(cols[1]?.attributes('style')).toContain('width: 4.5rem');
    expect(cols[2]?.attributes('style')).toContain('width: 6rem');

    expect(wrapper.find('tbody').attributes('data-test')).toBe('things-list');
    expect(wrapper.find('tbody').text()).toContain('Milk');
  });
});
