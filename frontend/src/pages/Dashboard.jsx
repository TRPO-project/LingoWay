// Пользовательский дашборд.
// API страницы:
//   GET /api/me/dashboard - только мок; нет в OpenAPI и реальном API, вынесен в раздел
//                           "Необходимо реализовать API" в docs/CONTRACTS.md.
//   GET /api/me - реальный ответ содержит только user_id и role; имя и уровень добавляет мок.
// Нет в OpenAPI и реальном API:
//   GET /api/me/dashboard
//   GET/PATCH /api/me/preferences - мок, вынесен в раздел "Необходимо реализовать API".
//   GET /api/lessons, GET /api/lessons/{id} - моки, вынесены в тот же раздел.
//   прогресс, streak, минуты, слова, текущий урок программы, рекомендации, аудирование и повторение слов.
// TODO(backend): заменить статичные значения дашборда настоящим прогрессом пользователя.

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getDashboard } from '../api/dashboardApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import './Dashboard.css';

const numberFormat = new Intl.NumberFormat('ru-RU');

const weeklyStatusLabels = {
  on_track: 'В графике',
  ahead: 'С опережением',
  behind: 'Отстаёте',
};

function formatNumber(value) {
  const number = Number(value);
  return Number.isFinite(number) ? numberFormat.format(number) : '0';
}

function dayWord(count) {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) return 'день';
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return 'дня';
  return 'дней';
}

function greetingForHour(hour) {
  if (hour >= 5 && hour < 12) return 'Доброе утро';
  if (hour >= 12 && hour < 18) return 'Добрый день';
  return 'Добрый вечер';
}

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

export default function Dashboard() {
  const { token, user, signOut } = useAuth();
  const [dashboard, setDashboard] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');

    getDashboard(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        setDashboard(payload);
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить дашборд.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, attempt]);

  const firstName = (user?.name || '').trim().split(/\s+/)[0] || 'друг';
  const streak = dashboard?.streak;
  const weekly = dashboard?.weekly_progress;
  const words = dashboard?.words_learned;
  const minutes = dashboard?.minutes;
  const continueLearning = dashboard?.continue_learning;
  const todayActions = dashboard?.today_actions || [];

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="dashboard-page" aria-labelledby="dashboard-greeting">
          <header className="dashboard-head">
            <h1 className="dashboard-title" id="dashboard-greeting">
              {greetingForHour(new Date().getHours())}, {firstName}
            </h1>
            {dashboard && streak && (
              <p className="dashboard-subtitle">
                {streak.days > 0
                  ? `Вы занимаетесь ${streak.days} ${dayWord(streak.days)} подряд.`
                  : 'Начните серию сегодня.'}
              </p>
            )}
          </header>

          {loading && (
            <div className="dashboard-state" role="status">Загружаем дашборд...</div>
          )}

          {!loading && error && (
            <div className="dashboard-state dashboard-state--error" role="alert">
              <p>{error}</p>
              <button
                className="ui-btn ui-btn-primary"
                type="button"
                onClick={() => setAttempt((value) => value + 1)}
              >
                Повторить
              </button>
            </div>
          )}

          {!loading && !error && dashboard && (
            <>
              <section className="dashboard-stats" aria-label="Статистика обучения">
                <article className="dashboard-stat">
                  <strong className="dashboard-stat-value">
                    {streak.days} {dayWord(streak.days)}
                  </strong>
                  <span className="dashboard-stat-label">Текущая серия</span>
                  <span className="dashboard-stat-delta">+{formatNumber(streak.today)} сегодня</span>
                </article>
                <article className="dashboard-stat">
                  <strong className="dashboard-stat-value">{formatNumber(weekly.percent)}%</strong>
                  <span className="dashboard-stat-label">Прогресс за неделю</span>
                  <span
                    className={'dashboard-stat-delta' + (weekly.status === 'behind' ? ' dashboard-stat-delta--warning' : '')}
                  >
                    {weeklyStatusLabels[weekly.status] || weekly.status}
                  </span>
                </article>
                <article className="dashboard-stat">
                  <strong className="dashboard-stat-value">{formatNumber(words.total)}</strong>
                  <span className="dashboard-stat-label">Слов выучено</span>
                  <span className="dashboard-stat-delta">
                    +{formatNumber(words.this_week)} за неделю
                  </span>
                </article>
                <article className="dashboard-stat">
                  <strong className="dashboard-stat-value">{formatNumber(minutes.total)}</strong>
                  <span className="dashboard-stat-label">Минут</span>
                  <span className="dashboard-stat-delta">
                    +{formatNumber(minutes.this_week)} за неделю
                  </span>
                </article>
              </section>

              <div className="dashboard-grid">
                <section className="dashboard-card dashboard-continue" aria-labelledby="continue-title">
                  <h2 className="dashboard-card-title" id="continue-title">Продолжить обучение</h2>
                  {continueLearning ? (
                    <>
                      <p className="dashboard-continue-unit">
                        {continueLearning.unit} · {continueLearning.unit_title}
                      </p>
                      <span className="dashboard-chip">
                        Урок {continueLearning.lesson_number} / {continueLearning.lesson_count}
                      </span>
                      <h3 className="dashboard-continue-title">{continueLearning.title}</h3>
                      {continueLearning.skills?.length > 0 && (
                        <p className="dashboard-continue-skills">
                          {continueLearning.skills.join(' · ')}
                        </p>
                      )}
                      <Link
                        className="ui-btn ui-btn-primary dashboard-continue-button"
                        to={`/lessons/${continueLearning.lesson_id}`}
                      >
                        Продолжить
                      </Link>
                    </>
                  ) : (
                    <>
                      <p className="dashboard-continue-unit">Первый урок</p>
                      <h3 className="dashboard-continue-title">Начните обучение</h3>
                      <p className="dashboard-continue-skills">
                        Выберите первый урок в разделе практики.
                      </p>
                      <Link className="ui-btn ui-btn-primary" to="/practice">
                        Начать
                      </Link>
                    </>
                  )}
                </section>

                <section className="dashboard-card dashboard-today" aria-labelledby="today-title">
                  <h2 className="dashboard-card-title" id="today-title">Сегодня</h2>
                  <p className="dashboard-today-subtitle">Следующие шаги</p>
                  {todayActions.length > 0 ? (
                    <ul className="dashboard-today-list">
                      {todayActions.map((action) => (
                        <li key={action.id}>
                          {action.href ? (
                            <Link className="dashboard-action" to={action.href}>
                              <span>{action.title}</span>
                              <span className="dashboard-action-arrow" aria-hidden="true">→</span>
                            </Link>
                          ) : (
                            <span className="dashboard-action dashboard-action--static">
                              <span>{action.title}</span>
                            </span>
                          )}
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p className="dashboard-today-empty">Пока нет рекомендаций.</p>
                  )}
                </section>
              </div>
            </>
          )}
        </main>
      </div>
    </div>
  );
}
