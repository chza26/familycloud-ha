<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { call, type Folder, type Overview } from '../api'
import { bytes } from '../format'
import { ask, oops, say } from '../ui'
import NasCard from './NasCard.vue'

const props = defineProps<{ data: Overview }>()
const emit = defineEmits<{ changed: [] }>()
const folders = ref<Folder[] | null>(null)
const open = ref(!props.data.nas.configured)
const local = ref(false)
const network = computed(() => folders.value?.filter((f) => f.network) ?? [])
const shown = computed(() => (local.value ? (folders.value ?? []) : network.value))
const largest = computed(() => Math.max(1, ...props.data.users.map((u) => u.bytes)))

async function load() {
  try { folders.value = await call('GET', 'api/admin/folders') } catch (e) { oops(e) }
}
onMounted(load)

async function choose(f: Folder) {
  const warn = f.network ? '' : ' Achtung: Dieser Ordner liegt auf dem Home-Assistant-Rechner, nicht auf dem NAS.'
  const text = (f.library ? 'Dort liegt schon eine FamilyCloud. Sie wird übernommen.' : 'Darin wird der Ordner „FamilyCloud“ angelegt.') + warn
  if ((await ask({ title: `${f.path} verwenden?`, text, ok: 'Verwenden', danger: !f.network })) === null) return
  try {
    const r = await call<{ imported: boolean }>('POST', 'api/admin/folder', { path: f.path, local: !f.network })
    open.value = false
    say(r.imported ? 'Nutzer, Alben und Fotos wurden übernommen' : 'Ordner eingerichtet')
    emit('changed')
  } catch (e) { oops(e) }
}
</script>

<template>
  <div class="head"><h1>Speicher</h1></div>
  <div class="stack narrow">
    <NasCard :nas="data.nas" />
    <div v-if="open" class="card">
      <h2>Ordner wählen</h2>
      <p v-if="folders && !network.length" class="notice sp">Kein Netzwerkspeicher gefunden. Binde das NAS in Home Assistant unter Einstellungen → System → Speicher ein, mit der Verwendung „Freigabe“ oder „Medien“. Starte FamilyCloud danach neu.</p>
      <button v-for="f in shown" :key="f.path" class="line" @click="choose(f)">
        <span class="grow"><b>{{ f.path }}</b><br /><span class="muted">{{ f.network ? 'NAS' : 'Home-Assistant-Rechner' }}, {{ bytes(f.free) }} frei{{ f.library ? ', enthält eine FamilyCloud' : '' }}</span></span><span class="textbtn">Wählen</span>
      </button>
      <div class="row links"><button class="textbtn" @click="load">Neu suchen</button><button v-if="!local" class="textbtn" @click="local = true">Auch lokale Ordner zeigen</button></div>
    </div>
    <button v-else class="textbtn left" @click="open = true">Anderen Ordner wählen</button>

    <div v-if="data.users.length" class="card stack">
      <h2>Belegt pro Person</h2>
      <div v-for="u in data.users" :key="u.id">
        <div class="top"><b>{{ u.name }}</b><span class="muted">{{ bytes(u.bytes) }}{{ u.quotaGB ? ` von ${u.quotaGB} GB` : '' }}</span></div>
        <div class="meter"><i :style="{ width: `${(u.quotaGB ? u.bytes / (u.quotaGB * 1024 ** 3) : u.bytes / largest) * 100}%` }" /></div>
      </div>
    </div>
    <p class="muted">Gelöschte Fotos zählen mit, bis der Papierkorb sie nach {{ data.trashDays }} Tagen entfernt.</p>
  </div>
</template>

<style scoped>
.narrow { max-width: 640px; }
.sp { margin-top: 10px; }
.line { display: flex; align-items: center; gap: 12px; width: 100%; text-align: left; padding: 10px 0; border-top: 1px solid var(--line); }
h2 + .line { margin-top: 10px; }
.line .textbtn { display: grid; place-items: center; }
.grow { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.links { gap: 22px; } .left { justify-self: start; }
.top { display: flex; justify-content: space-between; gap: 12px; margin-bottom: 5px; }
</style>
