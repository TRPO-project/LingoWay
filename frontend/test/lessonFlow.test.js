import test from 'node:test';
import assert from 'node:assert/strict';
import { bindLessonFlow } from '../src/features/llm-testing/lessonFlow.js';
import { generateLesson } from '../src/features/llm-testing/generation.js';

const text = { title: 'Tea', text: 'I drink tea.' };
const initial = { source: text, plan: { topic_id: 3, types: ['vocabulary_gap'], count: 2, difficulty: 'auto' }, key: '711de5a0-1733-4f13-91b5-c90c712b5ee3' };
const ready = { id: 17, level: 'A2', source: text, moduleId: 31, moduleRequestId: 62 };
const tasks = [{ id: 1 }, { id: 2 }];
function arrange(changes = {}) {
  const calls = [];
  const controller = new AbortController();
  const phases = [];
  const options = {
    token: 'test', signal: controller.signal,
    onProgress(phase, job) { phases.push([phase, job]); },
  };
  const source = {
    async startMaterial() { return { id: 17, requestId: 61 }; },
    async readMaterial() { return ready; },
    async startModule() { return { id: 34, requestId: 65 }; },
    async readModule(id) { return { id }; },
    async readExercises() { return tasks; },
    ...changes,
  };
  for (const [name, action] of Object.entries(source)) {
    source[name] = (arg, ctx) => {
      assert.equal(ctx.signal, controller.signal);
      assert.equal(ctx.token, 'test');
      calls.push([name, arg]);
      return action(arg, ctx);
    };
  }
  const run = bindLessonFlow(source);
  return { calls, controller, phases, load: job => run(job ?? initial, options) };
}

test('Новый урок. Один запуск, три фазы, два задания', async () => {
  const { calls, phases, load } = arrange();
  assert.deepEqual(await load(), { module: { id: 31 }, exercises: tasks });
  assert.deepEqual(calls.map(c => c[0]), ['startMaterial', 'readMaterial', 'readModule', 'readExercises']);
  assert.deepEqual(phases.map(p => p[0]), ['material', 'module', 'exercises']);
  assert.equal(phases[0][1].materialRequestId, 61);
  assert.equal(phases[1][1].moduleRequestId, 62);
  const same = arrange();
  await same.load({ ...initial, materialId: 17, moduleId: 31, source: undefined });
  assert.equal(same.phases[0][1].moduleRequestId, 62);
});

test('Восстановление. Выбран модуль 42 вместо исходного 31', async () => {
  const { calls, phases, load } = arrange();
  const lesson = await load({ ...initial, materialId: 17, moduleId: 42, source: undefined });
  assert.equal(lesson.module.id, 42);
  assert.deepEqual(calls, [['readMaterial', 17], ['readModule', 42], ['readExercises', 42]]);
  assert.deepEqual(phases[0][1].source, text);
  assert.equal(phases[0][1].moduleRequestId, undefined);
  const saved = arrange();
  await saved.load({ ...initial, materialId: 17, moduleId: 42, moduleRequestId: 99, source: undefined });
  assert.equal(saved.phases[0][1].moduleRequestId, 99);
});

test('Повторная генерация. Создан только модуль с уровнем A2', async () => {
  const { calls, phases, load } = arrange();
  await load({ ...initial, materialId: 17, level: 'A2' });
  assert.deepEqual(calls.map(c => c[0]), ['startModule', 'readModule', 'readExercises']);
  assert.equal(calls[0][1].difficulty, 'A2');
  assert.equal(calls[0][1].key, initial.key);
  assert.equal(phases[0][1].moduleRequestId, 65);
});

test('Номер материала 0. Сценарий прерван до чтения', async () => {
  const { calls, load } = arrange({ startMaterial: async () => ({ id: 0 }) });
  await assert.rejects(load(), /номер ресурса/);
  assert.equal(calls.length, 1);
});

test('Чужой модуль. Упражнения не запрашиваются', async () => {
  const { calls, load } = arrange({ readModule: async () => ({ id: 99 }) });
  await assert.rejects(load(), /другой модуль/);
  assert.equal(calls.at(-1)[0], 'readModule');
});

test('Одно упражнение вместо двух. Неполный урок отклонён', async () => {
  const { load } = arrange({ readExercises: async () => tasks.slice(0, 1) });
  await assert.rejects(load(), /не полностью/);
});

test('Отмена загрузки. Уведомления о прогрессе не отправлены', async () => {
  const reason = new Error('Пауза');
  const { controller, phases, calls, load } = arrange({
    async startMaterial() { controller.abort(reason); return { id: 17 }; },
  });
  await assert.rejects(load(), e => e === reason);
  assert.equal(phases.length, 0);
  assert.equal(calls.length, 1);
});

test('Ошибка источника передана вызывающему коду без подмены', async () => {
  const error = Object.assign(new Error('Обработка не завершена'), { code: 'POLL_TIMEOUT' });
  const { load } = arrange({ async readMaterial() { throw error; } });
  await assert.rejects(load(), e => e === error);
});

test('HTTP. Новый урок с ответом 202 и адресами из Location', async t => {
  const calls = [];
  const material = { id: 17, status: 'ready', level: 'A2', module_id: 31, module_request_id: 62 };
  const res = [
    Response.json({ llm_request: { id: 61 } }, { status: 202, headers: { Location: '/api/materials/17' } }),
    Response.json(material),
    Response.json({ id: 31, status: 'ready' }),
    Response.json({ offset: 0, items: tasks, has_more: false }),
  ];
  t.mock.method(globalThis, 'fetch', async (url, opts) => {
    calls.push([url, opts]);
    return res.shift();
  });
  const progress = [];
  const lesson = await generateLesson(initial, {
    signal: new AbortController().signal, token: 'sample',
    onProgress: (phase, job) => progress.push(job),
  });
  assert.deepEqual(calls.map(c => c[0]), [
    '/api/materials', '/api/materials/17', '/api/modules/31', '/api/modules/31/exercises?limit=20&offset=0',
  ]);
  assert.equal(calls[0][1].headers['Idempotency-Key'], initial.key);
  assert.deepEqual(JSON.parse(calls[0][1].body).module_plan, initial.plan);
  assert.ok(calls.every(c => c[1].headers.Authorization === 'Bearer sample'));
  assert.equal(progress[0].materialRequestId, 61);
  assert.equal(progress[1].moduleRequestId, 62);
  assert.deepEqual(lesson.exercises, tasks);
});

test('HTTP. Явный уровень B1 и создание нового набора по материалу 17', async t => {
  const calls = [];
  const res = [
    Response.json({ llm_request: { id: 65 } }, { status: 202, headers: { Location: '/api/modules/34' } }),
    Response.json({ id: 34, status: 'ready' }),
    Response.json({ offset: 0, items: tasks, has_more: false }),
  ];
  t.mock.method(globalThis, 'fetch', async (url, opts) => {
    calls.push([url, opts]);
    return res.shift();
  });
  const job = { ...initial, materialId: 17, level: 'A2', plan: { ...initial.plan, difficulty: 'B1' } };
  const lesson = await generateLesson(job, { signal: new AbortController().signal, onProgress() {} });
  assert.equal(calls[0][0], '/api/materials/17/modules');
  assert.equal(JSON.parse(calls[0][1].body).difficulty, 'B1');
  assert.equal(lesson.module.id, 34);
});
