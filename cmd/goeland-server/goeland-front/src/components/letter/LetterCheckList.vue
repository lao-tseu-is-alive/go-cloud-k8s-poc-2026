<script setup lang="ts">
  import type { CheckKind, FixedValue } from '@/utils/letterChecks'
  import { computed } from 'vue'
  import { useI18n } from 'vue-i18n'

  // The values left as fixed text in a letter (GLD-120), grouped by why they
  // are worth reading again; choosing one selects it in the letter.
  const props = defineProps<{ checks: FixedValue[], selectable?: boolean }>()
  const emit = defineEmits<{ select: [value: FixedValue] }>()
  const { t } = useI18n()
  const KINDS: CheckKind[] = ['label', 'row', 'same', 'date', 'email', 'number', 'floating']

  /** Every place when one can be chosen, otherwise each text once. */
  function valuesOf (kind: CheckKind): FixedValue[] {
    const values = props.checks.filter(c => c.kind === kind)
    return props.selectable ? values : values.filter((v, i) => values.findIndex(o => o.text === v.text) === i)
  }

  const groups = computed(() => KINDS.map(kind => ({ kind, values: valuesOf(kind) })).filter(g => g.values.length > 0))
</script>

<template>
  <div v-for="g in groups" :key="g.kind" class="mb-3">
    <div class="text-body-2">{{ t(`letterEditor.checks.${g.kind}`) }}</div>

    <ul class="ms-4 text-body-2">
      <li v-for="(v, i) in g.values" :key="i">
        <button
          v-if="selectable"
          class="value"
          :title="t('letterEditor.showInLetter')"
          type="button"
          @click="emit('select', v)"
        >{{ v.text }}</button>

        <strong v-else>{{ v.text }}</strong>
      </li>
    </ul>
  </div>
</template>

<style scoped>
  .value {
    font-weight: 600;
    text-align: left;
    text-decoration: underline;
    overflow-wrap: anywhere;
    cursor: pointer;
    background: none;
    border: 0;
  }
</style>
