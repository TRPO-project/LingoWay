// Поднимаем React Router в памяти без браузера, базы и запросов к провайдеру.
// Только fetch заменён тестовыми ответами. JSX загружает тот же Vite, что и при разработке.
import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { JSDOM } from 'jsdom';
import { act, createElement } from 'react';
import { createServer } from 'vite';

const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/' });
globalThis.window = dom.window;
globalThis.document = window.document;
globalThis.FormData = window.FormData;
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
window.scrollTo = () => {};
window.HTMLElement.prototype.scrollIntoView = () => {};

const { createRoot } = await import('react-dom/client');
const { BrowserRouter } = await import('react-router-dom');
const vite = await createServer({
  server: { middlewareMode: true, hmr: false, watch: null },
  appType: 'custom',
  optimizeDeps: { noDiscovery: true },
});
after(async () => {
  await vite.close();
  window.close();
});
const { default: App } = await vite.ssrLoadModule('/src/App.jsx');
const { AuthProvider } = await vite.ssrLoadModule('/src/auth/AuthContext.jsx');

const user = { id: 15, name: 'Student', role: 'student', level: null };
const session = { token: 'test-token', user };
const topic = { id: 3, name: 'Путешествия', slug: 'travel' };
const singleChoice = {
  id: 27, type: 'vocabulary_gap', question_text: 'Nina ___ a book.',
  content: { format: 'single_choice', options: [{ id: 'a', text: 'borrows' }, { id: 'b', text: 'visits' }] },
};

async function render(t, path, routes, auth = null, stored = {}) {
  window.history.replaceState(null, '', path);
  window.localStorage.clear();
  for (const [key, record] of Object.entries(stored)) window.localStorage.setItem(key, JSON.stringify(record));
  if (auth) window.localStorage.setItem('lingoway.auth', JSON.stringify(auth));
  const unexpected = [];
  const calls = [];
  const responses = {
    'GET /api/me': auth?.user || user,
    'GET /api/topics?limit=100&offset=0': { items: [topic], has_more: false },
    'GET /api/me/topics': { items: [topic], max_topics: 5 },
    'GET /api/health': { status: 'ok' },
    ...routes,
  };
  t.mock.method(globalThis, 'fetch', async (url, options = {}) => {
    const key = (options.method || 'GET') + ' ' + url;
    const body = typeof options.body === 'string' ? JSON.parse(options.body) : options.body;
    calls.push({ key, headers: options.headers, body });
    const value = responses[key];
    if (!value) {
      unexpected.push(key);
      return Response.json({}, { status: 404 });
    }
    if (typeof value === 'function') return value();
    return value instanceof Response ? value.clone() : Response.json(value);
  });
  const root = createRoot(document.querySelector('#root'));
  t.after(async () => {
    await act(() => root.unmount());
    assert.deepEqual(unexpected, []);
  });
  await act(async () => {
    root.render(createElement(BrowserRouter, {}, createElement(AuthProvider, {}, createElement(App))));
  });
  return calls;
}

async function click(selector) {
  const element = document.querySelector(selector);
  assert.ok(element, selector + ' не найден на странице ' + window.location.pathname);
  await act(async () => element.click());
}

async function input(name, value) {
  const element = document.querySelector('input[name="' + name + '"]');
  const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
  await act(async () => {
    setter.call(element, value);
    element.dispatchEvent(new window.Event('input', { bubbles: true }));
  });
}

function generatedLesson() {
  const exercises = Array.from({ length: 8 }, (_, id) => ({ ...singleChoice, id: id + 1 }));
  const review = exercises.map(({ id }) => ({
    exercise_id: id, status: id === 1 ? 'correct' : 'skipped',
    answer_key: { correct_choice_id: 'a' }, explanation: 'Present Simple',
  }));
  return {
    'POST /api/materials': Response.json({ llm_request: { id: 7 } }, {
      status: 202, headers: { Location: '/api/materials/12' },
    }),
    'GET /api/materials/12': {
      id: 12, status: 'ready', level: 'A2', title: 'Library', extracted_text: 'Nina borrows a library book.',
      module_id: 20, module_request_id: 8,
    },
    'POST /api/materials/12/modules': Response.json({ llm_request: { id: 8 } }, {
      status: 202, headers: { Location: '/api/modules/20' },
    }),
    'GET /api/modules/20': { id: 20, status: 'ready', title: 'Library', difficulty: 'A2' },
    'GET /api/modules/20/exercises?limit=20&offset=0': { items: exercises, offset: 0, has_more: false },
    'POST /api/modules/20/results': { items: review },
  };
}

