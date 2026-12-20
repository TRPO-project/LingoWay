export const dailyGoals = [15, 30, 60, 90];
export const difficulties = ['adaptive', 'easy', 'hard'];
export const languageVariants = ['US', 'UK'];

export const difficultyLabels = {
  adaptive: 'Адаптивная',
  easy: 'Простая',
  hard: 'Сложная',
};

export const languageVariantLabels = {
  US: 'US English',
  UK: 'UK English',
};

export function dailyGoalLabel(minutes) {
  return minutes + ' минут';
}

export function notificationsLabel(value) {
  return value ? 'Включены' : 'Выключены';
}
