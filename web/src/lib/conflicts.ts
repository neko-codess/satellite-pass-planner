// A conflict: two passes at the SAME station whose time ranges overlap.
// Most antennas track one satellite at a time, so an operator must choose.

export interface Interval {
  id: string
  group: string // e.g. station id
  start: number // ms
  end: number // ms
}

/** Returns, for every interval in a conflict, the ids it overlaps with. O(n log n) per group. */
export function findConflicts(items: Interval[]): Map<string, string[]> {
  const out = new Map<string, string[]>()
  const byGroup = new Map<string, Interval[]>()
  for (const it of items) {
    const list = byGroup.get(it.group) ?? []
    list.push(it)
    byGroup.set(it.group, list)
  }
  for (const list of byGroup.values()) {
    list.sort((a, b) => a.start - b.start)
    for (let i = 0; i < list.length; i++) {
      const a = list[i]!
      // Later intervals start after a.start; stop once they start after a.end.
      for (let j = i + 1; j < list.length && list[j]!.start < a.end; j++) {
        const b = list[j]!
        out.set(a.id, [...(out.get(a.id) ?? []), b.id])
        out.set(b.id, [...(out.get(b.id) ?? []), a.id])
      }
    }
  }
  return out
}
