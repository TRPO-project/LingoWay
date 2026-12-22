export const resultLabels = {
  correct: 'Верно',
  incorrect: 'Ошибка',
  skipped: 'Пропущено',
  self_review: 'Самопроверка',
};

// Формы хранят ответы по позиции в уроке. В запросе передаём ID упражнения
// и заполненную часть ответа, а пустые формы пропускаем.
export function collectAnswers(exercises, answers) {
  return exercises.flatMap(({ id, content }, index) => {
    const value = answers[index];
    if (!value) return [];
    switch (content.format) {
      case 'single_choice':
        return [{ exercise_id: id, choice_id: value }];
      case 'matching': {
        const pairs = content.left_items.flatMap((left, i) =>
          value[i] ? [{ left_id: left.id, right_id: value[i] }] : []);
        return pairs.length ? [{ exercise_id: id, pairs }] : [];
      }
      case 'word_order':
        return value.length ? [{ exercise_id: id, token_ids: value }] : [];
      case 'free_text':
        return value.trim() ? [{ exercise_id: id, text: value }] : [];
      default:
        return [];
    }
  });
}

function invalidReview() {
  throw new Error('Не удалось прочитать разбор урока. Попробуйте проверить ответы ещё раз.');
}

function itemText(items, id) {
  return items.find(item => item.id === id)?.text ?? invalidReview();
}

// Разбор должен содержать те же ID в порядке урока. Подставляем подписи из
// полученных ранее упражнений для ID, возвращённых в ключе ответа.
export function buildReview(exercises, answers, items) {
  if (items.length !== exercises.length) invalidReview();
  return exercises.map((exercise, index) => {
    const result = items[index];
    if (result?.exercise_id !== exercise.id || !Object.hasOwn(resultLabels, result.status)
      || typeof result.explanation !== 'string' || !result.answer_key) invalidReview();
    const { content } = exercise;
    const key = result.answer_key;
    const value = answers[index];
    let student = '';
    let solution = '';
    let criteria;
    switch (content.format) {
      case 'single_choice':
        student = value ? itemText(content.options, value) : '';
        solution = itemText(content.options, key.correct_choice_id);
        break;
      case 'matching': {
        if (!Array.isArray(key.pairs)) invalidReview();
        const keysByLeft = new Map(key.pairs.map(pair => [pair.left_id, pair.right_id]));
        if (value?.some(Boolean)) {
          student = content.left_items.map((left, i) => {
            const right = value[i] ? itemText(content.right_items, value[i]) : 'Пара не выбрана';
            return `${left.text} → ${right}`;
          }).join('\n');
        }
        solution = content.left_items.map(left =>
          `${left.text} → ${itemText(content.right_items, keysByLeft.get(left.id))}`).join('\n');
        break;
      }
      case 'word_order':
        if (!Array.isArray(key.token_ids) || !key.token_ids.length) invalidReview();
        student = (value ?? []).map(id => itemText(content.word_bank, id)).join(' ');
        solution = key.correct_translation || key.token_ids.map(id => itemText(content.word_bank, id)).join(' ');
        break;
      case 'free_text':
        student = value?.trim() || '';
        criteria = key.rubric?.criteria;
        if (!Array.isArray(criteria) || !criteria.length || !criteria.every(c => typeof c === 'string')) invalidReview();
        solution = key.rubric.reference_answer ?? '';
        break;
      default:
        invalidReview();
    }
    if (typeof solution !== 'string') invalidReview();
    return { exercise, status: result.status, explanation: result.explanation, student, solution, criteria };
  });
}
