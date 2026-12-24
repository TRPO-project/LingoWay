import { newRequestKey } from './api.js';
import { bindLessonFlow, validId, validLevel } from './lessonFlow.js';
import { httpLessonSource } from './lessonHttp.js';
import { exerciseGroups } from './exerciseTypes.js';

const knownTypes = new Set(exerciseGroups.flatMap(group => group.types.map(([type]) => type)));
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

// Выбор реализации для интерфейса LingoWay. Сигнатура generateLesson сохранена.
export const generateLesson = bindLessonFlow(httpLessonSource);
