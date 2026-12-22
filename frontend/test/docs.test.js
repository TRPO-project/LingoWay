import test from 'node:test';
import assert from 'node:assert/strict';
import { statSync } from 'node:fs';
import { JSDOM } from 'jsdom';
import { buildSite } from '../docs-site/build.js';
import { pages, repo } from '../docs-site/pages.js';

const site = buildSite();
const origin = 'http://localhost';
const index = JSON.parse(site.get('/docs/search.json'));

test('Страницы документации, ссылки на исходники, оглавления и поисковый индекс согласованы', () => {
  const anchors = new Map();
  const links = new Set(index.map(item => new URL(item.href, origin).href));
  for (const { href } of pages) {
    const html = site.get(href + 'index.html');
    assert.ok(html, href);
    const { document } = new JSDOM(html).window;
    assert.equal(document.querySelectorAll('main h1').length, 1, href);
    assert.equal(document.querySelector('#sidebar [aria-current]')?.getAttribute('href'), href);
    assert.equal(document.querySelectorAll('#sidebar section a').length, pages.length);
    const ids = [...document.querySelectorAll('[id]')].map(element => element.id);
    assert.equal(ids.length, new Set(ids).size, href);
    anchors.set(href, new Set(ids));
    for (const element of document.querySelectorAll('[href],[src]')) {
      const url = element.getAttribute('href') ?? element.getAttribute('src');
      links.add(new URL(url, origin + href).href);
    }
    for (const p of document.querySelectorAll('article p')) {
      assert.doesNotMatch(p.textContent, /\|\s*---+\s*\|/, 'Нераспознанная таблица на ' + href);
    }
  }
  for (const link of links) {
    const url = new URL(link);
    if (link.startsWith(repo + '/blob/main/') || link.startsWith(repo + '/tree/main/')) {
      const path = link.split('/main/')[1].split('#')[0];
      const source = statSync(new URL('../../' + path, import.meta.url));
      assert.equal(source.isFile(), link.startsWith(repo + '/blob/'), link);
    }
    if (url.origin !== origin || !url.pathname.startsWith('/docs/')) continue;
    if (!anchors.has(url.pathname)) {
      assert.ok(site.has(url.pathname), link);
    } else if (url.hash) {
      assert.ok(anchors.get(url.pathname).has(decodeURIComponent(url.hash.slice(1))), link);
    }
  }
});

test('Поиск по русским заголовкам ведёт к инструкции о фоновой генерации', async () => {
  const { window } = new JSDOM(site.get('/docs/index.html'), { url: origin + '/docs/', runScripts: 'outside-only' });
  const { document } = window;
  try {
    window.fetch = async path => ({ ok: site.has(path), json: async () => JSON.parse(site.get(path)) });
    window.HTMLElement.prototype.scrollIntoView = () => {};
    document.querySelector('#finder').showModal = function () { this.open = true; };
    window.eval(site.get('/docs/site.js').toString());
    await document.querySelector('#search').onclick();
    const input = document.querySelector('#query');
    input.value = 'ФОНОВАЯ генерация';
    input.dispatchEvent(new window.Event('input'));
    assert.equal(document.querySelector('#results .highlight')?.getAttribute('href'), '/docs/generation/#фоновая-генерация');
    input.value = 'zzzzzzz';
    input.dispatchEvent(new window.Event('input'));
    assert.equal(document.querySelectorAll('#results a').length, 0);
  } finally {
    window.close();
  }
});
