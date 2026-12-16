/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  server: {
    // Local development: forward API calls to the Go api (go run ./apps/api).
    proxy: { '/v1': 'http://localhost:8080', '/api': 'http://localhost:8080' },
  },
  build: {
    // No source maps in production images: they expose the full source.
    sourcemap: false,
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
  },
})
