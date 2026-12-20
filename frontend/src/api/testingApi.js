import { ApiError, apiFetch, newIdempotencyKey } from './client.js';

const pageSize = 100;
const pollDelayMs = 700;
const maxPollAttempts = 20;

function delay(milliseconds, signal) {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason);
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort);
      resolve();
    }, milliseconds);
    function onAbort() {
      clearTimeout(timer);
      reject(signal.reason);
    }
    signal?.addEventListener('abort', onAbort, { once: true });
  });
}

export async function getModuleExercises(moduleId, { token, signal } = {}) {
  const exercises = [];
  let offset = 0;
  while (true) {
    const { payload } = await apiFetch(
      `/api/modules/${moduleId}/exercises?limit=${pageSize}&offset=${offset}`,
      { token, signal },
    );
    if (!payload || !Array.isArray(payload.items) || typeof payload.has_more !== 'boolean') {
      throw new ApiError('Сервер вернул неожиданный список заданий.');
    }
    exercises.push(...payload.items);
    if (!payload.has_more) return exercises;
    if (payload.items.length === 0) {
      throw new ApiError('Сервер вернул неполный список заданий.');
    }
    offset += payload.items.length;
  }
}

// Отправляет ответ и доводит открытый вопрос до checked через GET /api/answers/{id}.
export async function submitAnswer(token, exerciseId, response, { signal } = {}) {
  const { status, payload } = await apiFetch(`/api/exercises/${exerciseId}/answers`, {
    token,
    method: 'POST',
    body: { response },
    headers: { 'Idempotency-Key': newIdempotencyKey() },
    signal,
  });
  let answer = status === 202 ? payload?.answer : payload;
  if (!answer || typeof answer.status !== 'string') {
    throw new ApiError('Сервер вернул неожиданный ответ на задание.');
  }

  let attempts = 0;
  while (answer.status === 'pending') {
    attempts += 1;
    if (attempts > maxPollAttempts) {
      throw new ApiError('Проверка ответа занимает слишком долго. Попробуйте позже.');
    }
    await delay(pollDelayMs, signal);
    const result = await apiFetch(`/api/answers/${answer.id}`, { token, signal });
    answer = result.payload;
    if (!answer || typeof answer.status !== 'string') {
      throw new ApiError('Сервер вернул неожиданный результат проверки.');
    }
  }

  if (answer.status === 'failed') {
    const message = answer.feedback || answer.error?.message || 'Не удалось проверить ответ.';
    throw new ApiError(message);
  }
  if (answer.status !== 'checked') {
    throw new ApiError('Сервер не завершил проверку ответа.');
  }
  return answer;
}
