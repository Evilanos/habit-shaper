<script setup lang="ts">
import { ref, watchEffect } from 'vue';
import { useI18n } from 'vue-i18n';
import { authApi } from '@/api/endpoints';
import AppIcon from '@/components/AppIcon.vue';
import BottomSheet from '@/components/BottomSheet.vue';
import FormField from '@/components/FormField.vue';
import { useForm } from '@/composables/useForm';
import { useOnline } from '@/composables/useOnline';
import { usePush } from '@/composables/usePush';
import { useToast } from '@/composables/useToast';
import { LOCALES, setLocale, type Locale } from '@/i18n';
import { useAuthStore } from '@/stores/auth';
import { useHabitsStore } from '@/stores/habits';

const auth = useAuthStore();
const habits = useHabitsStore();
const online = useOnline();
const toast = useToast();
const { t, locale } = useI18n();

function chooseLocale(code: Locale) {
  setLocale(code);
  // Reminders are worded on the server, so it needs to know too.
  void auth.syncDevice();
}

const push = usePush();
const pushForm = useForm();

async function togglePush() {
  await pushForm.submit(() => (push.state.value === 'on' ? push.disable() : push.enable()));
}

async function sendTestPush() {
  const res = await pushForm.submit(() => push.sendTest());
  if (res) toast.show(t('profile.remindersTestSent'), 'success');
}

const profileForm = useForm();
const passwordForm = useForm();
const deleteForm = useForm();
const sessionsForm = useForm();

const displayName = ref('');
watchEffect(() => (displayName.value = auth.user?.displayName ?? ''));

const currentPassword = ref('');
const newPassword = ref('');
const deletePassword = ref('');
const deleting = ref(false);

void habits.load();

async function saveProfile() {
  const ok = await profileForm.submit(() => auth.updateProfile(displayName.value.trim() || null).then(() => true));
  if (ok) toast.show(t('profile.saved'), 'success');
}

async function changePassword() {
  const ok = await passwordForm.submit(() =>
    auth.changePassword(currentPassword.value, newPassword.value).then(() => true),
  );
  if (ok) {
    currentPassword.value = '';
    newPassword.value = '';
    toast.show(t('profile.passwordChanged'), 'success');
  }
}

async function signOutOthers() {
  const ok = await sessionsForm.submit(() => auth.signOutOtherDevices().then(() => true));
  if (ok) toast.show(t('profile.signedOutOthers'), 'success');
}

async function deleteAccount() {
  const ok = await deleteForm.submit(() => authApi.deleteAccount(deletePassword.value).then(() => true));
  if (ok) {
    deleting.value = false;
    auth.logout();
    toast.show(t('profile.deleted'));
  }
}
</script>

