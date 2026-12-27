<script setup lang="ts">
const paths: Record<string, string> = {
  photo: '<rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="9" cy="10" r="1.8"/><path d="m4 18 5.500-5 3.500 3 3-2.500 4.500 4"/>',
  album: '<rect x="3" y="8" width="18" height="12" rx="2.500"/><path d="M6 4.800h12"/>',
  up: '<path d="M12 16V5m-4.500 4.200L12 4.700l4.500 4.500M4 16v2.500A1.500 1.500 0 0 0 5.500 20h13a1.500 1.500 0 0 0 1.500-1.500V16"/>',
  down: '<path d="M12 4.500V15m-4.500-4 4.500 4.500 4.500-4.500M4 16v2.500A1.500 1.500 0 0 0 5.500 20h13a1.500 1.500 0 0 0 1.500-1.500V16"/>',
  trash: '<path d="M4 7h16M9 7V4.500h6V7M6 7l1 13h10l1-13"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  check: '<path d="m5 12.500 4.500 4.500L19 7.500"/>',
  close: '<path d="M6 6l12 12M18 6 6 18"/>',
  back: '<path d="m15 5-7 7 7 7"/>',
  next: '<path d="m9 5 7 7-7 7"/>',
  restore: '<path d="M4 5v5h5M4.500 10a8 8 0 1 1-.4 4"/>',
  users: '<circle cx="9" cy="8" r="3.500"/><path d="M2.500 20c.5-4 3-6 6.500-6s6 2 6.500 6M16 5a3.500 3.500 0 0 1 0 6.500M18 14.500c2 .8 3.200 2.700 3.500 5.500"/>',
  disk: '<rect x="3" y="5" width="18" height="6" rx="2"/><rect x="3" y="13" width="18" height="6" rx="2"/><path d="M7 8h.01M7 16h.01"/>',
  home: '<path d="m4 11 8-7 8 7v9h-5v-6H9v6H4z"/>',
  gear: '<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>',
  video: '<rect x="3" y="6" width="12.500" height="12" rx="2.500"/><path d="m15.500 10.500 5.500-3v9l-5.500-3"/>',
}
defineProps<{ name: string }>()
</script>
<template><svg class="i" viewBox="0 0 24 24" aria-hidden="true" v-html="paths[name]" /></template>