const guestKey = 'lingoway.generation.v1.guest';
const userKey = 'lingoway.generation.v1.user.15';
const acceptedGeneration = {
  key: '642a1023-7210-4593-bcb9-1671b54cb267', materialId: 12, materialRequestId: 7,
  plan: { topic_id: 3, difficulty: 'auto', count: 8, types: ['vocabulary_gap'] },
};

test('Подготовка и генерация продолжаются в профиле. Урок открывается только по нажатию', async t => {
  const replies = generatedLesson();
  const material = Promise.withResolvers();
  const module = Promise.withResolvers();
  const calls = await render(t, '/generate', {
    ...replies,
    'GET /api/me/profile': { learning_goals: [], preferences: {} },
    'GET /api/materials/12': () => material.promise,
    'GET /api/modules/20': () => module.promise,
  }, session);
  assert.ok(document.querySelector('.generator-toolbar a[href="/docs/lesson/"][target="_blank"]'));
  await click('.example-link');
  const text = document.querySelector('#material-text').value;
  await click('.generate');
  const accepted = JSON.parse(window.localStorage.getItem(userKey));
  assert.equal(accepted.materialId, 12);
  assert.deepEqual(Object.keys(accepted).sort(), ['key', 'materialId', 'materialRequestId', 'plan']);
  assert.equal(window.localStorage.getItem(guestKey), null);
  await click('.ui-avatar');
  assert.match(document.querySelector('.ui-user').textContent, /Подготовка/);
  await click('.ui-generation a');
  assert.equal(document.querySelector('#material-text').value, text);
  assert.equal(document.querySelector('.generate').disabled, true);
  await click('.ui-avatar');
  await act(async () => material.resolve(Response.json(replies['GET /api/materials/12'])));
  assert.match(document.querySelector('.ui-user').textContent, /Генерация/);
  await act(async () => module.resolve(Response.json(replies['GET /api/modules/20'])));
  assert.equal(window.location.pathname, '/profile');
  assert.match(document.querySelector('.ui-generation').textContent, /Урок готов/);
  assert.deepEqual(JSON.parse(window.localStorage.getItem(userKey)), { ...accepted, moduleId: 20, moduleRequestId: 8 });
  assert.doesNotMatch(window.localStorage.getItem(userKey), /test-token|Nina|Library|borrows|title|answers/);
  assert.deepEqual(calls.filter(c => c.key.startsWith('POST')).map(c => c.key), ['POST /api/materials']);
  await click('.ui-generation a');
  assert.equal(window.location.pathname, '/lesson');
  assert.ok(document.querySelector('.lesson-heading'));
  await click('.ui-generation button');
  assert.equal(document.querySelector('.ui-generation'), null);
  assert.equal(window.localStorage.getItem(userKey), null);
  assert.ok(document.querySelector('.lesson-heading'));
});

test('После открытия браузера гость продолжает с принятого материала только через GET', async t => {
  const calls = await render(t, '/', generatedLesson(), null, { [guestKey]: acceptedGeneration });
  assert.equal(window.location.pathname, '/');
  assert.ok(document.querySelector('.ui-docs-footer a[href="/docs/"]'));
  assert.match(document.querySelector('.ui-user').textContent, /Урок готов.*Войти/);
  assert.deepEqual(calls.map(c => c.key), [
    'GET /api/materials/12', 'GET /api/modules/20', 'GET /api/modules/20/exercises?limit=20&offset=0',
  ]);
  await click('.ui-generation a');
  await click('.lesson-heading button');
  assert.equal(document.querySelector('#material-text').value, 'Nina borrows a library book.');
  assert.equal(document.querySelector('#topic-id').value, '3');
  assert.equal(document.querySelectorAll('.type-list input:checked').length, 1);
});

