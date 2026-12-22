import { useEffect, useId, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { exerciseGroups } from './exerciseTypes.js';
import { newRequestKey, submitModuleResults } from './api.js';
import { buildReview, collectAnswers, resultLabels } from './results.js';
import Icon from './Icon.jsx';
import './lesson-review.css';

const exerciseNames = new Map(exerciseGroups.flatMap(group => group.types));

// Достаточность ввода влияет на навигацию и подтверждение завершения урока.
// Правильность определяет сервер. Частичные ответы тоже можно отправить.
function hasAnswer(exercise, answer) {
  if (answer === undefined) return false;
  switch (exercise.content.format) {
    case 'single_choice': return Boolean(answer);
    case 'matching': return exercise.content.left_items.every((_, index) => Boolean(answer[index]));
    case 'word_order': return answer.length >= 2;
    case 'free_text': return answer.trim().length > 0;
    default: return false;
  }
}

function AnswerForm({ exercise, answer, onChange, questionId }) {
  const content = exercise.content;
  switch (content.format) {
    case 'single_choice':
      return (
        <div className="lesson-choices" role="radiogroup" aria-labelledby={questionId}>
          {content.options.map(option => (
            <label key={option.id} className="lesson-choice">
              <input type="radio" name={questionId} value={option.id}
                checked={answer === option.id} onChange={() => onChange(option.id)} />
              <span>{option.text}</span>
            </label>
          ))}
        </div>
      );
    case 'matching': {
      const pairs = answer ?? [];
      return (
        <div className="lesson-matches">
          {content.left_items.map((left, index) => (
            <label key={left.id} className="lesson-match">
              <span>{left.text}</span>
              <select value={pairs[index] ?? ''} onChange={event => {
                const nextPairs = [...pairs];
                nextPairs[index] = event.target.value;
                onChange(nextPairs);
              }}>
                <option value="">Выбрать пару</option>
                {content.right_items.map(right => (
                  <option key={right.id} value={right.id}
                    disabled={pairs.includes(right.id) && pairs[index] !== right.id}>
                    {right.text}
                  </option>
                ))}
              </select>
            </label>
          ))}
        </div>
      );
    }
    case 'word_order': {
      // Два одинаковых слова могут быть разными токенами. Для выбора важен ID, а не текст.
      const sequence = answer ?? [];
      return (
        <>
          {content.source_text !== exercise.question_text && <p>{content.source_text}</p>}
          <p className="lesson-instruction">Выбирайте слова по порядку. Нажмите на слово в ответе, чтобы убрать его.</p>
          <div className="lesson-sequence" role="group" aria-label="Ваше предложение">
            {sequence.length === 0 && <span className="lesson-placeholder">Здесь появится ваше предложение</span>}
            {sequence.map(id => {
              const token = content.word_bank.find(item => item.id === id);
              return (
                <button type="button" key={id} className="lesson-token" aria-label={`Убрать «${token.text}»`}
                  onClick={() => onChange(sequence.filter(selected => selected !== id))}>
                  {token.text}
                </button>
              );
            })}
          </div>
          <div className="lesson-word-bank" role="group" aria-label="Слова для предложения">
            {content.word_bank.map(token => (
              <button type="button" key={token.id} className="lesson-token" disabled={sequence.includes(token.id)}
                onClick={() => onChange([...sequence, token.id])}>
                {token.text}
              </button>
            ))}
          </div>
        </>
      );
    }
    case 'free_text':
      return (
        <>
          <blockquote className="lesson-context">{content.context}</blockquote>
          {content.vocabulary?.length > 0 && (
            <p className="lesson-vocabulary">Слова для ответа: {content.vocabulary.join(' · ')}</p>
          )}
          <label>
            <span className="lesson-answer-label">Ваш ответ</span>
            <textarea className="lesson-answer" rows={4} lang="en" value={answer ?? ''}
              maxLength={10000} placeholder="Напишите ответ на английском"
              onChange={event => onChange(event.target.value)} />
          </label>
        </>
      );
    default:
      return <p role="status">Этот формат задания пока недоступен для прохождения.</p>;
  }
}

function LessonReview({ review, headingRef, onBack, saved }) {
  const counts = { correct: 0, incorrect: 0, skipped: 0, self_review: 0 };
  for (const item of review) counts[item.status]++;
  const closed = review.filter(item => item.exercise.content.format !== 'free_text').length;
  return (
    <div className="lesson-review">
      <section className="lesson-card result-summary">
        <h2 tabIndex={-1} ref={headingRef}>Результаты урока</h2>
        {saved && <p className="lesson-instruction">Ответы сохранены. <Link to="/progress">Открыть словарь</Link></p>}
        {closed > 0 && <p className="result-score">Верных ответов в закрытых заданиях <strong>{counts.correct} из {closed}</strong></p>}
        <dl className="result-counts">
          <div><dt>Ошибок</dt><dd>{counts.incorrect}</dd></div>
          <div><dt>Пропущено</dt><dd>{counts.skipped}</dd></div>
          <div><dt>На самопроверку</dt><dd>{counts.self_review}</dd></div>
        </dl>
        {closed < review.length && <p className="lesson-instruction">Открытые ответы можно проверить по критериям ниже. Баллы за них не начисляются.</p>}
      </section>
      <h2 className="review-title">Разбор ответов</h2>
      {review.map(({ exercise, status, student, solution, criteria, explanation }, index) => (
        <article key={exercise.id} className="lesson-card review-card">
          <div className="review-card-heading">
            <p className="lesson-category">Задание {index + 1} · {exerciseNames.get(exercise.type) ?? 'Упражнение'}</p>
            <span className={`result-status ${status}`}>{resultLabels[status]}</span>
          </div>
          <h3>{exercise.question_text}</h3>
          <dl className="review-answers">
            <div><dt>Ваш ответ</dt><dd>{student || 'Нет ответа'}</dd></div>
            {solution && <div><dt>{criteria ? 'Пример ответа' : 'Правильный ответ'}</dt><dd>{solution}</dd></div>}
          </dl>
          {criteria && <div className="review-detail"><h4>Критерии самопроверки</h4><ul>{criteria.map((c, i) => <li key={i}>{c}</li>)}</ul></div>}
          {explanation && <div className="review-detail"><h4>Пояснение</h4><p>{explanation}</p></div>}
        </article>
      ))}
      <button className="lesson-secondary" type="button" onClick={onBack}>К материалу</button>
    </div>
  );
}

function LessonAttempt({ module, exercises, token, onBack }) {
  const [step, setStep] = useState(0);
  const [answers, setAnswers] = useState([]);
  const [confirmFinish, setConfirmFinish] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [review, setReview] = useState(null);
  const questionId = useId();
  const currentHeading = useRef(null);
  const request = useRef(null);
  const attempt = useRef(null);
  const total = exercises.length;
  const exercise = exercises[step];
  const answered = exercises.filter((item, index) => hasAnswer(item, answers[index])).length;
  const canFinish = answered === total || step + 1 === total;

  useEffect(() => {
    currentHeading.current?.focus();
  }, [step, confirmFinish, review]);
  useEffect(() => () => request.current?.abort(), []);

  function goTo(index) {
    setStep(index);
    setConfirmFinish(false);
    setError('');
  }

  async function finish() {
    if (request.current || review) return;
    if (answered < total && !confirmFinish) {
      setConfirmFinish(true);
      return;
    }
    const controller = new AbortController();
    request.current = controller;
    setPending(true);
    setError('');
    try {
      // Повторная отправка после обрыва связи не должна дважды пополнять словарь.
      // Если ответы изменились, это уже другая попытка.
      const submitted = collectAnswers(exercises, answers);
      const signature = JSON.stringify(submitted);
      if (attempt.current?.signature !== signature) {
        attempt.current = { signature, key: newRequestKey() };
      }
      const items = await submitModuleResults(module.id, submitted, {
        token, key: attempt.current.key, signal: controller.signal,
      });
      setReview(buildReview(exercises, answers, items));
    } catch (error) {
      if (!controller.signal.aborted) setError(error.message);
    } finally {
      request.current = null;
      if (!controller.signal.aborted) setPending(false);
    }
  }

  function changeAnswer(value) {
    setError('');
    setAnswers(previous => {
      const updated = [...previous];
      updated[step] = value;
      return updated;
    });
  }

  return (
    <section className="lesson">
      <header className="lesson-heading">
        <p className="lesson-meta">Урок{module.difficulty && ` · ${module.difficulty}`}</p>
        <h1 className="lesson-title">{module.title}</h1>
        <button className="lesson-secondary" type="button" onClick={onBack}>К материалу</button>
      </header>
      {review ? <LessonReview saved={Boolean(token)} review={review} headingRef={currentHeading} onBack={onBack}/> : exercise ? (
        <div className="lesson-layout">
          <article className="lesson-card" aria-labelledby={questionId}>
            {confirmFinish ? <>
              <h2 ref={currentHeading} tabIndex={-1} id={questionId} className="lesson-question">Завершить урок?</h2>
              <p className="lesson-instruction">Заполнено заданий: {answered} из {total}. Вы можете дополнить ответы или перейти к результатам. Частичные ответы тоже пройдут проверку.</p>
              <div className="lesson-actions">
                <button type="button" className="lesson-secondary" disabled={pending}
                  onClick={() => goTo(exercises.findIndex((item, i) => !hasAnswer(item, answers[i])))}>К незаполненному заданию</button>
                <button type="button" className="lesson-primary" disabled={pending} onClick={finish}>
                  {pending ? 'Проверяем…' : 'Завершить и проверить'}
                </button>
              </div>
            </> : <>
              <p className="lesson-category">{exerciseNames.get(exercise.type) ?? 'Упражнение'} · {step + 1} из {total}</p>
              <h2 ref={currentHeading} tabIndex={-1} id={questionId} className="lesson-question">{exercise.question_text}</h2>
              <p className="lesson-instruction">{exercise.instruction}</p>
              <fieldset disabled={pending} aria-labelledby={questionId}>
                <AnswerForm key={exercise.id} exercise={exercise} answer={answers[step]} onChange={changeAnswer} questionId={questionId} />
              </fieldset>
              <div className="lesson-actions">
                <button type="button" className="lesson-secondary" disabled={step === 0 || pending}
                  onClick={() => goTo(step - 1)}>Назад</button>
                {canFinish ? (
                  <button type="button" className="lesson-primary" disabled={pending} onClick={finish}>{pending ? 'Проверяем…' : 'Завершить урок'}</button>
                ) : (
                  <button type="button" className="lesson-primary" onClick={() => goTo(step + 1)}>Далее</button>
                )}
              </div>
            </>}
            {error && <p className="review-error" role="alert">{error} Ответы сохранены в этой вкладке.</p>}
          </article>
          <aside className="lesson-progress">
            <h2>Вопросы урока</h2>
            <p aria-live="polite">Заполнено заданий: {answered} из {total}</p>
            <progress className="lesson-meter" aria-label="Заполнено заданий" max={total} value={answered} />
            <nav className="question-numbers" aria-label="Перейти к вопросу">
              {exercises.map((item, i) => {
                const complete = hasAnswer(item, answers[i]);
                return <button key={item.id} type="button" className={complete ? 'answered' : ''}
                  aria-label={`Вопрос ${i + 1}, ${complete ? 'заполнен' : 'не заполнен'}`}
                  aria-current={!confirmFinish && step === i ? 'step' : undefined} disabled={pending}
                  onClick={() => goTo(i)}>
                  {i + 1}{complete && <span className="number-check"><Icon name="check" size={10}/></span>}
                </button>;
              })}
            </nav>
          </aside>
        </div>
      ) : (
        <div className="lesson-card lesson-complete">
          <h2 ref={currentHeading} tabIndex={-1}>В модуле пока нет упражнений</h2>
        </div>
      )}
    </section>
  );
}

export default function Lesson({ module, exercises, token, onBack }) {
  // Новый ID модуля сбрасывает шаг, ответы и разбор предыдущего урока.
  return <LessonAttempt key={module.id} module={module} exercises={exercises} token={token} onBack={onBack} />;
}
