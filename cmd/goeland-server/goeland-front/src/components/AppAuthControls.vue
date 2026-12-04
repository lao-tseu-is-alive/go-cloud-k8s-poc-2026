<script setup lang="ts">
  import { storeToRefs } from 'pinia'
  import { computed } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { buildHint, useAppInfo } from '@/composables/useAppInfo'
  import { useAuthStore } from '@/stores/auth'
  import DevTokenForm from './DevTokenForm.vue'

  // compact shows the user's icon only, for a narrow app bar.
  defineProps<{ compact?: boolean }>()
  const { t } = useI18n()
  const auth = useAuthStore()
  const { isAuthenticated, isCitizen, mode, displayName, me, isAdmin, scopes } = storeToRefs(auth)
  const appInfo = useAppInfo()
  const accountIcon = computed(() => {
    if (isCitizen.value) {
      return 'mdi-home-account'
    }
    return isAdmin.value ? 'mdi-shield-account' : 'mdi-account-circle'
  })
</script>

<template>
  <div>
    <!-- Connected: show identity + sign out -->
    <v-menu v-if="isAuthenticated" location="bottom end">
      <template #activator="{ props }">
        <v-btn
          v-if="compact"
          v-bind="props"
          :aria-label="displayName || t('auth.connected')"
          :icon="accountIcon"
          :title="displayName || t('auth.connected')"
          variant="text"
        />

        <v-btn v-else v-bind="props" :prepend-icon="accountIcon" variant="text">
          {{ displayName || t('auth.connected') }}
        </v-btn>
      </template>

      <v-list min-width="280">
        <v-list-item :subtitle="me?.email" :title="displayName || t('auth.connected')">
          <template #append>
            <v-chip v-if="isAdmin" color="warning" label size="small">{{ t('auth.admin') }}</v-chip>
          </template>
        </v-list-item>

        <!-- A citizen (GLD-086) has no user id, role, unit or module of the employees. -->
        <template v-if="isCitizen">
          <v-list-item prepend-icon="mdi-folder-account-outline" :title="t('portal.myRequests')" to="/portail" />
          <v-divider />
        </template>

        <template v-else>
          <!-- The Goéland user id is the one grants, roles and GOELAND_BOOTSTRAP_ADMINS name. -->
          <v-list-item v-if="me?.id" prepend-icon="mdi-identifier" :title="t('auth.userId', { id: me.id })" />

          <v-list-item class="text-caption text-medium-emphasis">
            {{ t('auth.modeLabel', { mode: mode.toUpperCase() }) }}
            <div>{{ t('auth.roles') }} : {{ me?.roles?.length ? me.roles.join(', ') : t('auth.noRole') }}</div>
            <div v-if="scopes.length > 0">{{ t('auth.scopes') }} : {{ scopes.join(', ') }}</div>
          </v-list-item>

          <v-divider />
          <v-list-item prepend-icon="mdi-checkbox-marked-circle-outline" :title="t('nav.myTasks')" :to="{ path: '/home', query: { tab: 'tasks' } }" />
          <v-list-item prepend-icon="mdi-account-group-outline" :title="t('nav.groups')" to="/groups" />
          <v-list-item v-if="isAdmin" prepend-icon="mdi-cog-outline" :title="t('nav.admin')" to="/admin" />
          <v-divider />
        </template>

        <v-list-item
          v-if="appInfo.version"
          class="text-caption"
          prepend-icon="mdi-information-outline"
          :subtitle="buildHint(appInfo, t)"
          :title="t('app.about', { version: appInfo.version })"
        />

        <!-- demo mode: signing out brings back the demo user picker. -->
        <v-list-item
          v-if="mode === 'demo'"
          prepend-icon="mdi-account-switch-outline"
          :title="t('auth.switchUser')"
          @click="auth.signOut()"
        />

        <v-list-item
          v-else
          base-color="error"
          prepend-icon="mdi-logout"
          :title="t('auth.signOut')"
          @click="auth.signOut()"
        />
      </v-list>
    </v-menu>

    <!-- dev mode, not connected: token entry -->
    <v-menu v-else-if="mode === 'dev'" :close-on-content-click="false" location="bottom end">
      <template #activator="{ props }">
        <v-btn v-bind="props" color="warning" prepend-icon="mdi-key" variant="tonal">
          {{ t('auth.signIn') }}
        </v-btn>
      </template>

      <v-card min-width="320">
        <v-card-text>
          <DevTokenForm />
        </v-card-text>
      </v-card>
    </v-menu>

    <!-- jwt mode, not connected: redirect to SSO. Outlined without a color so it
         inherits the app bar's on-primary text (color="primary" was invisible on it).
         demo mode, not connected: the page itself lists the demo users. -->
    <v-btn
      v-else-if="mode === 'jwt'"
      prepend-icon="mdi-login"
      variant="outlined"
      @click="auth.signIn()"
    >
      {{ t('auth.signIn') }}
    </v-btn>
  </div>
</template>