test('Новая генерация по готовому тексту сохраняет его уровень и запрашивает только новый модуль', async t => {
  const replies = generatedLesson();
  const calls = await render(t, '/lesson', {
    ...replies,
    'POST /api/materials/12/modules': Response.json({ llm_request: { id: 9 } }, {
      status: 202, headers: { Location: '/api/modules/21' },
    }),
    'GET /api/modules/21': { id: 21, status: 'ready', title: 'Second lesson', difficulty: 'A2' },
    'GET /api/modules/21/exercises?limit=20&offset=0': replies['GET /api/modules/20/exercises?limit=20&offset=0'],
  }, session, { [userKey]: acceptedGeneration });
  await click('.lesson-heading button');
  await click('.generate');
  const creates = calls.filter(c => c.key.startsWith('POST'));
  assert.equal(creates.length, 1);
  assert.equal(creates[0].key, 'POST /api/materials/12/modules');
  assert.equal(creates[0].body.difficulty, 'A2');
  assert.notEqual(creates[0].headers['Idempotency-Key'], acceptedGeneration.key);
  assert.equal(calls.filter(c => c.key === 'GET /api/materials/12').length, 1);
  assert.equal(JSON.parse(window.localStorage.getItem(userKey)).moduleId, 21);
  assert.match(document.querySelector('.lesson-heading').textContent, /Second lesson/);
});

test('Обновление /lesson восстанавливает последний модуль, а не первый из карточки текста', async t => {
  const replies = generatedLesson();
  const calls = await render(t, '/lesson', {
    ...replies,
    'GET /api/modules/21': { id: 21, status: 'ready', title: 'Second lesson', difficulty: 'A2' },
    'GET /api/modules/21/exercises?limit=20&offset=0': replies['GET /api/modules/20/exercises?limit=20&offset=0'],
  }, session, { [userKey]: { ...acceptedGeneration, moduleId: 21, moduleRequestId: 9 } });
  assert.equal(window.location.pathname, '/lesson');
  assert.match(document.querySelector('.lesson-heading').textContent, /Second lesson/);
  assert.ok(!calls.some(c => c.key.startsWith('POST') || c.key === 'GET /api/modules/20'));
});

test('Прерванное ожидание и повторное чтение после сетевой ошибки не создают новую задачу', async t => {
  const replies = generatedLesson();
  let reads = 0;
  const calls = await render(t, '/generate', {
    ...replies,
    'GET /api/materials/12': () => {
      reads++;
      if (reads === 1) return Response.json({ id: 12, status: 'pending' });
      if (reads === 2) throw new TypeError('Network interrupted');
      return Response.json(replies['GET /api/materials/12']);
    },
  });
  await click('.example-link');
  await click('.generate');
  await click('.feedback.working button');
  assert.match(document.querySelector('.ui-generation').textContent, /Пауза/);
  await click('.generate');
  assert.match(document.querySelector('.ui-generation').textContent, /Ошибка/);
  await click('.generate');
  assert.equal(window.location.pathname, '/lesson');
  assert.equal(reads, 3);
  assert.equal(calls.filter(c => c.key.startsWith('POST')).length, 1);
});

test('Выход останавливает опрос пользователя. Другой аккаунт не получает его текст и урок', async t => {
  const replies = generatedLesson();
  const material = Promise.withResolvers();
  const other = { ...user, id: 16, name: 'Another' };
  const calls = await render(t, '/profile', {
    'GET /api/me/profile': { learning_goals: [], preferences: {} },
    'GET /api/materials/12': () => material.promise,
    'POST /api/auth/login': { token: 'another-token', user: other },
    'GET /api/me': () => Response.json(window.localStorage.getItem('lingoway.auth')?.includes('another-token') ? other : user),
    'GET /api/placement-test/status': { completed: false },
  }, session, { [userKey]: acceptedGeneration });
  assert.match(document.querySelector('.ui-generation').textContent, /Подготовка/);
  await click('.profile-hero button');
  assert.equal(document.querySelector('.ui-generation'), null);
  await input('email', 'other@example.org');
  await input('password', 'example');
  await click('.auth-submit');
  await act(async () => material.resolve(Response.json(replies['GET /api/materials/12'])));
  await click('a[href="/llm-testing"]');
  assert.equal(document.querySelector('#material-text').value, '');
  assert.equal(document.querySelector('.ui-generation'), null);
  assert.deepEqual(calls.filter(c => c.key.startsWith('GET /api/materials')).map(c => c.headers.Authorization), ['Bearer test-token']);
});

