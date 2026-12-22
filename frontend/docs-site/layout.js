import { categories, guides, repo, shortcuts } from './pages.js';

const shapes = {
  home: '<path d="M3 10 12 3l9 7v9a2 2 0 0 1-2 2h-4v-7H9v7H5a2 2 0 0 1-2-2z"/>',
  rocket: '<path d="M8 16c4 0 13-4 13-13-9 0-13 9-13 13ZM9 11H3l4-4 6-1m0 9v6l4-4 1-6M6 17c-2 0-3 2-3 4 2 0 4-1 4-3"/><circle cx="15.5" cy="8.5" r="1.5"/>',
  layers: '<path d="m2 7 10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5"/>',
  book: '<path d="M12 6Q8 3 2 5v15q6-2 10 1 4-3 10-1V5q-6-2-10 1v15"/>',
  layout: '<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M2 9h20M8 9v11"/>',
  server: '<rect x="2" y="3" width="20" height="7" rx="2"/><rect x="2" y="14" width="20" height="7" rx="2"/><path d="M6 6.5h.2M6 17.5h.2M15 6.5h3M15 17.5h3"/>',
  db: '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14a9 3 0 0 0 18 0V5M3 12a9 3 0 0 0 18 0"/>',
  box: '<path d="m3 7 9-5 9 5v10l-9 5-9-5zM3 7l9 5 9-5m-9 5v10M7.5 4.5l9 5"/>',
  spark: '<path d="M10 4q.8 8.3 8 9-7.2.7-8 9-.8-8.3-8-9 7.2-.7 8-9ZM19 2v6m-3-3h6m-2 12v4m-2-2h4"/>',
  checks: '<path d="m2 6 2 2 4-4m-6 9 2 2 4-4m-6 9 2 2 4-4M12 6h10M12 13h10M12 20h10"/>',
  code: '<path d="m7 7-5 5 5 5m10-10 5 5-5 5M14 3l-4 18"/>',
  file: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zm0 0v6h6M8 13h8m-8 4h6"/>',
  right: '<path d="M4 12h16m-7-7 7 7-7 7"/>',
  external: '<path d="m6 18 12-12M6 6h12v12"/>',
  search: '<circle cx="10.5" cy="10.5" r="7.5"/><path d="m16 16 5 5"/>',
  github: '<path fill="currentColor" stroke="none" d="M12 1a11 11 0 0 0-3.48 21.44c.55.1.75-.24.75-.53v-2.06c-3.06.67-3.7-1.3-3.7-1.3-.5-1.26-1.22-1.6-1.22-1.6-1-.68.08-.67.08-.67 1.1.08 1.68 1.13 1.68 1.13.98 1.68 2.57 1.2 3.2.92.1-.71.39-1.2.7-1.47-2.44-.28-5-1.22-5-5.44 0-1.2.43-2.18 1.13-2.95-.11-.28-.49-1.4.11-2.91 0 0 .93-.3 3.03 1.12a10.5 10.5 0 0 1 5.51 0c2.1-1.42 3.02-1.12 3.02-1.12.61 1.5.23 2.63.12 2.91.71.77 1.13 1.75 1.13 2.95 0 4.23-2.57 5.16-5.02 5.43.4.35.75 1.02.75 2.06v3c0 .29.2.64.76.53A11 11 0 0 0 12 1z"/>',
  menu: '<path d="M3 6h18M3 12h18M3 18h18"/>',
  close: '<path d="M6 6l12 12M18 6 6 18"/>',
  moon: '<path d="M20.9 13A9 9 0 0 1 11 3.1a9 9 0 1 0 9.9 9.9Z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1"/>',
  copy: '<rect x="8" y="8" width="13" height="13" rx="2"/><path d="M15 5V4a1 1 0 0 0-1-1H5a2 2 0 0 0-2 2v9a1 1 0 0 0 1 1h1"/>',
};

export function icon(name, size = 18) {
  return `<svg class="icon i-${name}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${shapes[name]}</svg>`;
}
function sidebar(active, { pageFor, standalone }) {
  return `<aside id="sidebar"><nav aria-label="Документация">
    ${categories.map(([label, entries]) => `<section><h2>${label}</h2>
      ${entries.map(([slug, name, symbol]) => `<a href="${pageFor(slug).href}"${slug === active ? ' aria-current="page"' : ''}>${icon(symbol)}${name}</a>`).join('')}
    </section>`).join('')}
    ${standalone
      ? `<a class="to-app" href="${pageFor('start').href}#быстрый-запуск-в-docker">Запустить локально ${icon('rocket',16)}</a>`
      : `<a class="to-app" href="/" target="_blank" rel="noopener">Открыть LingoWay ${icon('external',16)}</a>`}
  </nav></aside>`;
}

