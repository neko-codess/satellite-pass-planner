import { useState } from 'react'

export type SortDir = 'asc' | 'desc'
export interface SortState<K extends string> {
  key: K
  dir: SortDir
}

export function useSort<K extends string>(initial: SortState<K>) {
  const [sort, setSort] = useState(initial)
  const toggle = (key: K) =>
    setSort((s) => (s.key === key ? { key, dir: s.dir === 'asc' ? 'desc' : 'asc' } : { key, dir: 'asc' }))
  return { sort, toggle }
}

export function compare(a: string | number | boolean, b: string | number | boolean, dir: SortDir): number {
  const r = a < b ? -1 : a > b ? 1 : 0
  return dir === 'asc' ? r : -r
}

/** A sortable column header: a real button (keyboard friendly) plus aria-sort for screen readers. */
export function SortHeader<K extends string>({
  label, k, sort, onSort, numeric,
}: { label: string; k: K; sort: SortState<K>; onSort: (k: K) => void; numeric?: boolean }) {
  const active = sort.key === k
  return (
    <th aria-sort={active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'} className={numeric ? 'num' : undefined}>
      <button type="button" className="sort-btn" onClick={() => onSort(k)}>
        {label}
        <span aria-hidden="true" className="sort-ind">{active ? (sort.dir === 'asc' ? '▲' : '▼') : '↕'}</span>
      </button>
    </th>
  )
}
