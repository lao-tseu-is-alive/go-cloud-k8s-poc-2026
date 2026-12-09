/**
 * Optimistic concurrency of an edit form (GLD-106). begin() remembers the
 * form and the record version the edit starts from; save() sends them. When
 * another person saved meanwhile, it reloads the record, merges the other
 * person's changes with the edit when they touch other fields and saves again;
 * otherwise it reports the conflicting fields, and the page offers to reload.
 */
import { ref } from 'vue'
import { ApiError } from '@/api/client'
import { mergeEdit } from '@/utils/editMerge'

/** True when the server refused an edit made on a replaced version (ABORTED, HTTP 409). */
function isStaleWrite (error: unknown): boolean {
  return error instanceof ApiError && (error.code === 'aborted' || (error.code === undefined && error.status === 409))
}

/** What save() did: saved as is, saved after merging, or stopped on a conflict. */
export type ConcurrentSave = 'saved' | 'merged' | 'conflict'

export function useConcurrentEdit<F extends object> (options: {
  /** The form of the record as currently loaded, undefined before it is. */
  current: () => F | undefined
  /** The record_metadata.version of the record as currently loaded. */
  version: () => number | undefined
  /** Reloads the record (current and version then answer the latest). */
  reload: () => Promise<void>
}) {
  let base: F | undefined
  let baseVersion: number | undefined
  /** The fields both people changed, while the conflict dialog is open. */
  const conflicts = ref<string[] | null>(null)

  function snapshot (): void {
    const form = options.current()
    base = form === undefined ? undefined : structuredClone(form)
    baseVersion = options.version()
  }

  /** Starts an edit from the record as loaded. */
  function begin (): void {
    conflicts.value = null
    snapshot()
  }

  /** Sends mine with the version the edit started from, merging once on a stale write. */
  async function save (mine: F, send: (values: F, version: number | undefined) => Promise<unknown>): Promise<ConcurrentSave> {
    try {
      await send(mine, baseVersion)
      return 'saved'
    } catch (error) {
      if (!isStaleWrite(error) || base === undefined) {
        throw error
      }
    }
    await options.reload()
    const theirs = options.current()
    if (theirs === undefined) {
      return 'conflict'
    }
    const { merged, conflicts: both } = mergeEdit(base, mine, theirs)
    if (both.length > 0) {
      conflicts.value = both
      return 'conflict'
    }
    snapshot()
    await send(merged, baseVersion)
    return 'merged'
  }

  return { begin, save, conflicts }
}
