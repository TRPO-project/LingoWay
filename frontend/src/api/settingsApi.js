// Настройки обучения. GET/PATCH /api/me/settings - реальные маршруты.
import { ApiError, apiFetch } from './client.js';

function validateSettings(payload) {
  if (
    !payload
    || typeof payload.daily_goal_minutes !== 'number'
    || typeof payload.notifications !== 'boolean'
    || typeof payload.difficulty !== 'string'
    || typeof payload.language_variant !== 'string'
  ) {
    throw new ApiError('Сервер вернул неожиданные настройки.');
  }
  return payload;
}

export async function getSettings(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/settings', { token, signal });
  return validateSettings(payload);
}

export async function updateSettings(token, values, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/settings', {
    token,
    method: 'PATCH',
    body: values,
    signal,
  });
  return validateSettings(payload);
}