test('Повреждённые ID в localStorage не используются для запросов', async t => {
  const calls = await render(t, '/', {}, null, { [guestKey]: { ...acceptedGeneration, moduleId: '../me' } });
  assert.equal(calls.length, 0);
  assert.equal(document.querySelector('.ui-generation'), null);
});

for (const replacement of [null, { ...acceptedGeneration, materialId: 55, key: 'ce7f1e52-f95e-4d42-a466-e754d01bc112' }]) {
  const action = replacement ? 'начала другую генерацию' : 'скрыла уведомление';
  test(`Запоздалый опрос не возвращает старую запись, если другая вкладка ${action}`, async t => {
    const material = Promise.withResolvers();
    const replies = generatedLesson();
    await render(t, '/', { ...replies, 'GET /api/materials/12': () => material.promise },
      null, { [guestKey]: acceptedGeneration });
    const expected = replacement && JSON.stringify(replacement);
    if (expected) window.localStorage.setItem(guestKey, expected);
    else window.localStorage.removeItem(guestKey);
    await act(async () => window.dispatchEvent(new window.StorageEvent('storage', {
      key: guestKey, oldValue: JSON.stringify(acceptedGeneration), newValue: expected,
    })));
    await act(async () => material.resolve(Response.json(replies['GET /api/materials/12'])));
    assert.equal(window.localStorage.getItem(guestKey), expected);
    assert.equal(document.querySelector('.ui-generation'), null);
  });
}

test('Остановить ожидание можно только после 202 материала или повторного модуля', async t => {
  const replies = generatedLesson();
  const first = Promise.withResolvers();
  const second = Promise.withResolvers();
  const calls = await render(t, '/generate', {
    ...replies,
    'POST /api/materials': () => first.promise,
    'POST /api/materials/12/modules': () => second.promise,
    'GET /api/modules/21': { id: 21, status: 'generating' },
  });
  await click('.example-link');
  await click('.generate');
  assert.equal(document.querySelector('.feedback.working button').disabled, true);
  await click('.feedback.working button');
  assert.equal(window.localStorage.getItem(guestKey), null);
  await act(async () => first.resolve(replies['POST /api/materials']));
  assert.equal(window.location.pathname, '/lesson');
  await click('.lesson-heading button');
  await click('.generate');
  assert.equal(document.querySelector('.feedback.working button').disabled, true);
  await act(async () => second.resolve(Response.json({ llm_request: { id: 9 } }, {
    status: 202, headers: { Location: '/api/modules/21' },
  })));
  assert.equal(document.querySelector('.feedback.working button').disabled, false);
  await click('.feedback.working button');
  assert.match(document.querySelector('.ui-generation').textContent, /Пауза/);
  assert.equal(JSON.parse(window.localStorage.getItem(guestKey)).moduleId, 21);
  assert.equal(calls.filter(c => c.key.startsWith('POST')).length, 2);
});

test('Гость создаёт упражнения, возвращается к ответам и получает разбор с пропусками', async t => {
  const calls = await render(t, '/llm-testing', generatedLesson());
  assert.equal(window.location.pathname, '/llm-testing');
  await click('.generate');
  assert.match(document.querySelector('[role=alert]').textContent, /Добавьте английский текст/);
  await click('.example-link');
  await click('.generate');
  const plan = calls.find(c => c.key === 'POST /api/materials').body.module_plan;
  assert.equal(plan.difficulty, 'auto');
  assert.equal(plan.topic_id, 1);
  assert.equal(plan.count, 8);
  assert.ok(plan.types.includes('vocabulary_gap'));
  assert.equal(calls.some(c => c.key === 'POST /api/materials/12/modules'), false);
  assert.equal(window.location.pathname, '/lesson');
  await click('.lesson-choice input');
  await click('.lesson-heading button');
  assert.equal(window.location.pathname, '/generate');
  await click('a[href="/lesson"]');
  assert.equal(document.querySelector('.lesson-choice input').checked, true);
  await click('.question-numbers button:last-child');
  await click('.lesson-primary');
  await click('.lesson-primary');
  assert.deepEqual(calls.at(-1).body, { answers: [{ exercise_id: 1, choice_id: 'a' }] });
  assert.ok(calls.every(call => !call.headers?.Authorization));
  assert.equal(document.querySelectorAll('.result-status.correct').length, 1);
  assert.equal(document.querySelectorAll('.result-status.skipped').length, 7);
});

