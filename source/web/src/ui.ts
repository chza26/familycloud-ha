import { reactive, ref } from 'vue'

// ---- navigation: #fotos, #album/<id> … (the phone's back gesture works) ----
export const route = ref(location.hash.slice(1))
window.addEventListener('hashchange', () => (route.value = location.hash.slice(1)))
export function go(to: string) {
  if (route.value === to) window.scrollTo({ top: 0, behavior: 'smooth' })
  else {
    location.hash = to
    window.scrollTo(0, 0)
  }
}

// ---- short messages ----
export const toast = reactive({ text: '', bad: false })
let timer = 0
export function say(text: string, bad = false) {
  toast.text = text
  toast.bad = bad
  clearTimeout(timer)
  timer = window.setTimeout(() => (toast.text = ''), bad ? 7000 : 3500)
}
export const oops = (e: unknown) => say(e instanceof Error ? e.message : String(e), true)

// ---- questions ----
interface Question { title: string; text?: string; ok: string; danger?: boolean; input?: string; label?: string }
export const question = reactive<{ q: Question | null; value: string }>({ q: null, value: '' })
let answer: (v: string | null) => void = () => {}
/** Resolves to the text entered ("" without input field) or null if cancelled. */
export function ask(q: Question): Promise<string | null> {
  question.q = q
  question.value = q.input ?? ''
  return new Promise((r) => (answer = r))
}
export function settle(ok: boolean) {
  const v = question.value
  question.q = null
  answer(ok ? v : null)
}

/** The Clipboard API is missing over plain HTTP, so there is a fallback. */
export async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const t = document.createElement('textarea')
    t.value = text
    t.style.cssText = 'position:fixed;opacity:0'
    document.body.append(t)
    t.select()
    document.execCommand('copy')
    t.remove()
  }
  say('Kopiert')
}
