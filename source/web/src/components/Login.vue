<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { call, runtime } from '../api'

const emit = defineEmits<{ done: [] }>()
const name = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const pw = ref<HTMLInputElement>()

onMounted(async () => {
  if (!runtime.link) return
  try {
    name.value = (await call<{ name: string }>('GET', `api/link/${runtime.link}`)).name
    pw.value?.focus()
  } catch (e) {
    error.value = (e as Error).message
  }
})

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await call('POST', 'api/login', { name: name.value, password: password.value })
    emit('done')
  } catch (e) {
    error.value = (e as Error).message
  }
  busy.value = false
}
</script>

<template>
  <main class="login">
    <svg class="scene" viewBox="0 0 400 260" preserveAspectRatio="xMidYMax slice" aria-hidden="true">
      <defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#a7d3c0" /><stop offset="1" stop-color="#eef5da" /></linearGradient></defs>
      <rect width="400" height="260" fill="url(#sky)" /><circle cx="128" cy="64" r="22" fill="#fff6bf" />
      <path d="M0 260V178q48-34 100-2t100-8q50-78 100-2 50-14 100-12v106z" fill="#7fae4e" />
      <path d="M0 260v-22q90-40 200-14 100 26 200-8v44z" fill="#4d7a35" />
      <path d="m84 184 20 50H64zM276 190l16 42h-32zM312 176l24 60h-48z" fill="#35602a" />
    </svg>
    <form @submit.prevent="submit">
      <div><h1>FamilyCloud</h1><p class="muted">Eure Fotos, bei euch zu Hause.</p></div>
      <label class="field">Name<input v-model="name" name="username" autocomplete="username" autocapitalize="words" required /></label>
      <label class="field">Passwort<input ref="pw" v-model="password" name="password" type="password" autocomplete="current-password" required /></label>
      <p v-if="error" class="notice" role="alert">{{ error }}</p>
      <button class="btn wide" :disabled="busy">{{ busy ? 'Einen Moment …' : 'Anmelden' }}</button>
      <p class="muted hint">Passwort vergessen? Der Admin setzt es zurück.</p>
    </form>
  </main>
</template>

<style scoped>
.login { min-height: 100dvh; display: grid; grid-template-rows: minmax(150px, 32dvh) 1fr; }
.scene { width: 100%; height: 100%; display: block; }
form { display: grid; gap: 16px; align-content: start; width: 100%; max-width: 420px; margin: 0 auto; padding: 28px 24px 40px; }
h1 { font-size: 31px; }
.hint { text-align: center; }
@media (min-width: 900px) { .login { grid-template: 1fr / 1fr 1fr; } form { align-content: center; } }
</style>