test('Вход из каталога возвращает к материалу, редактор получает текст, тему и уровень', async t => {
  const material = { id: 9, topic_id: topic.id, title: 'Trip', level: 'B1', body: 'Travel by train.', type: 'text' };
  const calls = await render(t, '/catalog/9', {
    'POST /api/auth/login': session,
    'GET /api/catalog/materials/9': material,
    'GET /api/me/profile': { learning_goals: [], preferences: {} },
  });
  assert.equal(window.location.pathname, '/auth');
  await input('email', 'student@example.org');
  await input('password', 'example');
  await click('.auth-submit');
  assert.equal(window.location.pathname, '/catalog/9');
  assert.equal(calls.find(c => c.key === 'GET /api/catalog/materials/9').headers.Authorization, 'Bearer test-token');
  await click('.catalog-detail .primary');
  assert.equal(document.querySelector('#material-text').value, material.body);
  assert.equal(document.querySelector('#topic-id').value, String(topic.id));
  assert.equal(document.querySelector('#difficulty').value, material.level);
  await click('.ui-avatar');
  await click('.profile-hero button');
  assert.equal(window.localStorage.getItem('lingoway.auth'), null);
  assert.equal(window.location.pathname, '/auth');
});

test('Раздел управления скрыт от ученика', async t => {
  await render(t, '/admin', {}, session);
  assert.match(document.body.textContent, /доступен администраторам/);
  assert.equal(document.querySelector('a[href="/admin"]'), null);
});

test('Для администратора загружаются реальные маршруты управления каталогом', async t => {
  await render(t, '/admin', {
    'GET /api/admin/dashboard': { message: 'Admin panel' },
    'GET /api/admin/catalog/materials?limit=20&offset=0': { items: [], has_more: false },
  }, { ...session, user: { ...user, role: 'admin' } });
  assert.match(document.body.textContent, /Добавить материал/);
  await click('.source-modes button:nth-child(2)');
  assert.match(document.body.textContent, /Новая тема/);
});

test('Словарь сохраняет слово и открывает ежедневное задание с самопроверкой', async t => {
  const task = { id: 20, total_items: 1, completed_items: 0, correct_items: 0 };
  const item = { id: 5, question_text: 'library', content: { format: 'word_recall' } };
  const calls = await render(t, '/progress', {
    'GET /api/me/progress': { summary: { total_words: 0, words_due_for_review: 0 }, levels: [] },
    'GET /api/me/dictionary/words?limit=20&offset=0': { items: [], has_more: false },
    'POST /api/me/dictionary/words': { word: 'library' },
    'GET /api/placement-test/status': { completed: true },
    'GET /api/me/daily-task': { ...task, items: [item] },
    'POST /api/me/daily-task/items/5/answer': {
      item: { ...item, is_correct: false }, daily_task: { ...task, completed_items: 1 },
    },
  }, session);
  await input('word', 'library');
  await input('translation', 'библиотека');
  await click('.portal-form button.primary');
  assert.match(document.body.textContent, /сохранено «library»/);
  await click('a[href="/daily-task"]');
  await click('.testplayer-recall-button:last-child');
  await click('.testplayer-actions button');
  assert.deepEqual(calls.at(-1).body, { response: { format: 'word_recall', remembered: false } });
  await click('.testplayer-actions button');
  assert.match(document.body.textContent, /На сегодня готово/);
});

