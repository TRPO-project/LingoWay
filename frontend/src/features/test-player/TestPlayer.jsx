import { useEffect, useId, useRef, useState } from 'react';
import ExerciseForm from './ExerciseForm.jsx';
import { exerciseTypeLabel } from './exerciseTypes.js';
import './TestPlayer.css';

function emptyAnswer(exercise) {
  const format = exercise.content?.format;
  if (format === 'matching') return {};
  if (format === 'word_order') return [];
  if (format === 'word_recall') return null;
  return '';
}

function hasAnswer(exercise, value) {
  const format = exercise.content?.format;
  if (format === 'single_choice') return Boolean(value);
  if (format === 'matching') {
    return (exercise.content.left_items || []).every((item) => Boolean(value?.[item.id]));
  }
  if (format === 'word_order') return Array.isArray(value) && value.length >= 2;
  if (format === 'free_text') return typeof value === 'string' && value.trim().length > 0;
  if (format === 'word_recall') return typeof value === 'boolean';
  return false;
}

function buildResponse(exercise, value) {
  const format = exercise.content?.format;
  if (format === 'single_choice') return { format, choice_id: value };
  if (format === 'matching') {
    return {
      format,
      pairs: (exercise.content.left_items || []).map((left) => ({
        left_id: left.id,
        right_id: value[left.id],
      })),
    };
  }
  if (format === 'word_order') return { format, token_ids: value };
  if (format === 'free_text') return { format, text: value };
  if (format === 'word_recall') return { format, remembered: value };
  return { format };
}

export default function TestPlayer({ exercises, onSubmit, onFinish, revealFeedback = true, progress = null }) {
  const [index, setIndex] = useState(0);
  const [answers, setAnswers] = useState(() => exercises.map(emptyAnswer));
  const [results, setResults] = useState(() => exercises.map(() => null));
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState('');
  const questionId = useId();
  const headingRef = useRef(null);

  useEffect(() => {
    headingRef.current?.focus();
  }, [index]);

  if (exercises.length === 0) {
    return <p className="testplayer-empty">В уроке пока нет заданий.</p>;
  }

  const total = exercises.length;
  const exercise = exercises[index];
  const answer = answers[index];
  const result = results[index];
  const checkedCount = results.filter(Boolean).length;
  const isLast = index === total - 1;
  const canSubmit = !checking && !result && hasAnswer(exercise, answer);
  const displayCurrent = progress?.current ?? index + 1;
  const displayTotal = progress?.total ?? total;
  const displayChecked = progress?.checked ?? checkedCount;
  const progressPercent = displayTotal ? Math.round((displayChecked / displayTotal) * 100) : 0;
  const isRecall = exercise.content?.format === 'word_recall';

  function changeAnswer(value) {
    if (result) return;
    setAnswers((previous) => {
      const next = [...previous];
      next[index] = value;
      return next;
    });
    setError('');
  }

  async function checkAnswer() {
    if (!canSubmit) return;
    setChecking(true);
    setError('');
    try {
      const outcome = await onSubmit(exercise, buildResponse(exercise, answer));
      setResults((previous) => {
        const next = [...previous];
        next[index] = outcome;
        return next;
      });
    } catch (requestError) {
      setError(requestError?.message || 'Не удалось проверить ответ.');
    } finally {
      setChecking(false);
    }
  }

  function nextQuestion() {
    if (!result) return;
    if (isLast) {
      onFinish(results);
      return;
    }
    setIndex(index + 1);
    setError('');
  }

  return (
    <div className="testplayer-layout">
      <section className="testplayer-card" aria-labelledby={questionId}>
        <p className="testplayer-meta">
          {exerciseTypeLabel(exercise.type)} · Вопрос {displayCurrent} из {displayTotal}
        </p>
        <h2 ref={headingRef} tabIndex={-1} id={questionId} className="testplayer-question">
          {exercise.question_text}
        </h2>
        <p className="testplayer-instruction">{exercise.instruction}</p>

        <ExerciseForm
          exercise={exercise}
          value={answer}
          onChange={changeAnswer}
          disabled={Boolean(result) || checking}
          questionId={questionId}
        />

        {error && <div className="testplayer-error" role="alert">{error}</div>}

        {result && revealFeedback && (
          <div
            className={'testplayer-feedback ' + (result.is_correct ? 'is-correct' : 'is-wrong')}
            role="status"
          >
            <strong>
              {isRecall
                ? (result.is_correct ? 'Вы отметили, что помните слово' : 'Вы отметили, что не помните слово')
                : (result.is_correct ? 'Верно' : 'Есть ошибка')}
            </strong>
            {result.feedback && <span>{result.feedback}</span>}
          </div>
        )}

        <div className="testplayer-actions">
          {!result ? (
            <button
              className="ui-btn ui-btn-primary"
              type="button"
              onClick={checkAnswer}
              disabled={!canSubmit}
            >
              {checking ? 'Проверяем...' : 'Проверить'}
            </button>
          ) : (
            <button className="ui-btn ui-btn-primary" type="button" onClick={nextQuestion}>
              {isLast ? 'К итогу' : 'Далее'}
            </button>
          )}
        </div>
      </section>

      <aside className="testplayer-side" aria-label="Прогресс по заданиям">
        <h2 className="testplayer-side-title">Ваш прогресс</h2>
        <p className="testplayer-side-label">Вопрос</p>
        <strong className="testplayer-progress-count">{displayCurrent} / {displayTotal}</strong>
        <div className="testplayer-progress-track" aria-hidden="true">
          <div className="testplayer-progress-fill" style={{ width: progressPercent + '%' }} />
        </div>
        <p className="testplayer-side-note">Проверено: {displayChecked} из {displayTotal}</p>
        <p className="testplayer-side-note">Ответы проверяются через API.</p>
      </aside>
    </div>
  );
}
