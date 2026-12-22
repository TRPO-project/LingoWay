// Задание дня.
// API страницы:
//   GET  /api/me/daily-task                       - задание на сегодня.
//   POST /api/me/daily-task/items/{id}/answer    - ответ на пункт задания.
// GET сам создаёт задание на текущую UTC-дату, если его ещё нет.
import { ApiError, apiFetch } from './client.js';

function validateTask(payload) {
  if (
    !payload
    || typeof payload.id !== 'number'
    || !Array.isArray(payload.items)
    || typeof payload.total_items !== 'number'
    || typeof payload.completed_items !== 'number'
    || typeof payload.correct_items !== 'number'
  ) {
    throw new ApiError('Сервер вернул неожиданные данные задания дня.');
  }
  return payload;
}

export async function getDailyTask(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/daily-task', { token, signal });
  return validateTask(payload);
}

export async function answerDailyTaskItem(token, itemId, response, { signal } = {}) {
  const { payload } = await apiFetch(`/api/me/daily-task/items/${itemId}/answer`, {
    token,
    method: 'POST',
    body: { response },
    signal,
  });
  if (!payload || !payload.item || !payload.daily_task) {
    throw new ApiError('Сервер вернул неожиданный результат задания дня.');
  }
  return payload;
}
