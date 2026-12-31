import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
import { resolve } from 'node:path';
import { renameSync } from 'node:fs';
const output = process.env.OZON_ADMIN_OUT_DIR ? resolve(process.env.OZON_ADMIN_OUT_DIR) : resolve(import.meta.dirname, '../backend/internal/admin/webdist');
export default defineConfig({
  plugins: [vue(), { name: 'admin-index', closeBundle() { renameSync(resolve(output, 'admin.html'), resolve(output, 'index.html')); } }],
  build: { outDir: output, emptyOutDir: true, rollupOptions: { input: resolve(import.meta.dirname, 'admin.html') }, chunkSizeWarningLimit: 1500 },
});
