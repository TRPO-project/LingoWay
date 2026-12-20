// Экран Placement Test: вопросы теста уровня и итог.
// API страницы:
//   GET  /api/placement-test/status       - маршрут описан в контракте, пока только мок
//   GET  /api/modules/900001/exercises    - реализовано, вопросы берутся из мок-модуля
//   POST /api/exercises/{id}/answers      - мок, в контракте есть, в бэкенде нет
//   GET  /api/answers/{id}                - мок, в контракте есть, в бэкенде нет
//   POST /api/placement-test/finish       - маршрут описан в контракте, пока только мок
// Нет в реальном API:
//   сохранение результата Placement Test, адаптивная логика и подсчёт CEFR-уровня.

import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  finishPlacement,
  getPlacementStatus,
  PLACEMENT_MODULE_ID,
} from '../api/placementApi.js';
import { getModuleExercises, submitAnswer } from '../api/testingApi.js';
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
  const [exercises, setExercises] = useState([]);
  const [result, setResult] = useState(null);
  const [finishing, setFinishing] = useState(false);
  const [finishError, setFinishError] = useState('');
  const [pendingAnswerIds, setPendingAnswerIds] = useState([]);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');

    async function load() {
      try {
        const status = await getPlacementStatus(token, { signal: controller.signal });
        if (!active) return;
        if (status.completed) {
          navigate('/dashboard', { replace: true });
          return;
        }
        const items = await getModuleExercises(PLACEMENT_MODULE_ID, {
          token,
          signal: controller.signal,
        });
        if (!active) return;
        setExercises(items);
        setLoading(false);
      } catch (requestError) {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить Placement Test.');
        setLoading(false);
      }
    }

    load();
    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, navigate]);

  async function checkAnswer(exercise, response) {
    try {
      return await submitAnswer(token, exercise.id, response);
    } catch (requestError) {
      if (isAuthError(requestError)) signOut();
      throw requestError;
    }
  }

  async function sendFinish(answerIds) {
    setPendingAnswerIds(answerIds);
    setFinishing(true);
    setFinishError('');
    try {
      const payload = await finishPlacement(token, answerIds);
      if (payload?.level && user) {
        updateUser({ ...user, level: payload.level });
      }
      setResult(payload);
    } catch (requestError) {
      if (isAuthError(requestError)) {
        signOut();
        return;
      }
      setFinishError(requestError?.message || 'Не удалось завершить Placement Test.');
    } finally {
      setFinishing(false);
    }
  }

  function handleFinish(attemptResults) {
    const answerIds = attemptResults.map((item) => item.id);
    sendFinish(answerIds);
  }

  function retryFinish() {
    if (pendingAnswerIds.length > 0) sendFinish(pendingAnswerIds);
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
              <Link className="ui-btn ui-btn-secondary" to="/">На главную</Link>
            </div>
          )}

          {!loading && !error && finishing && (
            <div className="placement-state" role="status">Подсчитываем результат...</div>
          )}

          {!loading && !error && !finishing && result && (
            <section className="placement-result" aria-labelledby="placement-result-title">
              <p className="placement-result-kicker">Placement Test</p>
              <h2 className="placement-result-title" id="placement-result-title">Тест завершён</h2>
              <p className="placement-result-label">Ваш уровень</p>
              <strong className="placement-result-level">{result.level}</strong>
              <p className="placement-result-meta">
                Правильных ответов: {result.correct} из {result.total}
              </p>
              <Link className="ui-btn ui-btn-primary placement-result-action" to="/dashboard">
                Продолжить
              </Link>
            </section>
          )}

          {!loading && !error && !finishing && !result && finishError && (
            <div className="placement-state placement-state--error" role="alert">
              <p>{finishError}</p>
              <div className="placement-state-actions">
                <button
                  className="ui-btn ui-btn-primary"
                  type="button"
                  onClick={retryFinish}
                  disabled={pendingAnswerIds.length === 0}
                >
                  Повторить
                </button>
                <button
                  className="ui-btn ui-btn-secondary"
                  type="button"
                  onClick={() => window.location.reload()}
                >
                  Начать заново
                </button>
              </div>
            </div>
          )}

          {!loading && !error && !finishing && !result && !finishError && exercises.length === 0 && (
            <div className="placement-state placement-state--error" role="alert">
              В Placement Test пока нет вопросов.
            </div>
          )}

          {!loading && !error && !finishing && !result && !finishError && exercises.length > 0 && (
            <TestPlayer
              exercises={exercises}
              onSubmit={checkAnswer}
              onFinish={handleFinish}
              revealFeedback={false}
            />
          )}
        </main>
      </div>
    </div>
  );
}
