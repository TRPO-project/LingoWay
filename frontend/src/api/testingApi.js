// Задания урока из программы пользователя.
// API:
//   GET  /api/lessons/{lesson_id}/exercises - список заданий урока.
//   POST /api/lessons/{lesson_id}/exercises/{exercise_id}/answers - проверка ответа.
// Реальный API проверяет ответ сразу и возвращает 201 в формате ответа из моков.
import { ApiError, apiFetch } from './client.js';

const pageSize = 100;

export async function getLessonExercises(lessonId, { token, signal } = {}) {
  const exercises = [];
  let offset = 0;
  while (true) {
    const { payload } = await apiFetch(
      `/api/lessons/${lessonId}/exercises?limit=${pageSize}&offset=${offset}`,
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

export async function submitLessonAnswer(token, lessonId, exerciseId, response, { signal } = {}) {
  const { payload } = await apiFetch(
    `/api/lessons/${lessonId}/exercises/${exerciseId}/answers`,
    {
      token,
      method: 'POST',
      body: { response },
      signal,
    },
  );
  if (!payload || typeof payload.status !== 'string') {
    throw new ApiError('Сервер вернул неожиданный ответ на задание.');
  }
  if (payload.status === 'failed') {
    throw new ApiError(payload.feedback || payload.error?.message || 'Не удалось проверить ответ.');
  }
  if (payload.status !== 'checked') {
    throw new ApiError('Сервер не завершил проверку ответа.');
  }
  return payload;
}
