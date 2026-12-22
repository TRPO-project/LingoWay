// Экран задания дня.
// API страницы:
//   GET  /api/me/daily-task                    - сегодняшнее задание и его пункты.
//   POST /api/me/daily-task/items/{id}/answer - ответ на пункт.
// Состав задания и проверку ответов выполняет backend. Формат word_recall
// поддерживается общим TestPlayer: пользователь сам отмечает, помнит ли слово.

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { answerDailyTaskItem, getDailyTask } from '../api/dailyTaskApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import TestPlayer from '../features/test-player/TestPlayer.jsx';
import './DailyTask.css';

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

export default function DailyTask() {
  const { token, signOut } = useAuth();
  const [task, setTask] = useState(null);
  const [pendingItems, setPendingItems] = useState([]);
  const [finished, setFinished] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');
    setFinished(false);

    getDailyTask(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        const pending = payload.items.filter((item) => !item.answered);
        setTask(payload);
        setPendingItems(pending);
        setFinished(payload.items.length > 0 && pending.length === 0);
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить задание дня.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, attempt]);

  async function submitAnswer(item, response) {
    try {
      const outcome = await answerDailyTaskItem(token, item.id, response);
      setTask((current) => (
        current ? { ...current, ...outcome.daily_task } : current
      ));
      return {
        ...outcome.item,
        feedback: outcome.item.explanation,
      };
    } catch (requestError) {
      if (isAuthError(requestError)) signOut();
      // Другая вкладка или предыдущая попытка уже сохранила ответ.
      if (requestError?.code === 'ITEM_ALREADY_ANSWERED') setAttempt(value => value + 1);
      throw requestError;
    }
  }

  function finish() {
    setFinished(true);
    window.scrollTo(0, 0);
  }

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="daily-page">
          <Link className="daily-back" to="/dashboard">← К дашборду</Link>
          <header className="daily-head">
            <p className="daily-kicker">Задание дня</p>
            <h1 className="daily-title">Задание дня</h1>
            <p className="daily-lead">
              Пять коротких пунктов: слова из вашего словаря и задания по уровню.
            </p>
          </header>

          {loading && (
            <div className="daily-state" role="status">Загружаем задание дня...</div>
          )}

          {!loading && error && (
            <div className="daily-state daily-state--error" role="alert">
              <p>{error}</p>
              <div className="daily-state-actions">
                <button
                  className="ui-btn ui-btn-primary"
                  type="button"
                  onClick={() => setAttempt((value) => value + 1)}
                >
                  Повторить
                </button>
                <Link className="ui-btn ui-btn-secondary" to="/dashboard">На дашборд</Link>
              </div>
            </div>
          )}

          {!loading && !error && task && (
            <>
              <div className="daily-progress" aria-label="Прогресс задания дня">
                <span className="daily-chip">
                  Выполнено: {task.completed_items} из {task.total_items}
                </span>
                <span className="daily-chip">
                  Правильно: {task.correct_items}
                </span>
              </div>

              {finished ? (
                <section className="daily-result" aria-labelledby="daily-result-title">
                  <p className="daily-result-kicker">Задание дня</p>
                  <h2 className="daily-result-title" id="daily-result-title">
                    На сегодня готово
                  </h2>
                  <p className="daily-result-lead">
                    Правильных ответов: {task.correct_items} из {task.total_items}.
                    Прогресс и активность обновлены в дашборде.
                  </p>
                  <div className="daily-result-actions">
                    <Link className="ui-btn ui-btn-primary" to="/dashboard">
                      На дашборд
                    </Link>
                    <Link className="ui-btn ui-btn-secondary" to="/practice">
                      К практике
                    </Link>
                  </div>
                </section>
              ) : pendingItems.length > 0 ? (
                <TestPlayer
                  exercises={pendingItems}
                  onSubmit={submitAnswer}
                  onFinish={finish}
                />
              ) : (
                <div className="daily-state">
                  <p>На сегодня заданий нет. Добавьте слова в личный словарь для повторения.</p>
                  <Link className="ui-btn ui-btn-secondary" to="/progress">В словарь</Link>
                </div>
              )}
            </>
          )}
        </main>
      </div>
    </div>
  );
}
