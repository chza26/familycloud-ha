<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { question, settle } from '../ui'

const field = ref<HTMLInputElement>()
const ok = ref<HTMLButtonElement>()
watch(() => question.q, async (q) => {
  if (!q) return
  await nextTick()
  if (q.input !== undefined) field.value?.focus()
  else ok.value?.focus()
})
</script>

<template>
  <div v-if="question.q" class="sheet top" role="alertdialog" aria-modal="true" :aria-label="question.q.title" @click.self="settle(false)" @keydown.esc.stop="settle(false)">
    <div>
      <form class="stack" @submit.prevent="settle(true)">
        <h2>{{ question.q.title }}</h2>
        <p v-if="question.q.text">{{ question.q.text }}</p>
        <label v-if="question.q.input !== undefined" class="field">{{ question.q.label }}<input ref="field" v-model="question.value" maxlength="80" required /></label>
        <div class="two"><button type="button" class="btn plain" @click="settle(false)">Abbrechen</button><button ref="ok" class="btn" :class="{ danger: question.q.danger }">{{ question.q.ok }}</button></div>
      </form>
    </div>
  </div>
</template>

<style scoped>
.top { z-index: 70; }
.two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin-top: 4px; }
.two .btn { padding: 0 8px; }
</style>
