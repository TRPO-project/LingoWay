import { readFileSync, mkdirSync, writeFileSync } from 'node:fs';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { dirname, join, posix } from 'node:path';
import MarkdownIt from 'markdown-it';
import hljs from 'highlight.js';
import { renderMermaidSVG } from 'beautiful-mermaid';
import { downloads, embedded, githubPages, publicUrl, repo } from './pages.js';
import { article, icon, layout, overview } from './layout.js';

const dir = dirname(fileURLToPath(import.meta.url));
const root = join(dir, '../..');
const fontDir = join(dir, '../node_modules/@fontsource-variable/inter');
const escape = MarkdownIt().utils.escapeHtml;

// Пути внутри документации ведут на страницы сайта. Для исходников используем
// дерево main, так что сайт не требует ни копии репозитория, ни доступа к .env.
function rewrite(url, file, { base, pages }) {
  if (url.startsWith('#')) return url;
  if (url.startsWith(publicUrl)) return base + url.slice(publicUrl.length);
  if (/^https?:/.test(url)) {
    const absolute = new URL(url);
    if (absolute.origin === 'http://127.0.0.1:5173') {
      const path = absolute.pathname + absolute.search + absolute.hash;
      return path.startsWith(embedded.base) ? base + path.slice(embedded.base.length) : path;
    }
    return url;
  }
  const [link, hash] = url.split('#');
  const path = posix.normalize(posix.join(posix.dirname(file), decodeURIComponent(link)));
  const target = pages.find(p => p.file === path);
  const suffix = hash ? '#' + hash : '';
  if (target) return target.href + suffix;
  if (downloads.includes(path)) return base + posix.relative('docs', path) + suffix;
  if (path.endsWith('.md')) throw new Error(`Добавьте ${path} в docs-site/pages.js`);
  const name = posix.basename(path);
  const isFile = name === 'Dockerfile' || name.includes('.');
  return `${repo}/${isFile ? 'blob' : 'tree'}/main/${path}${suffix}`;
}

function renderPage(page, assets, index, site) {
  const md = new MarkdownIt({ html: false });
  const toc = [];
  const tokens = md.parse(readFileSync(join(root, page.file), 'utf8'), {});
  const anchors = new Set();
  let section;
  let diagrams = 0;
  for (const [i, token] of tokens.entries()) {
    if (token.type === 'heading_open') {
      const inline = tokens[i + 1];
      const title = inline.children.map(child => child.content).join('');
      const base = title.toLowerCase().trim().replace(/[^\p{L}\p{N}_ -]/gu, '').replaceAll(' ', '-');
      let id = base;
      for (let n = 1; anchors.has(id); n++) id = base + '-' + n;
      token.attrSet('id', id);
      anchors.add(id);
      if (token.tag === 'h2') toc.push({ id, name: escape(title) });
      if (token.tag === 'h1' && page.slug === 'start') inline.children[0].content = page.name;
      section = { page: page.name, title: token.tag === 'h1' ? page.name : title,
        href: page.href + (token.tag === 'h1' ? '' : '#' + id), text: '' };
      index.push(section);
    }
    let localRoute;
    for (const [position, child] of (token.children ?? []).entries()) {
      if (child.type === 'link_open') {
        const href = rewrite(child.attrGet('href'), page.file, site);
        // На Pages маршруты приложения поясняем в тексте. Они существуют
        // только при локальном запуске и не должны вести на 404 в github.io.
        if (site.standalone && href.startsWith('/') && !href.startsWith(site.base)) {
          localRoute = href;
          child.type = 'text';
          child.content = '';
        } else {
          child.attrSet('href', href);
        }
      } else if (child.type === 'link_close' && localRoute) {
        child.type = 'text';
        child.content = localRoute === '/' || token.children[position - 1].content === localRoute
          ? '' : ' (' + localRoute + ')';
        localRoute = undefined;
      }
      if (section && tokens[i - 1]?.type !== 'heading_open' && ['text', 'code_inline'].includes(child.type)) {
        section.text += child.content + ' ';
      }
    }
    if (section && token.type === 'fence') section.text += token.content + ' ';
  }
  md.renderer.rules.table_open = () => '<div class="table-wrap" tabindex="0"><table>';
  md.renderer.rules.table_close = () => '</table></div>';
  md.renderer.rules.fence = (items, i) => {
    const { info, content } = items[i];
    const lang = info.trim().split(/\s+/)[0];
    if (lang === 'mermaid') {
      const url = `${page.href}diagram-${++diagrams}.svg`;
      const svg = renderMermaidSVG(content.trim().replace(/^flowchart LR/, 'flowchart TD'), {
        font: 'Arial', bg: '#f8faff', fg: '#23335b', accent: '#4b56df',
      });
      assets.set(url, svg.replace(/@import url\([^)]*\);/g, ''));
      return `<figure><a href="${url}" target="_blank" rel="noopener"><div class="diagram"><img src="${url}" alt="Диаграмма раздела ${page.name}"></div><span>Открыть схему в полном размере ${icon('external',15)}</span></a></figure>`;
    }
    const source = content.trimEnd();
    const code = lang && hljs.getLanguage(lang)
      ? hljs.highlight(source, { language: lang }).value : escape(source);
    return `<div class="code"><div><span>${escape(lang || 'text')}</span><button type="button" class="copy">${icon('copy',15)}<span>Скопировать</span></button></div><pre tabindex="0"><code>${code}</code></pre></div>`;
  };
  return article(page, md.renderer.render(tokens, md.options, {}), toc, site);
}

// Dev-сервер и статическая сборка используют одни и те же документы и адреса.
export function buildSite(site = embedded) {
  const { base, pages } = site;
  const assets = new Map();
  const index = [];
  for (const page of pages) {
    const body = page.file ? renderPage(page, assets, index, site) : overview(site);
    assets.set(page.href + 'index.html', layout(page, body, site));
  }
  for (const entry of index) entry.text = entry.text.replace(/\s+/g, ' ').replace(/ ([.,)])/g, '$1').trim();
  assets.set(base + 'search.json', JSON.stringify(index));
  for (const file of downloads) assets.set(base + posix.relative('docs', file), readFileSync(join(root, file)));
  for (const file of ['site.js', 'site.css', 'mark.svg', 'art.svg']) {
    assets.set(base + file, readFileSync(join(dir, file)));
  }
  for (const language of ['latin', 'cyrillic']) {
    assets.set(`${base}${language}.woff2`, readFileSync(join(fontDir, 'files', `inter-${language}-wght-normal.woff2`)));
  }
  assets.set(base + 'LICENSE-inter.txt', readFileSync(join(fontDir, 'LICENSE')));
  return assets;
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  const site = process.argv.includes('--pages') ? githubPages : embedded;
  for (const [url, contents] of buildSite(site)) {
    const out = join(dir, '../dist', url);
    mkdirSync(dirname(out), { recursive: true });
    writeFileSync(out, contents);
  }
  console.info(`Документация LingoWay • ${site.pages.length} страниц в dist${site.base}`);
}
