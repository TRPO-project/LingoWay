// Сайт статический. Скрипт нужен только для поиска, темы и удобства чтения.
const $ = selector => document.querySelector(selector);
const root = document.documentElement;
const menu = $('#menu');
const sidebar = $('#sidebar');
const theme = $('#theme');
const dialog = $('#finder');
const input = $('#query');
const results = $('#results');

theme.setAttribute('aria-pressed', String(root.dataset.theme === 'dark'));
theme.onclick = () => {
  const dark = root.dataset.theme !== 'dark';
  root.dataset.theme = dark ? 'dark' : 'light';
  theme.setAttribute('aria-pressed', String(dark));
  try { localStorage.setItem('lingoway.docs.theme', root.dataset.theme); } catch {}
};

function toggleNavigation(open) {
  menu.setAttribute('aria-expanded', String(open));
  root.classList.toggle('menu-open', open);
  if (open) sidebar.querySelector('[aria-current]')?.focus();
}
menu.onclick = () => toggleNavigation(!root.classList.contains('menu-open'));
$('#shade').onclick = () => toggleNavigation(false);
sidebar.onclick = event => {
  if (event.target.closest('a')) toggleNavigation(false);
};
document.addEventListener('focusin', event => {
  if (!sidebar.contains(event.target) && !menu.contains(event.target)) toggleNavigation(false);
});

for (const button of document.querySelectorAll('.copy')) {
  button.onclick = async () => {
    const label = button.querySelector('span');
    const code = button.closest('.code').querySelector('code');
    try {
      await navigator.clipboard.writeText(code.textContent);
      label.textContent = 'Скопировано';
    } catch {
      const selection = window.getSelection();
      selection.selectAllChildren(code);
      label.textContent = 'Выделено';
    }
    setTimeout(() => { label.textContent = 'Скопировать'; }, 1800);
  };
}

// Активный пункт оглавления соответствует заголовку под фиксированной шапкой.
const sections = Array.from(document.querySelectorAll('.toc a'), link => ({
  link, heading: document.getElementById(decodeURIComponent(link.hash.slice(1))),
}));
function trackSection() {
  const active = sections.findLast(item => item.heading?.getBoundingClientRect().top < 146);
  for (const item of sections) {
    if (item === active) item.link.setAttribute('aria-current', 'location');
    else item.link.removeAttribute('aria-current');
  }
}
if (sections.length) {
  trackSection();
  window.addEventListener('scroll', trackSection, { passive: true });
  window.addEventListener('load', trackSection);
}

let index;
let selected = -1;
const fold = text => text.toLowerCase().replaceAll('ё', 'е');
function selectResult(n) {
  const links = results.querySelectorAll('a');
  if (!links.length) return;
  selected = (n + links.length) % links.length;
  for (const [i, link] of links.entries()) link.classList.toggle('highlight', i === selected);
  links[selected].scrollIntoView({ block: 'nearest' });
}
function search() {
  if (!index) return;
  const terms = fold(input.value).trim().split(/\s+/).filter(Boolean);
  const hits = [];
  for (const item of index) {
    if (!terms.length && (item.href.includes('#') || hits.length === 6)) continue;
    const title = fold(item.title);
    const text = fold(item.text);
    const page = fold(item.page);
    const points = terms.map(term => title.includes(term) ? 10 : page.includes(term) ? 4 : text.includes(term) ? 1 : 0);
    if (points.includes(0)) continue;
    const pos = text.indexOf(terms[0]);
    const start = Math.max(0, pos - 40);
    const snippet = (start ? '…' : '') + item.text.slice(start, start + 125) + (item.text.length > start + 125 ? '…' : '');
    hits.push({ item, snippet, score: points.reduce((a, b) => a + b, 0) });
  }
  hits.sort((a, b) => b.score - a.score);
  results.replaceChildren();
  selected = -1;
  for (const { item, snippet } of hits) {
    const link = document.createElement('a');
    link.href = item.href;
    const path = document.createElement('small');
    path.textContent = item.page;
    const title = document.createElement('strong');
    title.textContent = item.title;
    const body = document.createElement('span');
    body.textContent = snippet;
    if (item.title !== item.page) link.append(path);
    link.append(title, body);
    results.append(link);
  }
  $('#matches').textContent = terms.length ? 'Найдено разделов · ' + hits.length : 'Основные разделы';
  if (!hits.length) results.textContent = 'Ничего не найдено. Попробуйте другое слово или путь API.';
  else selectResult(0);
}

async function openSearch() {
  toggleNavigation(false);
  dialog.showModal();
  input.focus();
  input.select();
  if (!index) {
    results.textContent = 'Загрузка разделов…';
    try {
      const response = await fetch(root.dataset.base + 'search.json');
      if (!response.ok) throw new Error();
      index = await response.json();
    } catch {
      results.textContent = 'Не удалось загрузить поиск. Закройте окно и попробуйте ещё раз.';
      return;
    }
  }
  if (dialog.open) search();
}
$('#search').onclick = openSearch;
$('#close').onclick = () => dialog.close();
results.onclick = event => { if (event.target.closest('a')) dialog.close(); };
input.oninput = search;
document.addEventListener('keydown', event => {
  if ((event.ctrlKey || event.metaKey) && event.code === 'KeyK') {
    event.preventDefault();
    if (!dialog.open) openSearch();
  } else if (event.key === 'Escape' && root.classList.contains('menu-open')) {
    toggleNavigation(false);
    menu.focus();
  } else if (dialog.open && event.target === input) {
    if (['ArrowDown', 'ArrowUp'].includes(event.key)) {
      event.preventDefault();
      selectResult(selected + (event.key === 'ArrowDown' ? 1 : -1));
    } else if (event.key === 'Enter' && !event.isComposing) {
      results.querySelector('.highlight')?.click();
    }
  }
});
