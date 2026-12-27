<script setup lang="ts">
import { call, type Overview } from '../api'
import Icon from '../components/Icon.vue'
import { bytes, files, when } from '../format'
import { go, oops } from '../ui'
import NasCard from './NasCard.vue'

defineProps<{ data: Overview }>()
const emit = defineEmits<{ changed: [] }>()
async function clear() {
  try { await call('DELETE', 'api/admin/events') } catch (e) { oops(e) }
  emit('changed')
}
</script>

<template>
  <div class="head"><h1>Übersicht</h1><button class="btn small" @click="go('nutzer/neu')"><Icon name="plus" />Nutzer anlegen</button></div>
  <div class="cols">
    <div class="stack">
      <NasCard :nas="data.nas" link />
      <div class="card">
        <h2>Nutzer</h2>
        <p v-if="!data.users.length" class="muted">Noch niemand angelegt.</p>
        <button v-for="u in data.users" :key="u.id" class="line" :disabled="u.deleted" @click="go(`nutzer/${u.id}`)">
          <span class="grow"><b>{{ u.name }}</b><br /><span class="muted">{{ files(u.files) }}, {{ bytes(u.bytes) }}</span></span>
          <span class="right"><b :class="u.blocked ? 'bad' : u.deleted ? 'muted' : 'good'">{{ u.deleted ? 'Gelöscht' : u.blocked ? 'Gesperrt' : 'Aktiv' }}</b><br /><span class="muted">{{ when(u.lastUpload) }}</span></span>
        </button>
      </div>
    </div>
    <div class="stack">
      <div class="card">
        <h2>Letzte Uploads</h2>
        <p v-if="!data.recent.length" class="muted">Noch nichts hochgeladen.</p>
        <div v-for="r in data.recent" :key="r.user + r.at" class="line"><span class="grow"><b>{{ r.user }}</b>, {{ files(r.files) }}</span><span class="muted">{{ when(r.at) }}</span></div>
      </div>
      <div v-if="data.events?.length" class="card">
        <div class="row"><h2 class="grow">Fehler</h2><button class="textbtn" @click="clear">Liste leeren</button></div>
        <div v-for="(e, n) in data.events.slice(0, 8)" :key="n" class="line"><span class="grow"><b>{{ e.user }}</b>, <span class="muted">{{ when(e.at) }}</span><br />{{ e.error }}<br /><span class="muted">{{ e.file }}</span></span></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cols { display: grid; gap: 14px; align-items: start; }
@media (min-width: 1100px) { .cols { grid-template-columns: 1fr 340px; } }
.line { display: flex; gap: 12px; width: 100%; text-align: left; padding: 11px 0; font-size: 14px; border-top: 1px solid var(--line); opacity: 1 !important; }
h2 + .line { margin-top: 10px; }
.grow { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.right { text-align: right; }
</style>
