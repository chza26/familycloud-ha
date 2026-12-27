<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import AdminArea from './admin/AdminArea.vue'
import { ApiError, call, runtime, whenSignedOut, type Me } from './api'
import Account from './components/Account.vue'
import Albums from './components/Albums.vue'
import Gallery from './components/Gallery.vue'
import Icon from './components/Icon.vue'
import Login from './components/Login.vue'
import Question from './components/Question.vue'
import Upload from './components/Upload.vue'
import { go, route, toast } from './ui'
import { arrived, open } from './uploader'

const me = ref<Me | null>(null)
const state = ref<'loading' | 'login' | 'ready' | 'offline'>('loading')
const problem = ref('')
const page = computed(() => route.value.split('/')[0] || 'fotos')
const id = computed(() => route.value.split('/')[1])

async function load() {
  try {
    me.value = await call<Me>('GET', 'api/me')
    state.value = 'ready'
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) return
    problem.value = (e as Error).message
    if (!me.value) state.value = 'offline'
  }
}
whenSignedOut(() => {
  me.value = null
  state.value = 'login'
})
onMounted(load)
watch(open, (n, before) => { if (!n && before) void load() })
watch(arrived, (n) => { if (n === 1) void load() })

const tabs = [
  { to: 'fotos', name: 'Fotos', icon: 'photo' },
  { to: 'alben', name: 'Alben', icon: 'album' },
  { to: 'hochladen', name: 'Hochladen', icon: 'up' },
  { to: 'papierkorb', name: 'Papierkorb', icon: 'trash' },
]
</script>

<template>
  <Login v-if="state === 'login'" @done="load" />
  <div v-else-if="state === 'offline'" class="empty"><h2>{{ problem }}</h2><button class="btn" @click="load">Noch einmal versuchen</button></div>
  <AdminArea v-else-if="me && runtime.admin" :me="me" @reload="load" />
  <template v-else-if="me">
    <main class="page">
      <p v-if="!me.nasOnline" class="notice gap">Das NAS ist gerade nicht erreichbar. Hochladen geht erst wieder, wenn es läuft.</p>
      <template v-if="page === 'fotos'">
        <div class="head"><h1>Fotos</h1><button class="avatar" :aria-label="`Konto von ${me.name}`" @click="go('konto')">{{ me.name[0].toUpperCase() }}</button></div>
        <Gallery :me="me"><Icon name="photo" /><h2>Noch keine Fotos</h2><p class="muted">Lade die ersten von deinem iPhone hoch.</p><button class="btn" @click="go('hochladen')">Fotos hochladen</button></Gallery>
      </template>
      <Albums v-else-if="page === 'alben' || page === 'album'" :key="page + id" :me="me" :id="page === 'album' ? id : undefined" />
      <Upload v-else-if="page === 'hochladen'" :me="me" />
      <template v-else-if="page === 'papierkorb'">
        <div class="head"><h1>Papierkorb</h1></div>
        <Gallery :me="me" trash><Icon name="trash" /><h2>Der Papierkorb ist leer</h2><p class="muted">Gelöschte Fotos bleiben {{ me.trashDays }} Tage hier.</p></Gallery>
      </template>
      <Account v-else :me="me" @out="me = null; state = 'login'" />
    </main>
    <nav class="bar" aria-label="Bereiche">
      <span class="brand">FamilyCloud</span>
      <button v-for="t in tabs" :key="t.to" :class="{ on: page === t.to || (t.to === 'alben' && page === 'album') }" :aria-current="page === t.to ? 'page' : undefined" @click="go(t.to)">
        <Icon :name="t.icon" />{{ t.name }}<span v-if="t.to === 'hochladen' && open" class="count">{{ open }}</span>
      </button>
    </nav>
  </template>
  <Question />
  <div v-if="toast.text" class="toast" :class="{ err: toast.bad }" role="status">{{ toast.text }}</div>
</template>

<style scoped>
.avatar { width: 40px; height: 40px; border-radius: 50%; background: var(--ink); color: #fff; font-weight: 700; flex: none; }
.gap { margin-bottom: 14px; }
</style>
