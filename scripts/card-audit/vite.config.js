// The page of scripts/card-audit.mjs, apart from the app's own build.
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  root: import.meta.dirname,
  base: './',
  plugins: [vue()],
  build: { target: 'es2022', emptyOutDir: false },
})
