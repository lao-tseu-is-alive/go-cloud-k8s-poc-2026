<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useRoute, useRouter } from 'vue-router'
  import { listMyRequests } from '@/api/citizenPortalClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { PORTAL_HOME } from '@/utils/portalRoutes'

  // The stable address of a citizen's request by its reference (GLD-102),
  // /portail/demandes/ref/OPC/2026-000087, the link of the notification
  // e-mails: it finds the request among the citizen's own and replaces itself
  // with the request page, so the link survives a change of id (the demo's
  // nightly reset).
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const { report } = useApiErrors()
  const notFound = ref(false)
  const failed = ref(false)

  const namespace = computed(() => String(route.params.namespace ?? '').trim().toUpperCase())
  const businessRef = computed(() => String(route.params.ref ?? '').trim())
  const label = computed(() => `${namespace.value} ${businessRef.value}`)

  async function resolve () {
    notFound.value = false
    failed.value = false
    let requests
    try {
      requests = await listMyRequests()
    } catch (error) {
      // An error is not a missing request: say it, and offer the list.
      report(error)
      failed.value = true
      return
    }
    const found = requests.find(r => r.businessRef === businessRef.value && (r.businessRefNamespace ?? '').toUpperCase() === namespace.value)
    if (found?.caseId) {
      await router.replace(`/portail/demandes/${encodeURIComponent(found.caseId)}`)
      return
    }
    notFound.value = true
  }

  watch([namespace, businessRef], resolve, { immediate: true })
</script>

<template>
  <v-container>
    <v-alert v-if="failed" type="error" variant="tonal">
      {{ t('portal.loadFailed') }}

      <template #append>
        <v-btn :to="PORTAL_HOME" variant="text">{{ t('portal.byRef.toList') }}</v-btn>
      </template>
    </v-alert>

    <v-alert v-else-if="notFound" type="info" variant="tonal">
      {{ t('portal.byRef.notFound', { ref: label }) }}

      <template #append>
        <v-btn :to="PORTAL_HOME" variant="text">{{ t('portal.byRef.toList') }}</v-btn>
      </template>
    </v-alert>

    <div v-else class="d-flex align-center ga-3">
      <v-progress-circular color="primary" indeterminate size="24" />
      <span>{{ t('portal.byRef.looking', { ref: label }) }}</span>
    </div>
  </v-container>
</template>
