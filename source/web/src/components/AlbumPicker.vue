<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { call, thumbUrl, type Album, type Item } from '../api'
import { files } from '../format'
import { ask, oops, say } from '../ui'
import Icon from './Icon.vue'

// Without items the picker only returns the chosen album (upload page).
const props = defineProps<{ items?: Item[] }>()
const emit = defineEmits<{ close: []; done: [a: Album | null] }>()
const albums = ref<Album[]>([])

onMounted(async () => {
  try { albums.value = await call('GET', 'api/albums') } catch (e) { oops(e) }
})
async function choose(a: Album) {
  try {
    if (props.items) {
      await call('POST', `api/albums/${a.id}/items`, { ids: props.items.map((i) => i.id) })
      say(`Zu „${a.name}“ hinzugefügt`)
    }
    emit('done', a)
  } catch (e) { oops(e) }
}
async function create() {
  const name = await ask({ title: 'Neues Album', label: 'Name', input: '', ok: 'Anlegen' })
  if (!name) return
  try { await choose(await call<Album>('POST', 'api/albums', { name })) } catch (e) { oops(e) }
}
</script>

<template>
  <div class="sheet" role="dialog" aria-modal="true" aria-label="Album wählen" @click.self="emit('close')">
    <div>
      <div class="head"><h2>{{ items ? 'Zu Album hinzufügen' : 'In welches Album?' }}</h2><button class="iconbtn" aria-label="Schließen" @click="emit('close')"><Icon name="close" /></button></div>
      <button class="line" @click="create"><span class="pic"><Icon name="plus" /></span><b>Neues Album</b></button>
      <button v-if="!items" class="line" @click="emit('done', null)"><span class="pic"><Icon name="photo" /></span><b>Kein Album</b></button>
      <button v-for="a in albums" :key="a.id" class="line" @click="choose(a)">
        <span class="pic"><img v-if="a.cover" :src="thumbUrl(a.cover)" alt="" /><Icon v-else name="album" /></span>
        <span class="ellipsis"><b>{{ a.name }}</b><br /><span class="muted">{{ files(a.count) }}</span></span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.head { margin: 0 0 6px; }
.line { display: flex; align-items: center; gap: 14px; width: 100%; padding: 8px 0; text-align: left; }
.pic { width: 52px; height: 52px; border-radius: 9px; background: var(--page); display: grid; place-items: center; overflow: hidden; flex: none; }
.pic img { width: 100%; height: 100%; object-fit: cover; }
</style>
