import type { TableColumn } from '../dataTable';
import type { Translate } from './translate';

/** Members' columns (ADR 0009): name and email share the remainder. */
export function userColumns(t: Translate): TableColumn[] {
  return [
    { key: 'member', label: t('common.name') },
    { key: 'email', label: t('common.email') },
    { key: 'role', label: t('common.role'), width: '9rem' },
    { key: 'actions', label: t('common.actions'), width: '10rem', align: 'right' },
  ];
}
