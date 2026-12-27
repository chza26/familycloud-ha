<script setup lang="ts">
import { ref } from 'vue'
import { call, type Overview } from '../api'
import { oops, say } from '../ui'

const props = defineProps<{ data: Overview }>()
const emit = defineEmits<{ changed: [] }>()
const url = ref(props.data.baseUrl)

async function save(value: string) {
  try {
    url.value = (await call<{ baseUrl: string }>('PUT', 'api/admin/address', { url: value })).baseUrl
    say('Gespeichert')
    emit('changed')
  } catch (e) { oops(e) }
}
</script>

<template>
  <div class="head"><h1>Einstellungen</h1></div>
  <div class="stack narrow">
    <form class="card stack" @submit.prevent="save(url)">
      <h2>Adresse im Heimnetz</h2>
      <p class="muted">Diese Adresse steckt in den Links und QR-Codes der Familie. Gib Home Assistant in der FRITZ!Box eine feste IP-Adresse, damit sie sich nicht ändert.</p>
      <label class="field">Adresse<input v-model="url" inputmode="url" autocapitalize="off" placeholder="http://192.168.178.20:8090" /></label>
      <div class="row"><button class="btn small">Speichern</button><button v-if="data.baseUrlManual" type="button" class="textbtn" @click="save('')">Automatisch ermitteln</button></div>
    </form>
    <div class="card">
      <h2>Sicherung</h2>
      <p class="muted">Nutzer, Alben und die Fotoliste werden täglich neben den Fotos auf dem NAS gesichert. Letzte Sicherung: {{ data.backup ? new Date(data.backup + 'T12:00').toLocaleDateString('de-DE') : 'noch keine' }}.</p>
      <p class="muted">Die Fotos selbst liegen nur auf dem NAS. Kopiere sie ab und zu auf eine zweite Festplatte.</p>
    </div>
    <p class="muted">FamilyCloud {{ data.version }}</p>
  </div>
</template>

<style scoped>
.narrow { max-width: 560px; }
.card p + p { margin-top: 8px; }
</style>
