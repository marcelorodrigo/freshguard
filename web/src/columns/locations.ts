import type { TableColumn } from '../dataTable';
import type { Translate } from './translate';

/** Locations' columns (ADR 0009): the name and path column absorbs the rest. */
export function locationColumns(t: Translate): TableColumn[] {
  return [
    { key: 'name', label: `${t('common.name')} / ${t('locations.pathLabel')}` },
    { key: 'stock', label: t('locations.stockLabel'), width: '9rem' },
    { key: 'notify', label: t('locations.notifyLabel'), width: '9rem' },
    { key: 'actions', label: t('common.actions'), width: '10rem', align: 'right' },
  ];
}