<template>
  <section class="profile">
    <header class="profile__head">
      <span class="avatar" aria-hidden="true">{{ (auth.name[0] ?? '?').toUpperCase() }}</span>
      <div>
        <h1>{{ auth.name }}</h1>
        <p class="muted small">{{ auth.user?.email }}</p>
      </div>
    </header>

    <div class="card stats">
      <div><strong>{{ habits.active.length }}</strong><span class="small muted">{{ t('profile.activeHabits') }}</span></div>
      <div><strong>{{ habits.archived.length }}</strong><span class="small muted">{{ t('profile.archivedCount') }}</span></div>
    </div>

    <section v-if="habits.archived.length" class="card stack" aria-labelledby="archived-title">
      <h2 id="archived-title">{{ t('profile.archivedHabits') }}</h2>
      <RouterLink v-for="h in habits.archived" :key="h.id" :to="{ name: 'habit', params: { id: h.id } }" class="archived">
        <span aria-hidden="true">{{ h.icon || '📦' }}</span> {{ h.name }}
      </RouterLink>
    </section>

    <form class="card stack" @submit.prevent="saveProfile">
      <h2>{{ t('profile.profile') }}</h2>
      <FormField id="display-name" :label="t('profile.displayName')" :error="profileForm.fieldErrors.value.displayName" v-slot="{ describedby, invalid }">
        <input id="display-name" v-model="displayName" class="input" maxlength="100" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <p v-if="profileForm.formError.value" class="alert">{{ profileForm.formError.value }}</p>
      <button type="submit" class="btn btn--primary" :disabled="profileForm.busy.value || !online">{{ t('common.save') }}</button>
    </form>

    <section class="card stack" aria-labelledby="reminders-title">
      <h2 id="reminders-title">{{ t('profile.reminders') }}</h2>
      <p class="small muted">{{ t('profile.remindersBody') }}</p>

      <p v-if="push.state.value === 'needs-install'" class="small">{{ t('profile.remindersInstall') }}</p>
      <p v-else-if="push.state.value === 'denied'" class="alert">{{ t('profile.remindersDenied') }}</p>
      <p v-else-if="push.state.value === 'unsupported'" class="small muted">{{ t('profile.remindersUnsupported') }}</p>
      <template v-else-if="push.state.value !== 'loading'">
        <p class="small" :class="{ 'reminders-on': push.state.value === 'on' }">
          <AppIcon name="bell" :size="14" />
          {{ push.state.value === 'on' ? t('profile.remindersOn') : t('profile.remindersOff') }}
        </p>
        <p v-if="pushForm.formError.value" class="alert">{{ pushForm.formError.value }}</p>
        <div class="row">
          <button type="button" class="btn" :class="{ 'btn--primary': push.state.value === 'off' }"
            :disabled="pushForm.busy.value || !online" @click="togglePush">
            {{ push.state.value === 'on' ? t('profile.remindersDisable') : t('profile.remindersEnable') }}
          </button>
          <button v-if="push.state.value === 'on'" type="button" class="btn btn--ghost"
            :disabled="pushForm.busy.value || !online" @click="sendTestPush">
            {{ t('profile.remindersTest') }}
          </button>
        </div>
      </template>
    </section>

    <section class="card stack" aria-labelledby="language-title">
      <h2 id="language-title">{{ t('profile.language') }}</h2>
      <div class="segmented" role="group" :aria-label="t('profile.language')">
        <button v-for="l in LOCALES" :key="l.code" type="button" :aria-pressed="locale === l.code" :lang="l.code"
          @click="chooseLocale(l.code)">{{ l.label }}</button>
      </div>
      <p class="field__hint">{{ t('profile.languageHint') }}</p>
    </section>

    <form class="card stack" @submit.prevent="changePassword">
      <h2>{{ t('profile.changePassword') }}</h2>
      <FormField id="current-pw" :label="t('profile.currentPassword')" :error="passwordForm.fieldErrors.value.currentPassword" v-slot="{ describedby, invalid }">
        <input id="current-pw" v-model="currentPassword" class="input" type="password" autocomplete="current-password" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="new-pw" :label="t('profile.newPassword')" :hint="t('auth.passwordHint')" :error="passwordForm.fieldErrors.value.newPassword" v-slot="{ describedby, invalid }">
        <input id="new-pw" v-model="newPassword" class="input" type="password" autocomplete="new-password" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <p v-if="passwordForm.formError.value" class="alert">{{ passwordForm.formError.value }}</p>
      <button type="submit" class="btn" :disabled="passwordForm.busy.value || !online || !currentPassword || !newPassword">{{ t('profile.updatePassword') }}</button>
      <p class="field__hint">{{ t('profile.passwordNote') }}</p>
    </form>

    <section class="card stack" aria-labelledby="sessions-title">
      <h2 id="sessions-title">{{ t('profile.devices') }}</h2>
      <p class="small muted">{{ t('profile.devicesBody') }}</p>
      <p v-if="sessionsForm.formError.value" class="alert">{{ sessionsForm.formError.value }}</p>
      <button type="button" class="btn" :disabled="sessionsForm.busy.value || !online" @click="signOutOthers">
        {{ t('profile.signOutOthers') }}
      </button>
    </section>

    <div class="stack">
      <button type="button" class="btn btn--block" @click="auth.logout()">
        <AppIcon name="logout" :size="18" /> {{ t('profile.signOut') }}
      </button>
      <button type="button" class="btn btn--ghost btn--block danger" :disabled="!online" @click="deleting = true">
        {{ t('profile.deleteAccount') }}
      </button>
    </div>

    <BottomSheet :open="deleting" :title="t('profile.deleteTitle')" @close="deleting = false">
      <form class="stack" @submit.prevent="deleteAccount">
        <p class="muted">{{ t('profile.deleteBody') }}</p>
        <FormField id="delete-pw" :label="t('profile.deleteConfirm')" :error="deleteForm.fieldErrors.value.password" v-slot="{ describedby, invalid }">
          <input id="delete-pw" v-model="deletePassword" class="input" type="password" autocomplete="current-password" :aria-invalid="invalid" :aria-describedby="describedby" />
        </FormField>
        <p v-if="deleteForm.formError.value" class="alert">{{ deleteForm.formError.value }}</p>
        <div class="row">
          <button type="button" class="btn" @click="deleting = false">{{ t('common.cancel') }}</button>
          <span class="spacer" />
          <button type="submit" class="btn btn--danger" :disabled="deleteForm.busy.value || !deletePassword">{{ t('profile.deleteEverything') }}</button>
        </div>
      </form>
    </BottomSheet>

    <p class="small muted center">{{ t('profile.footer') }}</p>
  </section>
</template>

<style scoped>
.profile { display: grid; gap: var(--space-4); }
.profile__head { display: flex; align-items: center; gap: var(--space-4); }
.avatar {
  display: grid; place-items: center; width: 56px; height: 56px; border-radius: 50%;
  background: var(--build-soft); color: var(--build); font-size: var(--text-lg); font-weight: 800;
}
.stats { display: grid; grid-template-columns: 1fr 1fr; text-align: center; }
.stats div { display: grid; }
.stats strong { font-size: var(--text-xl); }
.archived { color: inherit; text-decoration: none; padding: var(--space-2) 0; border-bottom: 1px solid var(--border); }
.danger { color: var(--danger); }
.center { text-align: center; }
.reminders-on { color: var(--build); font-weight: 600; }
</style>
