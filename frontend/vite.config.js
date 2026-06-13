import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [svelte()],
  server: {
    port: 7651,
    proxy: {
      '/api': 'http://localhost:8080',
      '/i': 'http://localhost:8080'
    }
  }
});
