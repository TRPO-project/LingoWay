import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';
import { extname } from 'node:path';

// Браузер отправляет запросы на /api. Адрес бэкенда нужен только прокси Vite.
const proxy = { '/api': process.env.API_PROXY_TARGET || 'http://127.0.0.1:8080' };
// В Docker на Windows изменения файлов на bind mount могут не доходить событиями.
// Включаем опрос только когда его явно просит окружение.
const watch = process.env.CHOKIDAR_USEPOLLING === 'true' ? { usePolling: true } : undefined;

// В разработке /docs/ отдаётся из памяти. После изменения документации
// перечитываем Markdown при первом запросе, без сборки всего интерфейса.
const documentation = {
  name: 'lingoway-docs',
  apply: 'serve',
  configureServer(server) {
    const content = ['../README.md', '../docs', '../backend/internal/mocks/README.md', './docs-site']
      .map(path => fileURLToPath(new URL(path, import.meta.url)));
    let output;
    server.watcher.add(content);
    server.watcher.on('all', (_, path) => {
      if (content.some(file => path.startsWith(file))) output = undefined;
    });
    const types = {
      '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.json': 'application/json',
      '.svg': 'image/svg+xml', '.png': 'image/png', '.woff2': 'font/woff2', '.sql': 'text/plain', '.txt': 'text/plain',
    };
    server.middlewares.use(async (req, res, next) => {
      const path = req.url.split('?')[0];
      if (path !== '/docs' && !path.startsWith('/docs/')) return next();
      try {
        const { buildSite } = await import('./docs-site/build.js');
        output ??= buildSite();
        if (output.has(path + '/index.html')) {
          res.writeHead(301, { Location: path + '/' }).end();
          return;
        }
        const file = path.endsWith('/') ? path + 'index.html' : path;
        if (!output.has(file)) {
          res.writeHead(404).end();
          return;
        }
        res.setHeader('Content-Type', types[extname(file)] || 'application/octet-stream');
        res.setHeader('Cache-Control', 'no-cache');
        res.end(output.get(file));
      } catch (error) {
        next(error);
      }
    });
  },
};

export default defineConfig({
  plugins: [react(), documentation],
  server: { host: '127.0.0.1', port: 5173, strictPort: true, proxy, watch },
  preview: { host: '127.0.0.1', port: 5173, strictPort: true, proxy },
});
