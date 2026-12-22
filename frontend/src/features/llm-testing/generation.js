import { createMaterial, createModule, getExercises, newRequestKey, waitForReady } from './api.js';
import { exerciseGroups } from './exerciseTypes.js';

const knownTypes = new Set(exerciseGroups.flatMap(group => group.types.map(([type]) => type)));
const validId = id => Number.isSafeInteger(id) && id > 0;
const validLevel = level => typeof level === 'string' && /^[ABC][12]$/.test(level);
const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;

// Сохраняем только перечисленные поля. Текст, заголовок, токен, ответы и даже
// URL из хранилища не нужны. Адреса GET строим сами из проверенных числовых ID.
function checkpoint(job) {
  const { materialId, materialRequestId, moduleId, moduleRequestId, plan, key } = job ?? {};
  const { topic_id, difficulty, count, types } = plan ?? {};
  if (!validId(materialId) || !validId(topic_id) || typeof key !== 'string' || !uuid.test(key)
    || [materialRequestId, moduleId, moduleRequestId].some(id => id != null && !validId(id))
    || (difficulty !== 'auto' && !validLevel(difficulty))
    || !Array.isArray(types) || !types.length || types.some(type => !knownTypes.has(type))
    || new Set(types).size !== types.length || !Number.isInteger(count)
    || count < Math.max(2, types.length) || count > 30) return null;
  return { materialId, materialRequestId, moduleId, moduleRequestId, key,
    plan: { topic_id, difficulty, count, types } };
}

export function readGeneration(storageKey) {
  try {
    return checkpoint(JSON.parse(window.localStorage.getItem(storageKey)));
  } catch {
    return null;
  }
}

export function storeGeneration(storageKey, job, expectedKey) {
  try {
    const record = checkpoint(job);
    if (!record) return;
    // Пока шёл запрос, другая вкладка могла скрыть уведомление или запустить
    // новый урок. Поздний ответ не должен возвращать старую запись.
    const saved = readGeneration(storageKey);
    if (saved?.key !== expectedKey) return;
    if (saved?.key === job.key && saved.moduleId) return;
    window.localStorage.setItem(storageKey, JSON.stringify(record));
  } catch {
    // В приватном режиме работа продолжается в памяти вкладки.
  }
}

export function dismissGeneration(storageKey, job) {
  try {
    // Не удаляем более свежий запуск из другой вкладки.
    if (readGeneration(storageKey)?.key === job.key) window.localStorage.removeItem(storageKey);
  } catch {
    // Недоступное хранилище не мешает закрыть уведомление.
  }
}

export function newGeneration(previous, source, plan) {
  const { job } = previous;
  const sameSource = job?.source?.title === source.title && job?.source?.text === source.text;
  if (sameSource && previous.notice?.resume && JSON.stringify(job.plan) === JSON.stringify(plan)) {
    return job;
  }
  const next = { source, plan, key: newRequestKey() };
  // Только явный запуск по уже подготовленному тексту использует отдельный POST.
  if (sameSource && job.level) {
    return { ...next, materialId: job.materialId, materialRequestId: job.materialRequestId, level: job.level };
  }
  return next;
}

function requireId(id) {
  if (!validId(id)) throw new Error('В ответе сервера отсутствует корректный номер ресурса.');
  return id;
}

// Первый POST поручает серверу оба этапа. Получив Location, можно закрыть
// вкладку. На восстановлении достаточно GET, в том числе для ручного повтора.
export async function generateLesson(initial, { token, signal, onProgress }) {
  let job = initial;
  const options = { token, signal };
  const { plan, key } = job;
  function advance(phase, fields = {}) {
    signal.throwIfAborted();
    job = { ...job, ...fields };
    onProgress(phase, job);
  }
  if (!job.materialId) {
    let materialRequestId;
    const url = await createMaterial({ kind: 'text', ...job.source, module_plan: plan }, {
      ...options, key, onAccepted: task => { materialRequestId = task?.id; },
    });
    advance('material', { materialId: requireId(Number(url.split('/').at(-1))), materialRequestId });
  }
  const materialUrl = `/api/materials/${job.materialId}`;
  if (!job.level) {
    const material = await waitForReady(materialUrl, options);
    if (material.id !== job.materialId || !validLevel(material.level)) {
      throw new Error('Не удалось получить подготовленный материал.');
    }
    // Для повторного набора сохранённый moduleId важнее ID первого набора
    // из карточки материала. Во время восстановления заново читаем и текст.
    const source = job.source ?? { text: material.extracted_text, title: material.title };
    if (typeof source.text !== 'string' || !source.text.trim() || typeof source.title !== 'string') {
      throw new Error('Не удалось восстановить исходный текст.');
    }
    advance('module', {
      level: material.level, source, moduleId: requireId(job.moduleId ?? material.module_id),
      moduleRequestId: job.moduleRequestId ?? material.module_request_id,
    });
  } else if (!job.moduleId) {
    let moduleRequestId;
    const url = await createModule(materialUrl, {
      ...plan, title: job.source.title, difficulty: plan.difficulty === 'auto' ? job.level : plan.difficulty,
    }, { ...options, key, onAccepted: task => { moduleRequestId = task?.id; } });
    advance('module', { moduleId: requireId(Number(url.split('/').at(-1))), moduleRequestId });
  }
  const moduleUrl = `/api/modules/${job.moduleId}`;
  const module = await waitForReady(moduleUrl, options);
  if (module.id !== job.moduleId) throw new Error('Сервер вернул другой модуль.');
  advance('exercises');
  const exercises = await getExercises(moduleUrl, options);
  if (exercises.length !== plan.count) throw new Error('Список упражнений получен не полностью. Повторите загрузку.');
  return { module, exercises };
}
