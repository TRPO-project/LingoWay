// Дашборд пользователя. Маршрут добавлен только в моки и пока не описан в контракте.
import { ApiError, apiFetch } from './client.js';

export async function getDashboard(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/dashboard', { token, signal });
  if (
    !payload
    || !payload.streak
    || !payload.weekly_progress
    || !payload.words_learned
    || !payload.minutes
    || !Array.isArray(payload.today_actions)
  ) {
    throw new ApiError('Сервер вернул неожиданные данные дашборда.');
  }
  return payload;
}
