import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createMaterial, extractMaterialFile, getExercises, newRequestKey, waitForReady } from '../src/features/llm-testing/api.js';
import { buildReview, collectAnswers } from '../src/features/llm-testing/results.js';

test('Один сетевой повтор POST сохраняет исходный UUID, токен и тело запроса', async t => {
  const key = newRequestKey();
  const calls = [];
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    calls.push({ url, options });
    if (calls.length === 1) throw new TypeError('Network interrupted');
    return Response.json({}, { status: 202, headers: { Location: '/api/materials/35' } });
  });
  const url = await createMaterial({ kind: 'text', text: 'Example' }, { key, token: 'test-token' });
  assert.equal(url, '/api/materials/35');
  assert.equal(calls.length, 2);
  assert.deepEqual(calls[0].options.headers, calls[1].options.headers);
  assert.equal(calls[0].options.body, calls[1].options.body);
  assert.equal(calls[0].options.headers['Idempotency-Key'], key);
  assert.equal(calls[0].options.headers.Authorization, 'Bearer test-token');
});

test('Ссылка на сторонний адрес в Location отклоняется до опроса готовности', async t => {
  const external = 'https://example.org/api/materials/35';
  const fetchMock = t.mock.method(globalThis, 'fetch', async () => (
    Response.json({}, { status: 202, headers: { Location: external } })
  ));
  await assert.rejects(createMaterial({}, { key: newRequestKey() }), { code: 'INVALID_API_RESPONSE' });
  await assert.rejects(waitForReady(external), { code: 'INVALID_API_RESPONSE' });
  assert.equal(fetchMock.mock.callCount(), 1);
});

test('Ожидание можно прервать после первого опроса, а сбой модели завершает ожидание', async t => {
  const controller = new AbortController();
  const mock = t.mock.method(globalThis, 'fetch', async () => Response.json({ status: 'pending' }));
  await assert.rejects(waitForReady('/api/materials/4', {
    signal: controller.signal, onUpdate: () => controller.abort(),
  }), { name: 'AbortError' });
  mock.mock.mockImplementation(async () => Response.json({
    status: 'failed', error: { code: 'LLM_INVALID_RESPONSE', message: 'Некорректный ответ модели.' },
  }));
  await assert.rejects(waitForReady('/api/modules/1'), { code: 'LLM_INVALID_RESPONSE', terminal: true });
  assert.equal(mock.mock.callCount(), 2);
});

test('При пагинации смещение соответствует числу прочитанных заданий', async t => {
  const paths = [];
  t.mock.method(globalThis, 'fetch', async url => {
    paths.push(url);
    if (paths.length === 1) return Response.json({ items: [{ id: 5 }], offset: 0, has_more: true });
    return Response.json({ items: [{ id: 9 }], offset: 1, has_more: false });
  });
  assert.deepEqual(await getExercises('/api/modules/4'), [{ id: 5 }, { id: 9 }]);
  assert.deepEqual(paths, ['/api/modules/4/exercises?limit=20&offset=0', '/api/modules/4/exercises?limit=20&offset=1']);
});

test('Файл недопустимого размера или формата не отправляется', async t => {
  const fetchMock = t.mock.method(globalThis, 'fetch', () => assert.fail());
  await assert.rejects(extractMaterialFile({ name: 'file.pdf' }), { code: 'UNSUPPORTED_FILE_FORMAT' });
  await assert.rejects(extractMaterialFile({ name: 'file.md', size: 2097153 }), { code: 'MATERIAL_TOO_LARGE' });
  assert.equal(fetchMock.mock.callCount(), 0);
});

test('Разбор сохраняет подписи пар и слов, критерии самопроверки и пропущенные ответы', () => {
  const exercises = [
    { id: 10, content: {
      format: 'matching',
      left_items: [{ id: 'm', text: 'milk' }, { id: 't', text: 'tea' }],
      right_items: [{ id: '1', text: 'чай' }, { id: '2', text: 'молоко' }],
    } },
    { id: 12, content: { format: 'word_order', word_bank: [{ id: 'b', text: 'read' }, { id: 'a', text: 'I' }] } },
    { id: 15, content: { format: 'free_text' } },
    { id: 17, content: { format: 'single_choice', options: [{ id: 'a', text: 'borrows' }] } },
  ];
  const answers = [[undefined, '1'], ['a', 'b'], 'I read books.'];
  assert.deepEqual(collectAnswers(exercises, answers), [
    { exercise_id: 10, pairs: [{ left_id: 't', right_id: '1' }] },
    { exercise_id: 12, token_ids: ['a', 'b'] },
    { exercise_id: 15, text: 'I read books.' },
  ]);
  const items = [
    { exercise_id: 10, status: 'incorrect', explanation: '', answer_key: { pairs: [
      { left_id: 't', right_id: '1' }, { left_id: 'm', right_id: '2' },
    ] } },
    { exercise_id: 12, status: 'correct', explanation: '', answer_key: { token_ids: ['a', 'b'] } },
    { exercise_id: 15, status: 'self_review', explanation: '', answer_key: { rubric: { criteria: ['Есть пример'] } } },
    { exercise_id: 17, status: 'skipped', explanation: '', answer_key: { correct_choice_id: 'a' } },
  ];
  const review = buildReview(exercises, answers, items);
  assert.equal(review[0].solution, 'milk → молоко\ntea → чай');
  assert.match(review[0].student, /Пара не выбрана/);
  assert.equal(review[1].student, 'I read');
  assert.deepEqual(review[2].criteria, ['Есть пример']);
  assert.equal(review[2].solution, '');
  assert.equal(review[3].student, '');
  assert.equal(review[3].solution, 'borrows');
  assert.throws(() => buildReview(exercises, answers, items.toReversed()), /прочитать разбор/);
});
