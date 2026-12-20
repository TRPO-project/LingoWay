// Профиль. Маршрут добавлен только в моки; он вынесен в раздел
// "Необходимо реализовать API" в docs/CONTRACTS.md и отсутствует в OpenAPI.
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
