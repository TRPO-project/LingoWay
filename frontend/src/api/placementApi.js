// Адаптивный Placement Test.
// API страницы:
//   GET  /api/placement-test/status - пройден ли тест.
//   POST /api/placement-test/start  - новая сессия или текущий неотвеченный вопрос.
//   POST /api/placement-test/answer - ответ на текущий вопрос.
//   POST /api/placement-test/finish - досрочное завершение активной сессии (UI её не вызывает).
import { ApiError, apiFetch } from './client.js';

export async function getPlacementStatus(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/placement-test/status', { token, signal });
  if (!payload || typeof payload.completed !== 'boolean') {
    throw new ApiError('Сервер вернул неожиданный статус Placement Test.');
  }
  return payload;
}

function validateStep(payload) {
  if (!payload || typeof payload.completed !== 'boolean') {
    throw new ApiError('Сервер вернул неожиданное состояние Placement Test.');
  }
  if (!payload.completed && (!payload.question || typeof payload.question.id !== 'number')) {
    throw new ApiError('Сервер не вернул следующий вопрос Placement Test.');
  }
  return payload;
}

export async function startPlacement(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/placement-test/start', {
    token,
    method: 'POST',
    signal,
  });
  return validateStep(payload);
}

export async function answerPlacement(token, questionId, response, { signal } = {}) {
  const { payload } = await apiFetch('/api/placement-test/answer', {
    token,
    method: 'POST',
    body: { question_id: questionId, response },
    signal,
  });
  return validateStep(payload);
}
