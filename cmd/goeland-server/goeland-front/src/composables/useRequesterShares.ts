import type { RequesterShare, ShareWithRequesterRequest } from '@/api/types'
import type { ShareIndex } from '@/components/portal/requesterShares'
import type { Ref } from 'vue'
import { computed, ref, watch } from 'vue'
import { listRequesterShares, shareWithRequester } from '@/api/portalClient'
import { indexShares } from '@/components/portal/requesterShares'

/**
 * What was shared with the requester of a case (GLD-086), shared by the case
 * page between its timeline and its « Partagé avec le requérant » card.
 * Nothing is offered until the case has a requester with a portal account.
 */
export function useRequesterShares (caseId: Ref<string | undefined>) {
  const shares = ref<RequesterShare[]>([])
  const hasPortalRequester = ref(false)
  const index = computed<ShareIndex>(() => indexShares(shares.value))

  async function reload () {
    const id = caseId.value
    const res = id ? await listRequesterShares(id).catch(() => undefined) : undefined
    shares.value = res?.shares ?? []
    hasPortalRequester.value = !!res?.hasPortalRequester
  }

  /** Shares each target in turn (a share is a sending: never withdrawn), then reloads. */
  async function share (targets: ShareWithRequesterRequest[]) {
    const id = caseId.value
    if (!id) {
      return
    }
    try {
      for (const target of targets) {
        await shareWithRequester(id, target)
      }
    } finally {
      await reload()
    }
  }

  watch(caseId, reload, { immediate: true })
  return { shares, hasPortalRequester, index, reload, share }
}

/** The state the case page hands to its panels. */
export type RequesterShares = ReturnType<typeof useRequesterShares>
