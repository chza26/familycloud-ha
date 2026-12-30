<script setup lang="ts">
import { computed } from 'vue'
import type { Overview } from '../api'
import { almostFull, bytes } from '../format'
import { go } from '../ui'

const props = defineProps<{ nas: Overview['nas']; link?: boolean }>()
const used = computed(() => props.nas.total - props.nas.free)
const low = computed(() => props.nas.online && !props.nas.spaceUnknown && almostFull(props.nas.total, props.nas.free))
</script>

<template>
  <div class="card">
    <template v-if="!nas.configured">
      <h2>Wo sollen die Fotos liegen?</h2>
      <p class="muted sp">Wähle zuerst den Ordner auf deinem NAS. Vorher kann niemand etwas hochladen.</p>
      <button v-if="link" class="btn small" @click="go('speicher')">NAS-Ordner wählen</button>
    </template>
    <template v-else>
      <div class="top"><h2>NAS</h2><b :class="nas.online ? 'good' : 'bad'">{{ nas.online ? 'Verbunden' : 'Nicht erreichbar' }}</b></div>
      <p class="muted path">{{ nas.root }}</p>
      <p v-if="nas.online && nas.spaceUnknown" class="sp">Freier Platz unbekannt. Das NAS meldet hier nur die Größe eines anderen Speichers ({{ bytes(nas.total) }}). Hochladen geht trotzdem. Den echten Stand siehst du in der FRITZ!Box unter Heimnetz → USB / Speicher.</p>
      <template v-else-if="nas.online">
        <div class="meter" :class="{ full: low }"><i :style="{ width: `${(used / nas.total) * 100}%` }" /></div>
        <div class="top"><b>{{ bytes(used) }} belegt</b><span class="muted">{{ bytes(nas.free) }} frei von {{ bytes(nas.total) }}</span></div>
        <p v-if="low" class="bad sp"><b>Der Speicher ist fast voll.</b></p>
      </template>
      <p v-else class="sp">{{ nas.error }}. Ist die FRITZ!Box an und das NAS in Home Assistant unter Einstellungen → System → Speicher verbunden?</p>
    </template>
  </div>
</template>

<style scoped>
.top { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; }
.path { overflow-wrap: anywhere; }
.meter { height: 12px; border-radius: 6px; margin: 14px 0 8px; } .meter > i { border-radius: 6px; }
.sp { margin: 8px 0; }
</style>
