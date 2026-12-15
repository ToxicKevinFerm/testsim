import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// base './' so the build loads from the Wails asset server, the dev server and file:// alike.
export default defineConfig({
  base: './',
  plugins: [react()],
})
