<script setup lang="ts">
  import type { SubjectRef, SubjectRelationship } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { linkSubjects, listAllRelationships, unlinkSubjects } from '@/api/coreClient'
  import SubjectPicker from '@/components/core/SubjectPicker.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'
  import { sortRows } from '@/utils/listSort'

  // The people of a unit in one role, loaded whole (a few hundred at most):
  // its members (USER_MEMBER_OF_ORG_UNIT) or its dispatchers
  // (USER_DISPATCHES_ORG_UNIT, GLD-102), who receive the notifications of the
  // unit's tasks. Administrators add and remove them (GLD-090).
  const props = defineProps<{
    unitId: string
    role: 'members' | 'dispatchers'
    manageable: boolean
    /** Shown when nobody holds the role (a unit too large to notify all its members). */
    warning?: string
  }>()
  const emit = defineEmits<{ loaded: [count: number] }>()
  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()

  const TYPES = { members: 'USER_MEMBER_OF_ORG_UNIT', dispatchers: 'USER_DISPATCHES_ORG_UNIT' } as const
  const type = computed(() => TYPES[props.role])
  const edges = ref<SubjectRelationship[]>([])
  // The current holders, by name (GLD-056: a chip list has no header to sort it by).
  const people = computed(() => sortRows(edges.value.filter(r => !r.validTo), { field: 'name', desc: false }, r => r.source?.displayLabel))
  const pick = ref<string | undefined>()
  const busy = ref(false)

  async function load () {
    try {
      edges.value = await listAllRelationships(props.unitId, { outgoing: false, relationshipTypeCode: type.value })
      emit('loaded', people.value.length)
    } catch (error) {
      report(error)
    }
  }

  async function add (user: SubjectRef) {
    busy.value = true
    try {
      await linkSubjects(user.id, props.unitId, type.value)
      ui.notify(t(`orgUnits.people.${props.role}.added`), 'success')
      pick.value = undefined
      await load()
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  async function remove (rel: SubjectRelationship) {
    try {
      await unlinkSubjects(rel.id, '')
      ui.notify(t(`orgUnits.people.${props.role}.removed`), 'success')
      await load()
    } catch (error) {
      report(error)
    }
  }

  watch(() => props.unitId, load, { immediate: true })
  defineExpose({ reload: load })
</script>

<template>
  <v-card class="mb-4">
    <v-card-title class="text-subtitle-1">{{ t(`orgUnits.people.${role}.title`, { n: people.length }) }}</v-card-title>

    <v-card-text>
      <p class="text-caption text-medium-emphasis mb-2">{{ t(`orgUnits.people.${role}.hint`) }}</p>

      <v-alert
        v-if="people.length === 0 && warning"
        class="mb-3"
        density="compact"
        type="warning"
        variant="tonal"
      >{{ warning }}</v-alert>

      <p v-else-if="people.length === 0" class="text-medium-emphasis">{{ t(`orgUnits.people.${role}.none`) }}</p>

      <div v-else class="d-flex flex-wrap ga-2 mb-3">
        <v-chip
          v-for="m in people"
          :key="m.id"
          :closable="manageable"
          prepend-icon="mdi-account-circle-outline"
          size="small"
          @click:close="remove(m)"
        >
          {{ m.source?.displayLabel }}
        </v-chip>
      </div>

      <SubjectPicker
        v-if="manageable"
        v-model="pick"
        :disabled="busy"
        kind="SUBJECT_KIND_USER"
        :label="t(`orgUnits.people.${role}.add`)"
        @picked="add"
      />
    </v-card-text>
  </v-card>
</template>
