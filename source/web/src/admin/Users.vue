<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { call, type Overview } from '../api'
import Icon from '../components/Icon.vue'
import { bytes, files, when } from '../format'
import { ask, copy, go, oops, say } from '../ui'

const props = defineProps<{ data: Overview; id?: string }>()
const emit = defineEmits<{ changed: [] }>()
const user = computed(() => props.data.users.find((u) => u.id === props.id && !u.deleted))
const name = ref('')
const password = ref('')
const quota = ref<number | ''>('')
const secret = ref<{ id: string; password: string } | null>(null) // shown once
const qrTurn = ref(0)

watch([() => props.id, () => user.value?.id], ([id]) => {
  name.value = user.value?.name ?? ''
  quota.value = user.value?.quotaGB || ''
  password.value = ''
  if (secret.value?.id !== id) secret.value = null
}, { immediate: true })

const run = async (fn: () => Promise<void>) => { try { await fn() } catch (e) { oops(e) } }

const create = () => run(async () => {
  const r = await call<{ id: string; password: string }>('POST', 'api/admin/users', { name: name.value, password: password.value, quotaGB: Number(quota.value) || 0 })
  secret.value = r
  emit('changed')
  go(`nutzer/${r.id}`)
})
const save = () => run(async () => {
  await call('PATCH', `api/admin/users/${user.value!.id}`, { name: name.value, quotaGB: Number(quota.value) || 0 })
  emit('changed')
  say('Gespeichert')
})
const block = () => run(async () => {
  const u = user.value!
  await call('PATCH', `api/admin/users/${u.id}`, { blocked: !u.blocked })
  emit('changed')
  say(u.blocked ? `${u.name} kann sich wieder anmelden` : `${u.name} ist gesperrt`)
})
const reset = () => run(async () => {
  const u = user.value!
  if ((await ask({ title: `Neues Passwort für ${u.name}?`, text: 'Das alte gilt dann nicht mehr, und alle Geräte werden abgemeldet.', ok: 'Neues Passwort' })) === null) return
  secret.value = { id: u.id, ...(await call<{ password: string }>('POST', `api/admin/users/${u.id}/password`)) }
})
const relink = () => run(async () => {
  const u = user.value!
  if ((await ask({ title: 'Neuen Link erzeugen?', text: 'Der bisherige Link und QR-Code funktionieren dann nicht mehr.', ok: 'Neuer Link' })) === null) return
  await call('POST', `api/admin/users/${u.id}/link`)
  qrTurn.value++
  emit('changed')
})
const remove = () => run(async () => {
  const u = user.value!
  if ((await ask({ title: `${u.name} löschen?`, text: 'Der Zugang ist dann weg. Die hochgeladenen Fotos bleiben für die Familie erhalten.', ok: 'Nutzer löschen', danger: true })) === null) return
  await call('DELETE', `api/admin/users/${u.id}`)
  emit('changed')
  go('nutzer')
})
</script>

