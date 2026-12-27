<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { call, type Me, type Overview } from '../api'
import Albums from '../components/Albums.vue'
import Gallery from '../components/Gallery.vue'
import Icon from '../components/Icon.vue'
import { go, oops, route } from '../ui'
import Home from './Home.vue'
import Settings from './Settings.vue'
import Storage from './Storage.vue'
import Users from './Users.vue'

defineProps<{ me: Me }>()
const emit = defineEmits<{ reload: [] }>()
const data = ref<Overview | null>(null)
const page = computed(() => route.value.split('/')[0] || 'start')
const id = computed(() => route.value.split('/')[1])

async function load(quiet = false) {
  try { data.value = await call<Overview>('GET', 'api/admin/overview') } catch (e) { if (!quiet) oops(e) }
}
async function changed() {
  await load()
  emit('reload')
}
let timer = 0
onMounted(() => {
  void load()
  timer = window.setInterval(() => { if (document.visibilityState === 'visible') void load(true) }, 20000)
})
onBeforeUnmount(() => clearInterval(timer))

const tabs = [
  { to: 'start', name: 'Übersicht', icon: 'home' },
  { to: 'nutzer', name: 'Nutzer', icon: 'users' },
  { to: 'fotos', name: 'Fotos', icon: 'photo' },
  { to: 'speicher', name: 'Speicher', icon: 'disk' },
  { to: 'einstellungen', name: 'Einstellungen', icon: 'gear' },
]
const here = (t: string) => page.value === t || (t === 'fotos' && ['alben', 'album', 'papierkorb'].includes(page.value))
</script>

<template>
  <main class="page">
    <template v-if="data">
      <Home v-if="page === 'start'" :data="data" @changed="changed" />
      <Users v-else-if="page === 'nutzer'" :data="data" :id="id" @changed="changed" />
      <Storage v-else-if="page === 'speicher'" :data="data" @changed="changed" />
      <Settings v-else-if="page === 'einstellungen'" :data="data" @changed="changed" />
      <Albums v-else-if="page === 'album'" :key="id" :me="me" :id="id" />
      <template v-else>
        <div class="seg" role="group" aria-label="Ansicht">
          <button :class="{ on: page === 'fotos' }" @click="go('fotos')">Alle Fotos</button>
          <button :class="{ on: page === 'alben' }" @click="go('alben')">Alben</button>
          <button :class="{ on: page === 'papierkorb' }" @click="go('papierkorb')">Papierkorb</button>
        </div>
        <Albums v-if="page === 'alben'" :me="me" />
        <Gallery v-else-if="page === 'papierkorb'" key="trash" :me="me" trash><Icon name="trash" /><h2>Der Papierkorb ist leer</h2></Gallery>
        <Gallery v-else key="all" :me="me" />
      </template>
    </template>
  </main>
  <nav class="bar" aria-label="Bereiche">
    <span class="brand">FamilyCloud</span>
    <button v-for="t in tabs" :key="t.to" :class="{ on: here(t.to) }" @click="go(t.to)"><Icon :name="t.icon" />{{ t.name }}</button>
  </nav>
</template>

<style scoped>
@media (max-width: 899px) { nav.bar button { font-size: 10px; } }
.seg { display: flex; gap: 8px; margin-bottom: 14px; }
.seg button { min-height: 40px; padding: 0 14px; border-radius: 9px; background: var(--card); font-weight: 600; font-size: 14px; }
.seg .on { background: var(--ink); color: #fff; }
</style>
