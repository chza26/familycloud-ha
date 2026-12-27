<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { call, thumbUrl, type Album, type Me } from '../api'
import { files } from '../format'
import { ask, go, oops, say } from '../ui'
import { targetAlbum } from '../uploader'
import Gallery from './Gallery.vue'
import Icon from './Icon.vue'

const props = defineProps<{ me: Me; id?: string }>()
const albums = ref<Album[] | null>(null)
const current = computed(() => albums.value?.find((a) => a.id === props.id))

async function load() {
  try { albums.value = await call('GET', 'api/albums') } catch (e) { oops(e) }
}
onMounted(load)

async function create() {
  const name = await ask({ title: 'Neues Album', label: 'Name', input: '', ok: 'Anlegen' })
  if (!name) return
  try {
    const a = await call<Album>('POST', 'api/albums', { name })
    await load()
    go(`album/${a.id}`)
  } catch (e) { oops(e) }
}
async function rename(a: Album) {
  const name = await ask({ title: 'Album umbenennen', label: 'Name', input: a.name, ok: 'Speichern' })
  if (!name) return
  try {
    await call('PATCH', `api/albums/${a.id}`, { name })
    await load()
  } catch (e) { oops(e) }
}
async function remove(a: Album) {
  if ((await ask({ title: `Album „${a.name}“ löschen?`, text: 'Die Fotos selbst bleiben erhalten.', ok: 'Album löschen', danger: true })) === null) return
  try {
    await call('DELETE', `api/albums/${a.id}`)
    if (targetAlbum.value === a.id) targetAlbum.value = ''
    await load()
    go('alben')
    say('Album gelöscht')
  } catch (e) { oops(e) }
}
function uploadInto(a: Album) {
  targetAlbum.value = a.id
  go('hochladen')
}
</script>

<template>
  <template v-if="id">
    <div class="head">
      <div class="row"><button class="iconbtn back" aria-label="Zurück zu den Alben" @click="go('alben')"><Icon name="back" /></button><h1>{{ current?.name ?? 'Album' }}</h1></div>
      <button v-if="current && !me.admin" class="btn small" @click="uploadInto(current)"><Icon name="plus" />Fotos</button>
    </div>
    <template v-if="current">
      <Gallery :key="id" :me="me" :album="current" @changed="load"><Icon name="album" /><h2>Das Album ist noch leer</h2><p class="muted">Lade Fotos hoch oder füge welche aus „Fotos“ hinzu.</p></Gallery>
      <div v-if="current.mine" class="row manage"><button class="textbtn" @click="rename(current)">Umbenennen</button><button class="textbtn bad" @click="remove(current)">Album löschen</button></div>
    </template>
    <div v-else-if="albums" class="empty"><h2>Dieses Album gibt es nicht mehr.</h2></div>
  </template>

  <template v-else>
    <div class="head"><h1>Alben</h1><button class="btn small" @click="create"><Icon name="plus" />Neues Album</button></div>
    <div class="albums">
      <button v-for="a in albums ?? []" :key="a.id" @click="go(`album/${a.id}`)">
        <span class="cover"><img v-if="a.cover" :src="thumbUrl(a.cover)" alt="" loading="lazy" /><Icon v-else name="album" /></span>
        <b class="ellipsis">{{ a.name }}</b><span class="muted">{{ files(a.count) }}</span>
      </button>
    </div>
    <div v-if="albums && !albums.length" class="empty"><Icon name="album" /><h2>Noch keine Alben</h2><p class="muted">In einem Album sammelt ihr zusammen Fotos, zum Beispiel vom Urlaub.</p></div>
  </template>
</template>

<style scoped>
.back { margin-left: -12px; }
.row { gap: 4px; min-width: 0; }
.manage { gap: 24px; }
.albums { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 20px 14px; }
.albums button { display: grid; text-align: left; min-width: 0; }
.cover { aspect-ratio: 1; border-radius: 12px; background: var(--line); overflow: hidden; display: grid; place-items: center; margin-bottom: 8px; color: var(--muted); }
.cover img { width: 100%; height: 100%; object-fit: cover; }
@media (min-width: 900px) { .albums { grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); } }
</style>
