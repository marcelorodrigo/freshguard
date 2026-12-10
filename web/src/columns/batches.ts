import type { TableColumn } from '../dataTable';
import type { Translate } from './translate';

/**
 * The Item's batches (ADR 0009): location, expiry, quantity and the row's two
 * controls. The expiry column is fixed because its date never wraps, and the
 * location absorbs what is left, so a long location name truncates rather than
 * pushing the actions out of line.
 */
export function batchColumns(t: Translate): TableColumn[] {
  return [
    { key: 'location', label: t('common.location') },
    { key: 'expires', label: t('items.expirationDate'), width: '11rem' },
    { key: 'quantity', label: t('common.quantity'), width: '5.5rem' },
    { key: 'actions', label: t('common.actions'), width: '9rem', align: 'right' },
  ];
}
