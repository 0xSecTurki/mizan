import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  base: './',
  plugins: [react(), tailwindcss()],
  optimizeDeps: { exclude: ['brotli-wasm', '@bokuweb/zstd-wasm'] },
  build: { target: 'es2022' },
})
