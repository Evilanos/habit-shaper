<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';
import AuthLayout from '@/layouts/AuthLayout.vue';
import FormField from '@/components/FormField.vue';
import { useForm } from '@/composables/useForm';
import { useAuthStore } from '@/stores/auth';

const auth = useAuthStore();
const router = useRouter();
const { t } = useI18n();
const { busy, fieldErrors, formError, submit } = useForm();

const displayName = ref('');
const email = ref('');
const password = ref('');

async function onSubmit() {
  // Checked here for instant feedback; the server enforces the same rule.
  if (password.value.length < 8) {
    fieldErrors.value = { password: t('auth.passwordTooShort') };
    return;
  }
  const ok = await submit(() =>
    auth.register(email.value, password.value, displayName.value.trim() || null).then(() => true),
  );
  if (ok) await router.replace({ name: 'today' });
}
</script>

<template>
  <AuthLayout :title="t('auth.registerTitle')" :subtitle="t('auth.registerSubtitle')">
    <form class="stack" novalidate @submit.prevent="onSubmit">
      <p v-if="formError" class="alert" role="alert">{{ formError }}</p>
      <FormField id="name" :label="t('auth.nameOptional')" :error="fieldErrors.displayName" v-slot="{ describedby, invalid }">
        <input id="name" v-model="displayName" class="input" autocomplete="nickname" maxlength="100"
          :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="email" :label="t('auth.email')" :error="fieldErrors.email" v-slot="{ describedby, invalid }">
        <input id="email" v-model="email" class="input" type="email" autocomplete="email" inputmode="email"
          required :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <FormField id="password" :label="t('auth.password')" :hint="t('auth.passwordHint')" :error="fieldErrors.password"
        v-slot="{ describedby, invalid }">
        <input id="password" v-model="password" class="input" type="password" autocomplete="new-password"
          required minlength="8" :aria-invalid="invalid" :aria-describedby="describedby" />
      </FormField>
      <button class="btn btn--primary btn--block" type="submit" :disabled="busy">
        {{ busy ? t('auth.creatingAccount') : t('auth.createAccount') }}
      </button>
      <p class="small muted">
        {{ t('auth.haveAccount') }} <RouterLink :to="{ name: 'login' }">{{ t('auth.signIn') }}</RouterLink>
      </p>
    </form>
  </AuthLayout>
</template>
