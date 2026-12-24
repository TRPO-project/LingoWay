import { createMaterial, createModule, getExercises, waitForReady } from './api.js';

const materialUrl = id => '/api/materials/' + id;
const moduleUrl = id => '/api/modules/' + id;

async function accepted(start) {
  let requestId;
  const url = await start(task => { requestId = task?.id; });
  return { id: Number(url.split('/').at(-1)), requestId };
}

/** @type {import('./lessonFlow.js').LessonSource} */
export const httpLessonSource = {
  startMaterial({ source, plan, key }, session) {
    return accepted(onAccepted => createMaterial(
      { kind: 'text', ...source, module_plan: plan }, { ...session, key, onAccepted },
    ));
  },
  async readMaterial(id, session) {
    const data = await waitForReady(materialUrl(id), session);
    return {
      id: data.id, level: data.level, moduleId: data.module_id,
      moduleRequestId: data.module_request_id,
      source: { text: data.extracted_text, title: data.title },
    };
  },
  startModule({ materialId, plan, title, difficulty, key }, session) {
    return accepted(onAccepted => createModule(
      materialUrl(materialId), { ...plan, title, difficulty }, { ...session, key, onAccepted },
    ));
  },
  readModule(id, session) {
    return waitForReady(moduleUrl(id), session);
  },
  readExercises(id, session) {
    return getExercises(moduleUrl(id), session);
  },
};
