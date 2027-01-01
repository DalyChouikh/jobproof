import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  // To work on the page: run "jobproof web --link", then JOBPROOF=http://127.0.0.1:PORT npm run dev
  const target = loadEnv(mode, '.', 'JOBPROOF').JOBPROOF
  return {
    plugins: [react()],
    base: './',
    build: {
      outDir: '../internal/web/page',
      emptyOutDir: true,
      modulePreload: false,
      rolldownOptions: {
        // Names that stay the same, because the built page is part of the repository.
        output: { codeSplitting: false, entryFileNames: 'app.js', assetFileNames: '[name][extname]' },
      },
    },
    server: {
      proxy: target ? { '/api': { target, headers: { host: new URL(target).host, origin: target } } } : undefined,
    },
  }
})