test('JWT передаётся от загрузки файла до разбора. Повтор проверки сохраняет ключ попытки', async t => {
  const responses = generatedLesson();
  let first = true;
  const calls = await render(t, '/generate', {
    ...responses,
    'POST /api/materials/extract': { text: 'Nina borrows a library book.' },
    'GET /api/llm-requests/8': { id: 8, status: 'succeeded' },
    'POST /api/modules/20/results': () => {
      if (first) {
        first = false;
        throw new TypeError('Network interrupted');
      }
      return Response.json(responses['POST /api/modules/20/results']);
    },
  }, session);
  await click('.editor-panel .source-modes button:last-child');
  const picker = document.querySelector('input[type=file]');
  const file = new window.File(['Nina borrows a library book.'], 'book.txt');
  Object.defineProperty(picker, 'files', { value: [file] });
  await act(async () => picker.dispatchEvent(new window.Event('change', { bubbles: true })));
  assert.equal(calls.at(-1).body.get('file').name, 'book.txt');
  assert.equal(calls.at(-1).headers['Content-Type'], undefined);
  await click('.generate');
  await click('.lesson-heading button');
  await click('.generation-task summary');
  await click('.generation-task button:last-child');
  assert.match(document.querySelector('.generation-task').textContent, /Готово/);
  await click('a[href="/lesson"]');
  await click('.lesson-choice input');
  await click('.question-numbers button:last-child');
  await click('.lesson-primary');
  await click('.lesson-primary');
  assert.ok(document.querySelector('.review-error'));
  await click('.lesson-primary');
  assert.ok(document.querySelector('.result-summary'));
  const protectedCalls = calls.filter(call => call.key !== 'GET /api/health');
  for (const call of protectedCalls) assert.equal(call.headers?.Authorization, 'Bearer test-token', call.key);
  const keys = calls.map(call => call.headers?.['Idempotency-Key']).filter(Boolean);
  assert.equal(keys.length, 3);
  assert.equal(new Set(keys).size, 2);
  assert.equal(keys[1], keys[2]);
});

test('Переход из программы к уроку сохраняет формат ответа курсового API', async t => {
  const calls = await render(t, '/program', {
    'GET /api/placement-test/status': { completed: true },
    'GET /api/me/program': {
      from_level: 'A2', to_level: 'B1', progress_percent: 0,
      units: [{ id: 9, lesson_id: 9, status: 'in_progress', title: 'Library', completed_lessons: 0, total_lessons: 1 }],
    },
    'GET /api/lessons/9': { id: 9, title: 'Library', difficulty: 'A2' },
    'GET /api/lessons/9/exercises?limit=100&offset=0': { items: [singleChoice], has_more: false },
    'POST /api/lessons/9/exercises/27/answers': { status: 'checked', is_correct: true },
  }, session);
  await click('a[href="/lessons/9"]');
  await click('.testplayer-choice input');
  await click('.testplayer-actions button');
  assert.deepEqual(calls.at(-1).body, { response: { format: 'single_choice', choice_id: 'a' } });
  await click('.testplayer-actions button');
  assert.match(document.querySelector('.lessonflow-result').textContent, /100%/);
});

test('Новый ученик регистрируется, проходит тест и создаёт программу по целям', async t => {
  let completed = false;
  const preferences = { goals: [], weekly_goal_minutes: 30 };
  const program = { from_level: 'A2', to_level: 'B1', progress_percent: 0, units: [] };
  const calls = await render(t, '/', {
    'POST /api/auth/register': Response.json(session, { status: 201 }),
    'GET /api/placement-test/status': () => Response.json({ completed }),
    'POST /api/placement-test/start': {
      completed: false, step: 1, total_questions: 1, answered_count: 0, question: singleChoice,
    },
    'POST /api/placement-test/answer': () => {
      completed = true;
      return Response.json({ completed, level: 'A2', correct: 1, total: 1 });
    },
    'GET /api/me/preferences': preferences,
    'PATCH /api/me/preferences': { ...preferences, goals: ['travel'] },
    'POST /api/me/program': program,
    'GET /api/me/program': program,
  });
  await click('.landing-actions .ui-btn-primary');
  await click('.auth-switch button');
  await input('name', 'Student');
  await input('email', 'student@example.org');
  await input('password', 'example');
  await click('.auth-submit');
  assert.equal(window.location.pathname, '/placement-test');
  await click('.testplayer-choice input');
  await click('.testplayer-actions button');
  assert.deepEqual(calls.at(-1).body, { question_id: 27, response: { format: 'single_choice', choice_id: 'a' } });
  assert.equal(document.querySelector('.placement-result-level').textContent, 'A2');
  await click('.placement-result-action');
  await click('.topics-goal');
  await click('.topics-submit');
  assert.deepEqual(calls.find(c => c.key === 'PATCH /api/me/preferences').body, { ...preferences, goals: ['travel'] });
  assert.equal(window.location.pathname, '/program');
  assert.match(document.querySelector('.program-title').textContent, /A2 → B1/);
});
