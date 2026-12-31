// Index table logic for the OpenSearch cluster view: health filter, name search,
// size/docs/name sorting and the CSV export. Pure, so the view keeps only the
// state and the download plumbing.
import { parseBytesString } from './openSearchShards';

export type IndexRow = Record<string, any>;
export type IndexSortKey = 'default' | 'storeSize' | 'priStoreSize' | 'docs' | 'name';
export type IndexSortOrder = 'asc' | 'desc';
export type IndexHealthFilter = 'all' | 'unhealthy' | 'green';

const health = (idx: IndexRow) => String(idx.health || '').toLowerCase();
const name = (idx: IndexRow) => String(idx.index || idx.name || '');

const sortValue = (idx: IndexRow, key: IndexSortKey): number => {
  if (key === 'storeSize') return parseBytesString(idx['store.size'] || idx.storeSize || 0);
  if (key === 'priStoreSize') return parseBytesString(idx['pri.store.size'] || idx.priStoreSize || 0);
  if (key === 'docs') return Number(idx['docs.count'] || idx.docsCount || 0);
  return 0;
};

export function sortIndices(list: IndexRow[], key: IndexSortKey, order: IndexSortOrder): IndexRow[] {
  const sorted = list.slice();
  if (key === 'default') return sorted;

  return sorted.sort((a, b) => {
    if (key === 'name') {
      return order === 'asc' ? name(a).localeCompare(name(b)) : name(b).localeCompare(name(a));
    }
    const diff = sortValue(a, key) - sortValue(b, key);
    return order === 'asc' ? diff : -diff;
  });
}

export function selectIndices(
  list: IndexRow[],
  options: {
    healthFilter: IndexHealthFilter;
    search?: string;
    sortKey: IndexSortKey;
    sortOrder: IndexSortOrder;
  },
): IndexRow[] {
  let visible = list;

  if (options.healthFilter === 'unhealthy') {
    visible = visible.filter((idx) => health(idx) === 'yellow' || health(idx) === 'red');
  } else if (options.healthFilter === 'green') {
    visible = visible.filter((idx) => health(idx) === 'green');
  }

  const query = (options.search || '').toLowerCase();
  if (query) {
    visible = visible.filter((idx) => name(idx).toLowerCase().includes(query));
  }

  return sortIndices(visible, options.sortKey, options.sortOrder);
}

const escapeCsv = (val: unknown): string => {
  if (val === null || val === undefined) return '""';
  return `"${String(val).replace(/"/g, '""')}"`;
};

const CSV_HEADERS = [
  'Health',
  'Status',
  'Index',
  'UUID',
  'Primary',
  'Replica',
  'Docs Count',
  'Docs Deleted',
  'Store Size',
  'Primary Size',
];

export function indicesCsv(list: IndexRow[]): string {
  const rows = list.map((idx) =>
    [
      idx.health || 'green',
      idx.status || 'open',
      name(idx),
      idx.uuid || '',
      idx.pri || idx.primary || 1,
      idx.rep || idx.replica || 0,
      idx['docs.count'] || idx.docsCount || 0,
      idx['docs.deleted'] || idx.docsDeleted || 0,
      idx['store.size'] || idx.storeSize || '0b',
      idx['pri.store.size'] || idx.priStoreSize || '0b',
    ].map(escapeCsv),
  );

  return [CSV_HEADERS.join(','), ...rows.map((r) => r.join(','))].join('\r\n');
}