export function overview({ base, pageFor }) {
  return `<main id="main" class="overview">
    <div class="hero">
      <div>
        <h1>Документация<br><span>LingoWay</span></h1>
        <p>Как запустить платформу, разобраться в коде и&nbsp;создать урок английского с помощью ИИ.</p>
        <div class="actions">
          <a class="primary" href="${pageFor('start').href}">Быстрый старт ${icon('right')}</a>
          <a href="${pageFor('lesson').href}">${icon('spark')} Первый урок</a>
        </div>
      </div>
      <img src="${base}art.svg" width="450" height="344" alt="">
    </div>
    <section class="library">
      <h2>Разделы документации</h2>
      <div class="grid">${guides.map(([slug, description, color]) => {
        const { href, icon: symbol, name } = pageFor(slug);
        return `<a class="card ${color}" href="${href}"><span>${icon(symbol,22)}</span>${icon('right')}
          <h3>${name}</h3><p>${description}</p></a>`;
      }).join('')}</div>
    </section>
    <section class="quick"><h2>Частые вопросы</h2>
      ${shortcuts.map(([slug, anchor, text]) => `<a href="${pageFor(slug).href}#${anchor}">${text} ${icon('right')}</a>`).join('')}
    </section>
  </main>`;
}

export function article(page, content, toc, { base, pages }) {
  const pos = pages.indexOf(page);
  return `<main id="main" class="reader">
    <article>
      <div class="crumb"><a href="${base}">Обзор</a><span>/</span>${page.group}</div>
      <div class="prose">${content}</div>
      <a class="source" href="${repo}/blob/main/${page.file}">${icon('github')} Исходный документ ${icon('external', 14)}</a>
      <nav class="step" aria-label="Соседние разделы">${[-1, 1].map(offset => {
        const next = pages[pos + offset];
        return next ? `<a rel="${offset < 0 ? 'prev' : 'next'}" href="${next.href}"><small>${offset < 0 ? 'Назад' : 'Далее'}</small>${next.name}</a>` : '';
      }).join('')}</nav>
    </article>
    <nav class="toc" aria-label="На этой странице"><h2>На этой странице</h2>${toc.map(({id, name}) => `<a href="#${id}">${name}</a>`).join('')}</nav>
  </main>`;
}

export function layout(page, content, site) {
  const { base } = site;
  const title = page.file ? page.name + ' · LingoWay' : 'Документация LingoWay';
  return `<!doctype html>
<html lang="ru" data-base="${base}"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>${title}</title><link rel="icon" href="${base}mark.svg" type="image/svg+xml">
<script>try{if(localStorage.getItem('lingoway.docs.theme')==='dark')document.documentElement.dataset.theme='dark'}catch{}</script>
<link rel="stylesheet" href="${base}site.css"><script defer src="${base}site.js"></script>
</head><body>
<a class="skip" href="#main">К содержанию</a>
<header><div class="bar">
  <button id="menu" aria-label="Меню разделов" aria-controls="sidebar" aria-expanded="false">${icon('menu',22)}${icon('close',22)}</button>
  <a class="brand" href="${base}"><img src="${base}mark.svg" width="34" height="34" alt="">LingoWay<span>Docs</span></a>
  <button id="search" aria-label="Поиск по документации" aria-haspopup="dialog">${icon('search')}<span>Поиск по документации</span><kbd>Ctrl K</kbd></button>
  <a class="github" href="${repo}" aria-label="LingoWay на GitHub">${icon('github',20)}<span>GitHub</span>${icon('external',15)}</a>
  <button id="theme" aria-label="Тёмная тема">${icon('moon',20)}${icon('sun',20)}</button>
</div></header>
<div id="shade"></div>
<div class="shell">${sidebar(page.slug, site)}${content}</div>
<dialog id="finder" aria-label="Поиск по документации">
  <div class="find-box">${icon('search',21)}<input type="search" id="query" placeholder="Найти раздел, метод API или настройку" aria-label="Поисковый запрос" autofocus autocomplete="off">
    <button id="close" aria-label="Закрыть поиск">${icon('close')}</button>
  </div>
  <div id="results"></div>
  <footer><span aria-live="polite" id="matches"></span><span>↑ ↓ Выбор &nbsp; ↵ Открыть &nbsp; Esc Закрыть</span></footer>
</dialog>
</body></html>`;
}
