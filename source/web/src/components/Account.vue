<script setup lang="ts">
import { ref } from 'vue'
import { call, runtime, type Me } from '../api'
import { go, oops, say } from '../ui'
import Icon from './Icon.vue'

defineProps<{ me: Me }>()
const emit = defineEmits<{ out: [] }>()
const old = ref('')
const fresh = ref('')

async function change() {
  try {
    await call('POST', 'api/password', { old: old.value, new: fresh.value })
    old.value = fresh.value = ''
    say('Passwort geändert')
  } catch (e) { oops(e) }
}
async function logout() {
  await call('POST', 'api/logout').catch(() => {})
  emit('out')
}
</script>

<template>
  <div class="head"><div class="row"><button class="iconbtn back" aria-label="Zurück" @click="go('fotos')"><Icon name="back" /></button><h1>{{ me.name }}</h1></div></div>
  <div class="stack narrow">
    <form class="card stack" @submit.prevent="change">
      <h2>Passwort ändern</h2>
      <input type="text" name="username" autocomplete="username" :value="me.name" hidden />
      <label class="field">Bisheriges Passwort<input v-model="old" type="password" autocomplete="current-password" required /></label>
      <label class="field">Neues Passwort (mindestens 8 Zeichen)<input v-model="fresh" type="password" autocomplete="new-password" minlength="8" required /></label>
      <button class="btn">Speichern</button>
    </form>
    <div class="card stack">
      <h2>Fotos aufs iPhone holen</h2>
      <p class="muted">Einzelnes Foto: öffnen, gedrückt halten und „In Fotos sichern“ wählen. Videos und mehrere Fotos auf einmal: „Laden“ antippen. Du findest sie danach in der App „Dateien“ unter Downloads.</p>
    </div>
    <button class="btn plain" @click="logout">Abmelden</button>
    <p class="muted">FamilyCloud {{ runtime.version }}</p>
  </div>
</template>

<style scoped>
.narrow { max-width: 480px; }
.back { margin-left: -12px; } .row { gap: 4px; }
</style>
