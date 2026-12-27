<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { call, downloadItems, thumbUrl, type Album, type Item, type Me } from '../api'
import { clock, dayName, files } from '../format'
import { ask, oops, say } from '../ui'
import { arrived } from '../uploader'
import AlbumPicker from './AlbumPicker.vue'
import Icon from './Icon.vue'
import Viewer from './Viewer.vue'

const props = defineProps<{ me: Me; album?: Album; trash?: boolean }>()
const emit = defineEmits<{ changed: [] }>()

const items = ref<Item[]>([])
const next = ref('')
const owner = ref('')
const loading = ref(true)
const failed = ref('')
const selecting = ref(false)
const picked = ref(new Set<string>())
const viewing = ref(-1)
const picking = ref<Item[] | null>(null)
const end = ref<HTMLElement>()
let turn = 0

const people = computed(() => Object.fromEntries(props.me.people.map((p) => [p.id, p.name])))
const chosen = computed(() => items.value.filter((i) => picked.value.has(i.id)))
const allMine = computed(() => chosen.value.every((i) => i.mine))
const days = computed(() => {
  const out: { name: string; items: { item: Item; n: number }[] }[] = []
  items.value.forEach((item, n) => {
    const name = props.trash ? '' : dayName(item.takenAt)
    if (out[out.length - 1]?.name !== name) out.push({ name, items: [] })
    out[out.length - 1].items.push({ item, n })
  })
  return out
})

async function load(more = false) {
  const mine = ++turn
  loading.value = true
  failed.value = ''
  const q = new URLSearchParams()
  if (props.trash) q.set('trash', '1')
  if (props.album) q.set('album', props.album.id)
  if (owner.value) q.set('owner', owner.value)
  if (more) q.set('after', next.value)
  try {
    const r = await call<{ items: Item[]; next: string }>('GET', `api/items?${q}`)
    if (mine !== turn) return
    items.value = more ? [...items.value, ...r.items] : r.items
    next.value = r.next
  } catch (e) {
    if (mine === turn) failed.value = (e as Error).message
  }
  if (mine === turn) loading.value = false
}

let watcher: IntersectionObserver
const visible = () => {
  if (document.visibilityState === 'visible' && viewing.value < 0 && !selecting.value && window.scrollY < 400) void load()
}
onMounted(() => {
  void load()
  watcher = new IntersectionObserver((e) => { if (e[0].isIntersecting && next.value && !loading.value) void load(true) }, { rootMargin: '1200px' })
  watcher.observe(end.value!)
  document.addEventListener('visibilitychange', visible)
})
onBeforeUnmount(() => {
  watcher.disconnect()
  document.removeEventListener('visibilitychange', visible)
})
// The observer only reports changes; keep going if the end is still in view.
watch(loading, (l) => { if (!l && next.value) { watcher.unobserve(end.value!); watcher.observe(end.value!) } })
watch(owner, () => { stop(); void load() })
watch(arrived, visible)

function stop() {
  selecting.value = false
  picked.value = new Set()
}
function tap(item: Item, n: number) {
  if (!selecting.value) return (viewing.value = n)
  const s = new Set(picked.value)
  if (!s.delete(item.id)) s.add(item.id)
  picked.value = s
}
function drop(ids: Set<string>) {
  items.value = items.value.filter((i) => !ids.has(i.id))
  if (viewing.value >= items.value.length) viewing.value = items.value.length - 1
  stop()
  emit('changed')
}

async function act(path: string, list: Item[], done: string) {
  try {
    const own = list.filter((i) => i.mine)
    const r = await call<{ done: number }>('POST', path, { ids: own.map((i) => i.id) })
    drop(new Set(own.map((i) => i.id)))
    say(`${files(r.done)} ${done}`)
  } catch (e) {
    oops(e)
    void load()
  }
}
async function remove(list: Item[]) {
  if (props.trash) {
    const ok = await ask({ title: `${files(list.length)} endgültig löschen?`, text: 'Das lässt sich nicht rückgängig machen.', ok: 'Endgültig löschen', danger: true })
    if (ok !== null) await act('api/items/purge', list, 'gelöscht')
    return
  }
  const ok = await ask({ title: `${files(list.length)} löschen?`, text: `Du findest sie noch ${props.me.trashDays} Tage im Papierkorb.`, ok: 'Löschen', danger: true })
  if (ok !== null) await act('api/items/trash', list, 'in den Papierkorb gelegt')
}
async function outOfAlbum(list: Item[]) {
  try {
    await call('POST', `api/albums/${props.album!.id}/items`, { ids: list.map((i) => i.id), remove: true })
    drop(new Set(list.map((i) => i.id)))
    say('Aus dem Album genommen')
  } catch (e) { oops(e) }
}
async function save(list: Item[]) {
  try { await downloadItems(list) } catch (e) { oops(e) }
}
</script>

