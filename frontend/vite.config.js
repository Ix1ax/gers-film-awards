import { copyFile, mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
  plugins: [
    react(),
    {
      name: 'static-panel-entry',
      apply: 'build',
      async writeBundle({ dir }) {
        const panel = resolve(dir, 'panel')
        await mkdir(panel, { recursive: true })
        await copyFile(resolve(dir, 'index.html'), resolve(panel, 'index.html'))
      },
    },
  ],
})

