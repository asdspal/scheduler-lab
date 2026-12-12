import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const schedulerApiTarget = process.env.SCHEDULER_API_TARGET || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    proxy: {
      '/scheduler': {
        target: schedulerApiTarget,
      },
    },
  },
})
