// Профиль пользователя. GET /api/me/profile - реальный маршрут.
import { ApiError, apiFetch } from './client.js';

export async function getProfile(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/profile', { token, signal });
  if (
    !payload
    || !Array.isArray(payload.learning_goals)
    || !payload.preferences
  ) {
    throw new ApiError('Сервер вернул неожиданные данные профиля.');
  }
  return payload;
}
