// Маршруты Placement Test описаны в контракте и пока отвечают только моки.
import { ApiError, apiFetch } from './client.js';

// TODO(backend): получать ID модуля теста из API, когда появится программа обучения.
export const PLACEMENT_MODULE_ID = 900001;

export async function getPlacementStatus(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/placement-test/status', { token, signal });
  if (!payload || typeof payload.completed !== 'boolean') {
    throw new ApiError('Сервер вернул неожиданный статус Placement Test.');
  }
  return payload;
}

export async function finishPlacement(token, answerIds, { signal } = {}) {
  const { payload } = await apiFetch('/api/placement-test/finish', {
    token,
    method: 'POST',
    body: { answer_ids: answerIds },
    signal,
  });
  if (!payload || typeof payload.completed !== 'boolean') {
    throw new ApiError('Сервер вернул неожиданный результат Placement Test.');
  }
  return payload;
}
