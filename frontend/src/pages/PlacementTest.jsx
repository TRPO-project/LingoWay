// Экран Placement Test: адаптивные вопросы и итог.
// API страницы:
//   GET  /api/placement-test/status - пройден ли тест.
//   POST /api/placement-test/start  - новая сессия или текущий неотвеченный вопрос.
//   POST /api/placement-test/answer - отправка ответа и следующий вопрос или итог.
// Все маршруты реальные. После завершения уровень сохраняется в профиле пользователя.

import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  answerPlacement,
  getPlacementStatus,
  startPlacement,
} from '../api/placementApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import TestPlayer from '../features/test-player/TestPlayer.jsx';
import './PlacementTest.css';

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

export default function PlacementTest() {
  const { token, user, signOut, updateUser } = useAuth();
  const navigate = useNavigate();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [view, setView] = useState(null);
  const [result, setResult] = useState(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');
    setView(null);
    setResult(null);

    async function load() {
      try {
        const status = await getPlacementStatus(token, { signal: controller.signal });
        if (!active) return;
        if (status.completed) {
          navigate('/topics', { replace: true });
          return;
        }
        const next = await startPlacement(token, { signal: controller.signal });
        if (!active) return;
        if (next.completed) {
          navigate('/topics', { replace: true });
          return;
        }
        setView(next);
      } catch (requestError) {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить Placement Test.');
      } finally {
        if (active) setLoading(false);
      }
    }

    load();
    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, navigate, attempt]);

  async function checkAnswer(exercise, response) {
    try {
      const next = await answerPlacement(token, exercise.id, response);
      if (next.completed) {
        if (next.level && user) {
          updateUser({ ...user, level: next.level });
        }
        setResult(next);
        setView(null);
      } else {
        setView(next);
      }
      return next;
    } catch (requestError) {
      if (isAuthError(requestError)) signOut();
      throw requestError;
    }
  }

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="placement-page">
          <header className="placement-head">
            <p className="placement-kicker">Placement Test</p>
            <h1 className="placement-title">Определим ваш уровень</h1>
            <p className="placement-lead">
              Ответьте на несколько вопросов. По итогам мы подберём подходящую программу.
            </p>
          </header>

          {loading && (
            <div className="placement-state" role="status">Загружаем Placement Test...</div>
          )}

          {!loading && error && (
            <div className="placement-state placement-state--error" role="alert">
              <p>{error}</p>
              <div className="placement-state-actions">
                <button
                  className="ui-btn ui-btn-primary"
                  type="button"
                  onClick={() => setAttempt((value) => value + 1)}
                >
                  Повторить
                </button>
                <Link className="ui-btn ui-btn-secondary" to="/">На главную</Link>
              </div>
            </div>
          )}

          {!loading && !error && result && (
            <section className="placement-result" aria-labelledby="placement-result-title">
              <p className="placement-result-kicker">Placement Test</p>
              <h2 className="placement-result-title" id="placement-result-title">Тест завершён</h2>
              <p className="placement-result-label">Ваш уровень</p>
              <strong className="placement-result-level">{result.level}</strong>
              <p className="placement-result-meta">
                Правильных ответов: {result.correct} из {result.total}
              </p>
              <Link className="ui-btn ui-btn-primary placement-result-action" to="/topics">
                Продолжить
              </Link>
            </section>
          )}

          {!loading && !error && !result && view?.question && (
            <TestPlayer
              key={`${view.step}:${view.question.id}`}
              exercises={[view.question]}
              onSubmit={checkAnswer}
              progress={{
                current: view.step,
                total: view.total_questions,
                checked: view.answered_count,
              }}
              revealFeedback={false}
            />
          )}
        </main>
      </div>
    </div>
  );
}
