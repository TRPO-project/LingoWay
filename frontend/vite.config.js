import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// Браузер отправляет запросы на /api. Адрес бэкенда нужен только прокси Vite.
const proxy = { '/api': process.env.API_PROXY_TARGET || 'http://127.0.0.1:8080' };
// В Docker на Windows изменения файлов на bind mount могут не доходить событиями.
// Включаем опрос только когда его явно просит окружение.
const watch = process.env.CHOKIDAR_USEPOLLING === 'true' ? { usePolling: true } : undefined;

export default defineConfig({
  plugins: [react()],
  server: { host: '127.0.0.1', port: 5173, strictPort: true, proxy, watch },
  preview: { host: '127.0.0.1', port: 5173, strictPort: true, proxy },
});
