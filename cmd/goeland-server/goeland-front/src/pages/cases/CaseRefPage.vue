<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useRoute, useRouter } from 'vue-router'
  import { lookupSubjects } from '@/api/coreClient'

  // The stable address of a case by its business reference (GLD-100),
  // /cases/ref/OPC/2026-000087: it finds the case the caller may read and
  // replaces itself with the case page, so the link survives a change of id
  // (the demo's nightly reset) and can be written from a reference alone.
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const notFound = ref(false)

  const namespace = computed(() => String(route.params.namespace ?? '').trim().toUpperCase())
  const businessRef = computed(() => String(route.params.ref ?? '').trim())
  const label = computed(() => `${namespace.value} ${businessRef.value}`)

  async function resolve () {
    notFound.value = false
    const found = await lookupSubjects({ businessRef: businessRef.value, namespace: namespace.value, kind: 'SUBJECT_KIND_CASE' })
      .catch(() => [])
    if (found.length === 1 && found[0]) {
      await router.replace(`/cases/${encodeURIComponent(found[0].id)}`)
      return
    }
    notFound.value = true
  }

  watch([namespace, businessRef], resolve, { immediate: true })
</script>

<template>
  <v-container>
    <v-alert v-if="notFound" type="info" variant="tonal">
      {{ t('casePage.byRef.notFound', { ref: label }) }}

      <template #append>
        <v-btn to="/cases" variant="text">{{ t('casePage.byRef.toList') }}</v-btn>
      </template>
    </v-alert>

    <div v-else class="d-flex align-center ga-3">
      <v-progress-circular color="primary" indeterminate size="24" />
      <span>{{ t('casePage.byRef.looking', { ref: label }) }}</span>
    </div>
  </v-container>
</template>
