<script setup lang="ts">
  /**
   * Tells that another person changed the same fields of the record while it
   * was being edited (GLD-106): the edit cannot be merged. Reloading starts
   * the edit again from the latest version; going back keeps the edit open so
   * its text can be copied.
   */
  import { computed } from 'vue'
  import { useI18n } from 'vue-i18n'

  const props = defineProps<{
    /** The conflicting form fields, null while closed. */
    conflicts: string[] | null
    /** The locale prefix of the field labels (fields.case gives fields.case.title). */
    fieldPrefix?: string
  }>()
  const emit = defineEmits<{ reload: [], close: [] }>()
  const { t, te } = useI18n()

  const open = computed({
    get: () => props.conflicts !== null,
    set: value => {
      if (!value) emit('close')
    },
  })
  const labels = computed(() => (props.conflicts ?? []).map(field => {
    const key = `${props.fieldPrefix ?? 'fields'}.${field}`
    return te(key) ? t(key) : field
  }))
</script>

<template>
  <v-dialog v-model="open" max-width="520">
    <v-card>
      <v-card-title>{{ t('staleEdit.title') }}</v-card-title>

      <v-card-text>
        <p class="mb-2">{{ t('staleEdit.text') }}</p>

        <p>{{ t('staleEdit.fields', { fields: labels.join(', ') }) }}</p>
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn variant="text" @click="emit('close')">{{ t('staleEdit.back') }}</v-btn>
        <v-btn color="primary" variant="flat" @click="emit('reload')">{{ t('staleEdit.reload') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
