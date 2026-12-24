// Контракт задаёт сценарий урока. Реализация выбирается при сборке приложения.
// Все методы асинхронны. Параметр session содержит token и signal.
/**
 * @typedef {object} LessonSource
 * @property {(input: object, session: object) => Promise<{id:number, requestId?:number}>} startMaterial
 * @property {(id: number, session: object) => Promise<object>} readMaterial
 * @property {(input: object, session: object) => Promise<{id:number, requestId?:number}>} startModule
 * @property {(id: number, session: object) => Promise<object>} readModule
 * @property {(id: number, session: object) => Promise<Array>} readExercises
 */

export const validId = id => Number.isSafeInteger(id) && id > 0;
export const validLevel = level => typeof level === 'string' && /^[ABC][12]$/.test(level);

function requireId(id) {
  if (!validId(id)) throw new Error('В ответе сервера отсутствует корректный номер ресурса.');
  return id;
}

/** @param {LessonSource} source */
export function bindLessonFlow(source) {
  return async function generateLesson(initial, { token, signal, onProgress }) {
    let job = initial;
    const session = { token, signal };
    const { plan, key } = job;

    function advance(phase, fields = {}) {
      signal.throwIfAborted();
      job = { ...job, ...fields };
      onProgress(phase, job);
    }

    if (!job.materialId) {
      const result = await source.startMaterial({ source: job.source, plan, key }, session);
      advance('material', { materialId: requireId(result.id), materialRequestId: result.requestId });
    }
    if (!job.level) {
      const material = await source.readMaterial(job.materialId, session);
      if (material.id !== job.materialId || !validLevel(material.level)) {
        throw new Error('Не удалось получить подготовленный материал.');
      }
      const textSource = job.source ?? material.source;
      if (typeof textSource?.text !== 'string' || !textSource.text.trim() || typeof textSource.title !== 'string') {
        throw new Error('Не удалось восстановить исходный текст.');
      }
      const moduleId = requireId(job.moduleId ?? material.moduleId);
      const sameModule = moduleId === material.moduleId;
      advance('module', {
        level: material.level, source: textSource, moduleId,
        moduleRequestId: job.moduleRequestId ?? (sameModule ? material.moduleRequestId : undefined),
      });
    } else if (!job.moduleId) {
      const result = await source.startModule({
        materialId: job.materialId, plan, title: job.source.title, key,
        difficulty: plan.difficulty === 'auto' ? job.level : plan.difficulty,
      }, session);
      advance('module', { moduleId: requireId(result.id), moduleRequestId: result.requestId });
    }

    const module = await source.readModule(job.moduleId, session);
    if (module.id !== job.moduleId) throw new Error('Сервер вернул другой модуль.');
    advance('exercises');
    const exercises = await source.readExercises(job.moduleId, session);
    if (exercises.length !== plan.count) throw new Error('Список упражнений получен не полностью. Повторите загрузку.');
    return { module, exercises };
  };
}
