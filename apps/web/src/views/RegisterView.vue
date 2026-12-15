<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import AuthLayout from '@/layouts/AuthLayout.vue';
import FormField from '@/components/FormField.vue';
import { useForm } from '@/composables/useForm';
import { useAuthStore } from '@/stores/auth';

const auth = useAuthStore();
const router = useRouter();
const { busy, fieldErrors, formError, submit } = useForm();

const displayName = ref('');
const email = ref('');
const password = ref('');

async function onSubmit() {
  // Checked here for instant feedback; the server enforces the same rule.
  if (password.value.length < 8) {
    fieldErrors.value = { password: 'Use at least 8 characters' };
    return;
  }
  const ok = await submit(() =>
    auth.register(email.value, password.value, displayName.value.trim() || null).then(() => true),
  );
  if (ok) await router.replace({ name: 'today' });
}
</script>

<template>
  <AuthLayout title="Create your account" subtitle="Small daily wins, tracked honestly.">
    <form class="stack" novalidate @submit.prevent="onSubmit">
      <p v-if="formError" class="alert" role="alert">{{ formError }}</p>
      <FormField id="name" label="Name (optional)" :error="fieldErrors.displayName" v-slot="{ describedby, invalid }">
        <input id="name" v-model="displayName" class="input" autocomplete="nickname" maxlength="100"
          :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="email" label="Email" :error="fieldErrors.email" v-slot="{ describedby, invalid }">
        <input id="email" v-model="email" class="input" type="email" autocomplete="email" inputmode="email"
          required :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="password" label="Password" hint="At least 8 characters." :error="fieldErrors.password"
        v-slot="{ describedby, invalid }">
        <input id="password" v-model="password" class="input" type="password" autocomplete="new-password"
          required minlength="8" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <button class="btn btn--primary btn--block" type="submit" :disabled="busy">
        {{ busy ? 'Creating account…' : 'Create account' }}
      </button>
      <p class="small muted">
        Already have an account? <RouterLink :to="{ name: 'login' }">Sign in</RouterLink>
      </p>
    </form>
  </AuthLayout>
</template>
