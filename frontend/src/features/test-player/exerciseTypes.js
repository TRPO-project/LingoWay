export const exerciseTypeLabels = new Map([
  ['vocabulary_gap', 'Слово в пропуске'],
  ['vocabulary_matching_translation', 'Слово и перевод'],
  ['vocabulary_matching_definition', 'Слово и определение'],
  ['vocabulary_context_choice', 'Выбор по контексту'],
  ['grammar_brackets', 'Форма слова'],
  ['grammar_tense', 'Время глагола'],
  ['grammar_word_order', 'Порядок слов'],
  ['comprehension_question', 'Вопрос по тексту'],
  ['reasoning_question', 'Обоснование ответа'],
  ['word_recall', 'Вспомнить слово'],
]);

export function exerciseTypeLabel(type) {
  return exerciseTypeLabels.get(type) || 'Задание';
}
