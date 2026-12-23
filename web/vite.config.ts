import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vite';

// CSP が default-src 'self' なので、data: URL への埋め込みはしない。
export default defineConfig({
  plugins: [vue()],
  build: { assetsInlineLimit: 0, outDir: 'dist', emptyOutDir: true },
  server: { proxy: Object.fromEntries(['/api', '/ui', '/logos', '/db.php'].map((p) => [p, 'http://127.0.0.1:3000'])) },
});
