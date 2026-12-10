import type { TableColumn } from '../dataTable';
import type { Translate } from './translate';

/**
 * Items' columns (ADR 0009): the fixed tracks the drawn header and rows used
 * to share, with the name/tags column absorbing the rest.
 */
export function itemColumns(t: Translate): TableColumn[] {
  return [
    { key: 'item', label: `${t('common.name')} / ${t('common.tags')}` },
    { key: 'quantity', label: t('common.quantity'), width: '4.5rem' },
    { key: 'expiry', label: t('items.firstExpiry'), width: '11rem' },
    { key: 'batches', label: t('items.batchesLabel'), width: '5.5rem' },
    { key: 'actions', label: t('common.actions'), width: '6rem', align: 'right' },
  ];
}