<template>
  <div class="tools">
    <div v-if="!trash && !album && me.people.length > 1" class="chips" role="group" aria-label="Nach Person filtern">
      <button :class="{ on: !owner }" @click="owner = ''">Alle</button>
      <button v-for="p in me.people" :key="p.id" :class="{ on: owner === p.id }" @click="owner = p.id">{{ p.name }}</button>
    </div>
    <button v-if="items.length" class="textbtn" @click="selecting ? stop() : (selecting = true)">{{ selecting ? 'Fertig' : 'Auswählen' }}</button>
  </div>

  <section v-for="d in days" :key="d.name">
    <h2 v-if="d.name">{{ d.name }}</h2>
    <div class="grid">
      <button v-for="{ item, n } in d.items" :key="item.id" :class="{ picked: picked.has(item.id) }" :aria-pressed="selecting ? picked.has(item.id) : undefined"
        :aria-label="`${item.kind === 'video' ? 'Video' : 'Foto'} von ${people[item.owner] ?? 'unbekannt'}, ${dayName(item.takenAt)}`" @click="tap(item, n)">
        <img :src="thumbUrl(item.id)" alt="" loading="lazy" decoding="async" @error="($event.target as HTMLElement).style.visibility = 'hidden'" />
        <span v-if="item.kind === 'video' && !trash" class="badge">{{ clock(item.duration) }}</span>
        <span v-if="trash" class="badge left">noch {{ item.daysLeft }} {{ item.daysLeft === 1 ? 'Tag' : 'Tage' }}</span>
        <span v-if="selecting" class="tick"><Icon v-if="picked.has(item.id)" name="check" /></span>
      </button>
    </div>
  </section>

  <p v-if="failed" class="notice row"><span class="grow">{{ failed }}</span><button class="textbtn" @click="load()">Neu laden</button></p>
  <div v-else-if="!loading && !items.length" class="empty"><slot><Icon name="photo" /><h2>Noch keine Fotos</h2></slot></div>
  <div ref="end" class="end muted">{{ loading ? 'Lädt …' : '' }}</div>

  <div v-if="selecting" class="actions" role="toolbar" aria-label="Aktionen für die Auswahl">
    <strong>{{ chosen.length ? files(chosen.length) : 'Fotos antippen' }}</strong>
    <template v-if="trash">
      <button :disabled="!chosen.length" @click="act('api/items/restore', chosen, 'wiederhergestellt')"><Icon name="restore" />Zurückholen</button>
      <button :disabled="!chosen.length" @click="remove(chosen)"><Icon name="trash" />Löschen</button>
    </template>
    <template v-else>
      <button :disabled="!chosen.length" @click="picking = chosen"><Icon name="album" />Album</button>
      <button :disabled="!chosen.length" @click="save(chosen)"><Icon name="down" />Laden</button>
      <button v-if="album" :disabled="!chosen.length" @click="outOfAlbum(chosen)"><Icon name="close" />Entfernen</button>
      <button :disabled="!chosen.length || !allMine" :title="allMine ? '' : 'Du kannst nur eigene Fotos löschen'" @click="remove(chosen)"><Icon name="trash" />Löschen</button>
    </template>
  </div>

  <Viewer v-if="viewing >= 0 && items[viewing]" :items="items" :at="viewing" :people="people" :trash="trash" @move="viewing = $event" @close="viewing = -1"
    @near-end="next && !loading && load(true)" @album="picking = [$event]" @save="save([$event])" @remove="remove([$event])" @restore="act('api/items/restore', [$event], 'wiederhergestellt')" />
  <AlbumPicker v-if="picking" :items="picking" @close="picking = null" @done="picking = null; stop(); emit('changed')" />
</template>

<style scoped>
.tools { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; min-height: 0; }
.tools .textbtn { margin-left: auto; flex: none; }
.chips { display: flex; gap: 8px; overflow-x: auto; scrollbar-width: none; margin-left: -16px; padding: 2px 0 2px 16px; min-width: 0; }
.chips button { flex: none; min-height: 40px; padding: 0 15px; border-radius: 9px; background: var(--card); font-weight: 600; font-size: 14px; }
.chips .on { background: var(--ink); color: #fff; }
section { margin-bottom: 20px; }
section h2 { margin-bottom: 9px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(max(108px, min(28vw, 170px)), 1fr)); gap: 3px; margin: 0 -16px; }
.grid button { position: relative; aspect-ratio: 1; background: var(--line); overflow: hidden; }
.grid button:focus-visible { outline-offset: -3px; }
.grid img { width: 100%; height: 100%; object-fit: cover; display: block; }
.picked img { transform: scale(.86); border-radius: 8px; }
.badge { position: absolute; right: 6px; bottom: 6px; background: #151630d0; color: #fff; font-size: 12px; font-weight: 700; border-radius: 4px; padding: 1px 6px; }
.badge.left { right: auto; left: 6px; }
.tick { position: absolute; top: 7px; right: 7px; width: 26px; height: 26px; border-radius: 50%; border: 2px solid #fff; background: #15163060; color: #fff; display: grid; place-items: center; }
.picked .tick { background: var(--green); }
.tick .i { width: 16px; height: 16px; stroke-width: 3; }
.end { min-height: 30px; text-align: center; }
.actions { position: fixed; z-index: 30; inset: auto 0 0; height: var(--bar); padding: 0 8px env(safe-area-inset-bottom) 16px; background: var(--ink); color: #fff; display: flex; align-items: center; gap: 2px; }
.actions strong { flex: 1; font-size: 14px; line-height: 1.2; }
.actions button { display: flex; flex-direction: column; align-items: center; gap: 2px; font-size: 11px; font-weight: 600; min-width: 62px; padding: 8px 2px; }
@media (min-width: 900px) { .grid { margin: 0; gap: 6px; } .grid button { border-radius: 8px; } .chips { margin: 0; padding: 3px; } .actions { left: 220px; padding: 0 32px; } }
</style>
