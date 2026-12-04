<script setup lang="ts">
  import type { DemoUser } from '@/api/types'
  import { storeToRefs } from 'pinia'
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useAuthStore } from '@/stores/auth'

  // demo mode (GLD-085): one entry per demo user, with its role and what it
  // shows in the demo script; a click signs in as that user. The demo citizens
  // (GLD-086) come in their own section: they open the citizen portal.
  const { t, te } = useI18n()
  const auth = useAuthStore()
  const { demo } = storeToRefs(auth)
  const busy = ref('')
  const rejected = ref(false)

  const sections = computed(() => [
    { key: 'employees', citizen: false, people: demo.value?.users ?? [] },
    { key: 'citizens', citizen: true, people: demo.value?.citizens ?? [] },
  ].filter(s => s.people.length > 0))

  // The role and hint of a user the messages know; a new demo user still shows its name.
  function line (u: DemoUser, part: 'role' | 'hint'): string {
    const key = `demo.users.${u.key}.${part}`
    return te(key) ? t(key) : ''
  }

  async function pick (u: DemoUser, citizen: boolean) {
    busy.value = u.key
    rejected.value = !(await (citizen ? auth.signInAsCitizen(u) : auth.signInAsDemo(u)))
    busy.value = ''
  }
</script>

<template>
  <div>
    <v-alert
      v-if="rejected"
      class="mb-2"
      density="compact"
      type="error"
      variant="tonal"
    >
      {{ t('auth.demoRejected') }}
    </v-alert>

    <v-list class="py-0" lines="three">
      <template v-for="section in sections" :key="section.key">
        <v-list-subheader v-if="sections.length > 1">{{ t(`demo.${section.key}`) }}</v-list-subheader>

        <v-list-item
          v-for="u in section.people"
          :key="u.key"
          :disabled="busy !== '' && busy !== u.key"
          :prepend-icon="section.citizen ? 'mdi-home-account' : 'mdi-account-circle-outline'"
          rounded
          :subtitle="line(u, 'role')"
          :title="u.displayName"
          @click="pick(u, section.citizen)"
        >
          <div class="text-caption text-medium-emphasis">{{ line(u, 'hint') }}</div>

          <template #append>
            <v-progress-circular v-if="busy === u.key" indeterminate size="20" width="2" />
            <v-icon v-else icon="mdi-login" />
          </template>
        </v-list-item>
      </template>
    </v-list>
  </div>
</template>
