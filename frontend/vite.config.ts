import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
export default defineConfig({
  plugins: [vue(), {
    name: 'admin-entry',
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        const path = req.url?.split('?')[0] || '';
        if (req.headers.accept?.includes('text/html') && /^\/(admin|distributor)(\/|$)/.test(path)) {
          req.url = '/admin.html';
        }
        next();
      });
    },
  }],
  server: {
    host: '127.0.0.1',
    proxy: {
      '/api.': 'http://127.0.0.1:8080',
      '/files/': 'http://127.0.0.1:8080',
      // Keep the browser host for the admin service's same-origin check.
      '/admin.api.': { target: 'http://127.0.0.1:8081', changeOrigin: false },
    },
  },
  build: { outDir: '../backend/internal/httpapi/webdist', emptyOutDir: true, chunkSizeWarningLimit: 1500 },
});
