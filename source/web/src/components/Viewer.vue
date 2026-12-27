<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { fileUrl, thumbUrl, type Item } from '../api'
import { bytes, when } from '../format'
import Icon from './Icon.vue'

const props = defineProps<{ items: Item[]; at: number; people: Record<string, string>; trash?: boolean }>()
const emit = defineEmits<{ move: [n: number]; close: []; nearEnd: []; album: [i: Item]; save: [i: Item]; remove: [i: Item]; restore: [i: Item] }>()
const item = computed(() => props.items[props.at])
const loaded = ref(false)
const broken = ref(false)
const root = ref<HTMLElement>()

function move(by: number) {
  const n = props.at + by
  if (n >= 0 && n < props.items.length) emit('move', n)
}
watch(() => item.value?.id, () => {
  loaded.value = broken.value = false
  if (props.at > props.items.length - 8) emit('nearEnd')
}, { immediate: true })

const keys = (e: KeyboardEvent) => {
  if (e.key === 'ArrowLeft') move(-1)
  if (e.key === 'ArrowRight') move(1)
  if (e.key === 'Escape') emit('close')
}
let from: Touch | null = null
const down = (e: TouchEvent) => (from = e.touches.length === 1 ? e.touches[0] : null)
function up(e: TouchEvent) {
  if (!from || (window.visualViewport?.scale ?? 1) > 1.05) return
  const x = e.changedTouches[0].clientX - from.clientX
  const y = e.changedTouches[0].clientY - from.clientY
  if (Math.abs(x) > 50 && Math.abs(x) > Math.abs(y) * 1.5) move(x < 0 ? 1 : -1)
  else if (y > 110 && y > Math.abs(x) * 2) emit('close')
  from = null
}
onMounted(() => {
  window.addEventListener('keydown', keys)
  document.body.style.overflow = 'hidden'
  root.value?.focus()
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', keys)
  document.body.style.overflow = ''
})
</script>

<template>
  <div ref="root" class="viewer" role="dialog" aria-modal="true" aria-label="Einzelansicht" tabindex="-1">
    <header>
      <button class="iconbtn" aria-label="Schließen" @click="emit('close')"><Icon name="close" /></button>
      <div><strong>{{ people[item.owner] ?? 'Unbekannt' }}</strong><span>{{ when(item.takenAt) }}, {{ bytes(item.size) }}</span></div>
    </header>
    <div class="stage" @touchstart.passive="down" @touchend.passive="up">
      <video v-if="item.kind === 'video' && !broken" :key="item.id" :src="fileUrl(item.id)" :poster="thumbUrl(item.id)" controls playsinline preload="metadata" @error="broken = true" />
      <template v-else-if="!broken">
        <img v-if="!loaded" class="pre" :src="thumbUrl(item.id)" alt="" />
        <img :key="item.id" :src="fileUrl(item.id)" :alt="`Foto von ${people[item.owner] ?? 'unbekannt'}`" :class="{ hidden: !loaded }" @load="loaded = true" @error="broken = true" />
      </template>
      <p v-else>{{ item.kind === 'video' ? 'Dieses Gerät kann das Video nicht abspielen, oder das NAS ist nicht erreichbar.' : 'Das Foto lässt sich gerade nicht laden. Ist das NAS erreichbar?' }}</p>
      <button v-if="at > 0" class="iconbtn prev" aria-label="Voriges" @click="move(-1)"><Icon name="back" /></button>
      <button v-if="at < items.length - 1" class="iconbtn nxt" aria-label="Nächstes" @click="move(1)"><Icon name="next" /></button>
    </div>
    <footer>
      <template v-if="trash">
        <button @click="emit('restore', item)"><Icon name="restore" />Zurückholen</button>
        <button @click="emit('remove', item)"><Icon name="trash" />Endgültig löschen</button>
      </template>
      <template v-else>
        <button @click="emit('save', item)"><Icon name="down" />Herunterladen</button>
        <button @click="emit('album', item)"><Icon name="album" />In Album</button>
        <button v-if="item.mine" @click="emit('remove', item)"><Icon name="trash" />Löschen</button>
      </template>
    </footer>
  </div>
</template>

<style scoped>
.viewer { position: fixed; z-index: 50; inset: 0; background: #0b0c1a; color: #fff; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; outline: 0; }
header { display: flex; align-items: center; gap: 8px; padding: calc(8px + env(safe-area-inset-top)) 12px 8px; }
header div { display: grid; line-height: 1.3; }
header span { font-size: 13px; color: #c3c4d2; }
.stage { position: relative; display: grid; place-items: center; min-height: 0; }
.stage img, .stage video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
.hidden { opacity: 0; }
.stage p { max-width: 320px; padding: 20px; text-align: center; }
.prev, .nxt { position: absolute; background: #0b0c1a99; display: none; }
.prev { left: 14px; } .nxt { right: 14px; }
@media (hover: hover) { .prev, .nxt { display: grid; } }
footer { display: flex; justify-content: space-around; padding: 8px 12px calc(10px + env(safe-area-inset-bottom)); }
footer button { display: flex; flex-direction: column; align-items: center; gap: 3px; font-size: 12px; font-weight: 600; min-width: 90px; padding: 8px 4px; }
</style>
