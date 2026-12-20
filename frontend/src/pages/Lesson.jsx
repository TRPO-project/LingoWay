// Экран урока: теория и лексика (если есть) -> упражнения -> итог.
// API страницы:
//   GET  /api/lessons/{lesson_id}                                  - детали урока.
//   GET  /api/lessons/{lesson_id}/exercises                        - задания урока.
//   POST /api/lessons/{lesson_id}/exercises/{exercise_id}/answers  - проверка ответа.
// Курсовые уроки не содержат теории и словаря: fields theory и vocabulary приходят пустыми.

import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { getLesson } from '../api/lessonsApi.js';
import { getLessonExercises, submitLessonAnswer } from '../api/testingApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import TestPlayer from '../features/test-player/TestPlayer.jsx';
import { exerciseTypeLabel } from '../features/test-player/exerciseTypes.js';
import './Lesson.css';

const PHASES = [
  { id: 'theory', label: 'Теория' },
  { id: 'practice', label: 'Упражнения' },
  { id: 'result', label: 'Итог' },
];

function questionWord(count) {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) return 'вопрос';
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return 'вопроса';
  return 'вопросов';
}

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

export default function LessonPage() {
  const { lessonId } = useParams();
  const { token, signOut } = useAuth();
  const navigate = useNavigate();
  const [lesson, setLesson] = useState(null);
  const [exercises, setExercises] = useState([]);
  const [phase, setPhase] = useState('theory');
  const [results, setResults] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLesson(null);
    setExercises([]);
    setPhase('theory');
    setResults([]);
    setError('');
    setLoading(true);

    async function load() {
      try {
        const lessonData = await getLesson(token, lessonId, { signal: controller.signal });
        if (!active) return;
        setLesson(lessonData);
        setPhase(
          (lessonData.theory?.length || lessonData.vocabulary?.length) ? 'theory' : 'practice',
        );
        const exerciseData = await getLessonExercises(lessonId, {
          token,
          signal: controller.signal,
        });
        if (!active) return;
        setExercises(exerciseData);
      } catch (requestError) {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        if (requestError?.code === 'PLACEMENT_REQUIRED') {
          navigate('/placement-test', { replace: true });
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить урок.');
      } finally {
        if (active) setLoading(false);
      }
    }

    load();
    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, lessonId, navigate]);

  async function checkAnswer(exercise, response) {
    try {
      return await submitLessonAnswer(token, lessonId, exercise.id, response);
    } catch (requestError) {
      if (isAuthError(requestError)) signOut();
      throw requestError;
    }
  }

  function startPractice() {
    setResults([]);
    setPhase('practice');
    window.scrollTo(0, 0);
  }

  function finishPractice(attemptResults) {
    setResults(attemptResults);
    setPhase('result');
    window.scrollTo(0, 0);
  }

  function retryPractice() {
    setResults([]);
    setPhase('practice');
    window.scrollTo(0, 0);
  }

  const hasTheory = Boolean(lesson?.theory?.length || lesson?.vocabulary?.length);
  const activePhase = phase === 'theory' && !hasTheory ? 'practice' : phase;
  const activeStep = PHASES.findIndex((item) => item.id === activePhase);
  const total = exercises.length;
  const correct = results.filter((result) => Boolean(result?.is_correct)).length;
  const score = total > 0 ? Math.round((correct / total) * 100) : 0;

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="lessonflow-page">
          <Link className="lessonflow-back" to="/practice">← К практике</Link>

          {loading && <div className="lessonflow-state">Загружаем урок...</div>}

          {!loading && !lesson && (
            <div className="lessonflow-state lessonflow-state--error" role="alert">
              {error || 'Не удалось загрузить урок.'}
            </div>
          )}

          {!loading && lesson && (
            <>
              <header className="lessonflow-head">
                <div className="lessonflow-kicker">
                  Урок · {lesson.topic_name} · {lesson.difficulty}
                </div>
                <h1 className="lessonflow-title">{lesson.title}</h1>
              </header>

              {error && <div className="lessonflow-error" role="alert">{error}</div>}

              {activePhase === 'theory' && (
                <div className="lessonflow-layout">
                  <div className="lessonflow-main">
                    <section className="lessonflow-card">
                      <h2 className="lessonflow-card-title">Теория</h2>
                      <div className="lessonflow-text">
                        {(lesson.theory || []).map((paragraph, index) => (
                          <p key={index}>{paragraph}</p>
                        ))}
                      </div>
                    </section>
                    <section className="lessonflow-card">
                      <h2 className="lessonflow-card-title">Словарь урока</h2>
                      <div className="lessonflow-vocab">
                        {(lesson.vocabulary || []).map((item) => (
                          <div className="lessonflow-vocab-item" key={item.word}>
                            <span className="lessonflow-vocab-word">{item.word}</span>
                            <span className="lessonflow-vocab-translation">{item.translation}</span>
                            {item.example && (
                              <span className="lessonflow-vocab-example">{item.example}</span>
                            )}
                          </div>
                        ))}
                      </div>
                    </section>
                  </div>

                  <aside className="lessonflow-side">
                    <h2 className="lessonflow-side-title">Ваш прогресс</h2>
                    <ol className="lessonflow-steps">
                      {PHASES.map((item, index) => {
                        const className = 'lessonflow-step'
                          + (index === activeStep ? ' is-active' : '')
                          + (index < activeStep ? ' is-done' : '');
                        return (
                          <li key={item.id} className={className}>
                            <span className="lessonflow-step-number">{index + 1}</span>
                            <span>{item.label}</span>
                          </li>
                        );
                      })}
                    </ol>
                    <p className="lessonflow-side-note">
                      В уроке {total} {questionWord(total)}.
                    </p>
                    <button
                      className="ui-btn ui-btn-primary lessonflow-start"
                      type="button"
                      onClick={startPractice}
                      disabled={total === 0}
                    >
                      Начать упражнения
                    </button>
                  </aside>
                </div>
              )}

              {activePhase === 'practice' && (
                <TestPlayer
                  exercises={exercises}
                  onSubmit={checkAnswer}
                  onFinish={finishPractice}
                />
              )}

              {activePhase === 'result' && (
                <section className="lessonflow-result" aria-labelledby="lesson-result-title">
                  <p className="lessonflow-result-kicker">Итог урока</p>
                  <h2 className="lessonflow-result-title" id="lesson-result-title">
                    {lesson.title}
                  </h2>

                  <div className="lessonflow-result-summary">
                    <div className="lessonflow-result-stat">
                      <span>Правильных ответов</span>
                      <strong>{correct} / {total}</strong>
                    </div>
                    <div className="lessonflow-result-stat">
                      <span>Результат</span>
                      <strong>{score}%</strong>
                    </div>
                  </div>

                  <div className="lessonflow-result-list">
                    {exercises.map((exercise, index) => {
                      const result = results[index];
                      const isCorrect = Boolean(result?.is_correct);
                      return (
                        <article className="lessonflow-result-row" key={exercise.id}>
                          <span
                            className={'lessonflow-result-badge' + (isCorrect ? ' is-correct' : ' is-wrong')}
                          >
                            {isCorrect ? 'Верно' : 'Ошибка'}
                          </span>
                          <div className="lessonflow-result-body">
                            <p className="lessonflow-result-meta">
                              {index + 1} · {exerciseTypeLabel(exercise.type)}
                            </p>
                            <h3 className="lessonflow-result-question">{exercise.question_text}</h3>
                            {result?.feedback && (
                              <p className="lessonflow-result-feedback">{result.feedback}</p>
                            )}
                          </div>
                        </article>
                      );
                    })}
                  </div>

                  <div className="lessonflow-result-actions">
                    <button
                      className="ui-btn ui-btn-primary"
                      type="button"
                      onClick={retryPractice}
                    >
                      Пройти ещё раз
                    </button>
                    <Link className="ui-btn ui-btn-secondary" to="/practice">
                      К практике
                    </Link>
                  </div>
                </section>
              )}
            </>
          )}
        </main>
      </div>
    </div>
  );
}
