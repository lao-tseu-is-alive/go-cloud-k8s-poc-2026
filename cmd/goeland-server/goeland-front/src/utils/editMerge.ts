/**
 * Three-way merge of an edit form after a stale write (GLD-106): the server
 * refused an edit based on a version another person replaced meanwhile. Each
 * field is compared by value between the form as first read (base), the
 * person's edit (mine) and the record as it is now (theirs).
 */

/** The outcome of a merge: the values to save, and the fields both changed differently. */
export interface EditMerge<F> {
  merged: F
  conflicts: string[]
}

function same (a: unknown, b: unknown): boolean {
  return JSON.stringify(a ?? null) === JSON.stringify(b ?? null)
}

/**
 * Merges field by field: a field only one side changed takes that side's
 * value; a field both changed to different values is a conflict (the merge
 * keeps mine there, but it must not be saved without the person).
 */
export function mergeEdit<F extends object> (base: F, mine: F, theirs: F): EditMerge<F> {
  const merged: Record<string, unknown> = {}
  const conflicts: string[] = []
  const b = base as Record<string, unknown>
  const m = mine as Record<string, unknown>
  const th = theirs as Record<string, unknown>
  for (const key of new Set([...Object.keys(b), ...Object.keys(m), ...Object.keys(th)])) {
    if (same(m[key], b[key])) {
      merged[key] = th[key]
    } else {
      merged[key] = m[key]
      if (!same(th[key], b[key]) && !same(th[key], m[key])) {
        conflicts.push(key)
      }
    }
  }
  return { merged: merged as F, conflicts }
}
