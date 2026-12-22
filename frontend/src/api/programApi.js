// Программа обучения.
// API страницы:
//   GET  /api/me/program - реальный маршрут; до генерации возвращает пустой units.
//   POST /api/me/program - создать или перегенерировать программу.
// Без завершённого Placement Test оба запроса вернут 409 PLACEMENT_REQUIRED.
import { ApiError, apiFetch } from './client.js';

function validateProgram(payload) {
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

export async function getProgram(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/program', { token, signal });
  return validateProgram(payload);
}

export async function generateProgram(token, { signal } = {}) {
  const { payload } = await apiFetch('/api/me/program', {
    token,
    method: 'POST',
    signal,
  });
  return validateProgram(payload);
}
