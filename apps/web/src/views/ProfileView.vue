<script setup lang="ts">
import { ref, watchEffect } from 'vue';
import { authApi } from '@/api/endpoints';
import AppIcon from '@/components/AppIcon.vue';
import BottomSheet from '@/components/BottomSheet.vue';
import FormField from '@/components/FormField.vue';
import { useForm } from '@/composables/useForm';
import { useOnline } from '@/composables/useOnline';
import { useToast } from '@/composables/useToast';
import { useAuthStore } from '@/stores/auth';
import { useHabitsStore } from '@/stores/habits';

const auth = useAuthStore();
const habits = useHabitsStore();
const online = useOnline();
const toast = useToast();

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
  if (ok) toast.show('Profile saved', 'success');
}

async function changePassword() {
  const ok = await passwordForm.submit(() =>
    auth.changePassword(currentPassword.value, newPassword.value).then(() => true),
  );
  if (ok) {
    currentPassword.value = '';
    newPassword.value = '';
    toast.show('Password changed — other devices were signed out', 'success');
  }
}

async function signOutOthers() {
  const ok = await sessionsForm.submit(() => auth.signOutOtherDevices().then(() => true));
  if (ok) toast.show('Signed out on every other device', 'success');
}

async function deleteAccount() {
  const ok = await deleteForm.submit(() => authApi.deleteAccount(deletePassword.value).then(() => true));
  if (ok) {
    deleting.value = false;
    auth.logout();
    toast.show('Your account and all its data were deleted');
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
      <div><strong>{{ habits.active.length }}</strong><span class="small muted">active habits</span></div>
      <div><strong>{{ habits.archived.length }}</strong><span class="small muted">archived</span></div>
    </div>

    <section v-if="habits.archived.length" class="card stack" aria-labelledby="archived-title">
      <h2 id="archived-title">Archived habits</h2>
      <RouterLink v-for="h in habits.archived" :key="h.id" :to="{ name: 'habit', params: { id: h.id } }" class="archived">
        <span aria-hidden="true">{{ h.icon || '📦' }}</span> {{ h.name }}
      </RouterLink>
    </section>

    <form class="card stack" @submit.prevent="saveProfile">
      <h2>Profile</h2>
      <FormField id="display-name" label="Display name" :error="profileForm.fieldErrors.value.displayName" v-slot="{ describedby, invalid }">
        <input id="display-name" v-model="displayName" class="input" maxlength="100" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <p v-if="profileForm.formError.value" class="alert">{{ profileForm.formError.value }}</p>
      <button type="submit" class="btn btn--primary" :disabled="profileForm.busy.value || !online">Save</button>
    </form>

    <form class="card stack" @submit.prevent="changePassword">
      <h2>Change password</h2>
      <FormField id="current-pw" label="Current password" :error="passwordForm.fieldErrors.value.currentPassword" v-slot="{ describedby, invalid }">
        <input id="current-pw" v-model="currentPassword" class="input" type="password" autocomplete="current-password" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="new-pw" label="New password" hint="At least 8 characters." :error="passwordForm.fieldErrors.value.newPassword" v-slot="{ describedby, invalid }">
        <input id="new-pw" v-model="newPassword" class="input" type="password" autocomplete="new-password" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <p v-if="passwordForm.formError.value" class="alert">{{ passwordForm.formError.value }}</p>
      <button type="submit" class="btn" :disabled="passwordForm.busy.value || !online || !currentPassword || !newPassword">Update password</button>
      <p class="field__hint">Changing your password signs you out on every other device.</p>
    </form>

    <section class="card stack" aria-labelledby="sessions-title">
      <h2 id="sessions-title">Devices</h2>
      <p class="small muted">Lost a phone or used a shared computer? End every session except this one.</p>
      <p v-if="sessionsForm.formError.value" class="alert">{{ sessionsForm.formError.value }}</p>
      <button type="button" class="btn" :disabled="sessionsForm.busy.value || !online" @click="signOutOthers">
        Sign out other devices
      </button>
    </section>

    <div class="stack">
      <button type="button" class="btn btn--block" @click="auth.logout()">
        <AppIcon name="logout" :size="18" /> Sign out
      </button>
      <button type="button" class="btn btn--ghost btn--block danger" :disabled="!online" @click="deleting = true">
        Delete account
      </button>
    </div>

    <BottomSheet :open="deleting" title="Delete your account?" @close="deleting = false">
      <form class="stack" @submit.prevent="deleteAccount">
        <p class="muted">Every habit, logged day and goal is removed permanently. This cannot be undone.</p>
        <FormField id="delete-pw" label="Confirm with your password" :error="deleteForm.fieldErrors.value.password" v-slot="{ describedby, invalid }">
          <input id="delete-pw" v-model="deletePassword" class="input" type="password" autocomplete="current-password" :aria-invalid="invalid" :aria-describedby="describedby" />
        </FormField>
        <p v-if="deleteForm.formError.value" class="alert">{{ deleteForm.formError.value }}</p>
        <div class="row">
          <button type="button" class="btn" @click="deleting = false">Cancel</button>
          <span class="spacer" />
          <button type="submit" class="btn btn--danger" :disabled="deleteForm.busy.value || !deletePassword">Delete everything</button>
        </div>
      </form>
    </BottomSheet>

    <p class="small muted center">Habit Shaper · works offline once installed</p>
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
</style>
