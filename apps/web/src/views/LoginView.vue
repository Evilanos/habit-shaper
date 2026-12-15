<script setup lang="ts">
import { ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import AuthLayout from '@/layouts/AuthLayout.vue';
import FormField from '@/components/FormField.vue';
import { useForm } from '@/composables/useForm';
import { useAuthStore } from '@/stores/auth';

const auth = useAuthStore();
const router = useRouter();
const route = useRoute();
const { busy, fieldErrors, formError, submit } = useForm();

const email = ref('');
const password = ref('');

/** Only same-app paths are honoured, so `?next=` cannot become an open redirect. */
function safeNext(): string {
  const next = route.query.next;
  return typeof next === 'string' && next.startsWith('/') && !next.startsWith('//') ? next : '/';
}

async function onSubmit() {
  const ok = await submit(() => auth.login(email.value, password.value).then(() => true));
  if (ok) await router.replace(safeNext());
}
</script>

<template>
  <AuthLayout title="Welcome back" subtitle="Sign in to keep your streaks going.">
    <form class="stack" novalidate @submit.prevent="onSubmit">
      <p v-if="formError" class="alert" role="alert">{{ formError }}</p>
      <FormField id="email" label="Email" :error="fieldErrors.email" v-slot="{ describedby, invalid }">
        <input id="email" v-model="email" class="input" type="email" autocomplete="email" inputmode="email"
          required :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="password" label="Password" :error="fieldErrors.password" v-slot="{ describedby, invalid }">
        <input id="password" v-model="password" class="input" type="password" autocomplete="current-password"
          required :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <button class="btn btn--primary btn--block" type="submit" :disabled="busy">
        {{ busy ? 'Signing in…' : 'Sign in' }}
      </button>
      <p class="small muted">
        New here? <RouterLink :to="{ name: 'register' }">Create an account</RouterLink>
      </p>
    </form>
  </AuthLayout>
</template>
