// Программа обучения. Маршрут добавлен только в моки; он вынесен в раздел
// "Необходимо реализовать API" в docs/CONTRACTS.md и отсутствует в OpenAPI.
import { ApiError, apiFetch } from './client.js';

export async function getProgram(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/program', { token, signal });
  if (
    !payload
    || typeof payload.from_level !== 'string'
    || typeof payload.to_level !== 'string'
    || typeof payload.progress_percent !== 'number'
    || !Array.isArray(payload.units)
  ) {
    throw new ApiError('Сервер вернул неожиданные данные программы обучения.');
  }
  return payload;
}
