import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// Relative asset URLs: the server injects <base href>, so the app also works
// below Home Assistant's ingress path. The build is embedded by Go.
export default defineConfig({
  plugins: [vue()],
  base: './',
  build: { outDir: '../internal/webui/dist', emptyOutDir: true, target: 'safari15' },
})