<template>
  <template v-if="id === 'neu'">
    <div class="head"><div class="row"><button class="iconbtn back" aria-label="Zurück" @click="go('nutzer')"><Icon name="back" /></button><h1>Nutzer anlegen</h1></div></div>
    <form class="card stack narrow" autocomplete="off" @submit.prevent="create">
      <label class="field">Name<input v-model="name" maxlength="40" required /></label>
      <label class="field">Passwort (leer lassen für ein zufälliges)<input v-model="password" minlength="8" autocomplete="off" /></label>
      <label class="field">Obergrenze in GB (leer = keine)<input v-model="quota" type="number" min="0" inputmode="numeric" /></label>
      <button class="btn">Anlegen</button>
    </form>
  </template>

  <template v-else-if="user">
    <div class="head"><div class="row"><button class="iconbtn back" aria-label="Zurück" @click="go('nutzer')"><Icon name="back" /></button><h1>{{ user.name }}</h1></div><b v-if="user.blocked" class="bad">Gesperrt</b></div>
    <div class="cols">
      <div class="card stack">
        <div v-if="secret" class="secret"><span>Passwort, wird nur jetzt angezeigt:</span><strong>{{ secret.password }}</strong><button class="btn small" @click="copy(secret.password)">Passwort kopieren</button></div>
        <h2>Zugang</h2>
        <template v-if="user.link">
          <p class="muted">Mit der iPhone-Kamera scannen, im WLAN zu Hause.</p>
          <img class="qr" :src="`api/admin/users/${user.id}/qr?${qrTurn}`" :alt="`QR-Code mit dem Link für ${user.name}`" />
          <p class="url">{{ user.link }}</p>
          <button class="btn small plain" @click="copy(user.link)">Link kopieren</button>
        </template>
        <p v-else class="notice">Die Adresse im Heimnetz ist nicht bekannt. Trage sie unter Einstellungen ein, dann erscheinen hier Link und QR-Code.</p>
        <button class="btn small plain" @click="reset">Neues Passwort</button>
        <button class="btn small plain" @click="relink">Neuer Link</button>
      </div>
      <div class="stack">
        <form class="card stack" @submit.prevent="save">
          <p><b>{{ files(user.files) }}, {{ bytes(user.bytes) }}</b><br /><span class="muted">Letzter Upload: {{ when(user.lastUpload) }}</span></p>
          <label class="field">Name<input v-model="name" maxlength="40" required /></label>
          <label class="field">Obergrenze in GB (leer = keine)<input v-model="quota" type="number" min="0" inputmode="numeric" /></label>
          <button class="btn small">Speichern</button>
        </form>
        <button class="btn small plain" @click="block">{{ user.blocked ? 'Entsperren' : 'Sperren' }}</button>
        <button class="textbtn bad" @click="remove">Nutzer löschen</button>
      </div>
    </div>
  </template>

  <template v-else>
    <div class="head"><h1>Nutzer</h1><button class="btn small" @click="go('nutzer/neu')"><Icon name="plus" />Nutzer anlegen</button></div>
    <div v-if="data.users.some((u) => !u.deleted)" class="card list">
      <button v-for="u in data.users.filter((x) => !x.deleted)" :key="u.id" @click="go(`nutzer/${u.id}`)">
        <span class="avatar">{{ u.name[0].toUpperCase() }}</span>
        <span class="grow"><b>{{ u.name }}</b><br /><span class="muted">{{ files(u.files) }}, {{ bytes(u.bytes) }}{{ u.quotaGB ? ` von ${u.quotaGB} GB` : '' }}</span></span>
        <b v-if="u.blocked" class="bad">Gesperrt</b><Icon name="next" />
      </button>
    </div>
    <div v-else class="empty"><Icon name="users" /><h2>Noch niemand angelegt</h2><p class="muted">Lege für jedes Familienmitglied einen Zugang an.</p></div>
  </template>
</template>

<style scoped>
.back { margin-left: -12px; } .head .row { gap: 4px; min-width: 0; }
.narrow { max-width: 480px; }
.cols { display: grid; gap: 14px; align-items: start; }
@media (min-width: 760px) { .cols { grid-template-columns: 340px minmax(0, 420px); } }
.qr { width: 210px; margin: 0 auto; display: block; }
.url { font-size: 13px; overflow-wrap: anywhere; text-align: center; }
.secret { background: var(--green-soft); border-radius: 10px; padding: 14px; display: grid; gap: 8px; font-size: 14px; }
.secret strong { font-size: 19px; user-select: all; }
.list { padding: 4px 16px; }
.list button { display: flex; align-items: center; gap: 14px; width: 100%; text-align: left; padding: 12px 0; }
.list button + button { border-top: 1px solid var(--line); }
.grow { flex: 1; min-width: 0; }
.avatar { width: 42px; height: 42px; border-radius: 50%; background: var(--ink); color: #fff; display: grid; place-items: center; font-weight: 700; flex: none; }
</style>
