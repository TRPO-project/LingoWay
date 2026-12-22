// Экран 04 Topics & Goals: цели и недельная нагрузка.
// Эндпоинты страницы:
//   GET   /api/me/preferences - реальный API.
//   PATCH /api/me/preferences - реальный API.
//   POST  /api/me/program     - создаёт программу после сохранения целей.
// Справочник целей и вариантов недельной нагрузки пока зашит на фронте.
// Не используется на этом экране:
//   GET /api/topics, GET/PUT /api/me/topics - реальные, но выбор тем в кадре 04 не нарисован

import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { getPreferences, savePreferences } from '../api/preferencesApi.js';
import { generateProgram } from '../api/programApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import './TopicsGoals.css';

const GOALS = [
  { id: 'travel', label: 'Путешествия' },
  { id: 'work', label: 'Работа' },
  { id: 'study', label: 'Учёба' },
  { id: 'everyday', label: 'Повседневное общение' },
  { id: 'exams', label: 'Экзамены' },
  { id: 'culture', label: 'Культура' },
];

const WEEKLY_GOALS = [
  { minutes: 15, label: '15 мин' },
  { minutes: 30, label: '30 мин' },
  { minutes: 60, label: '60 мин' },
  { minutes: 90, label: '90+ мин' },
];

const DEFAULT_GOALS = ['travel', 'work'];
const DEFAULT_WEEKLY_GOAL = 30;

const allowedGoalIds = new Set(GOALS.map((goal) => goal.id));

function normalizePreferences(payload) {
  const goals = Array.isArray(payload?.goals)
    ? [...new Set(payload.goals.filter((id) => allowedGoalIds.has(id)))]
    : DEFAULT_GOALS;
  const weeklyGoal = WEEKLY_GOALS.some((option) => option.minutes === payload?.weekly_goal_minutes)
    ? payload.weekly_goal_minutes
    : DEFAULT_WEEKLY_GOAL;
  return { goals, weeklyGoal };
}

export default function TopicsGoals() {
  const navigate = useNavigate();
  const { token, signOut } = useAuth();
  const [selectedGoals, setSelectedGoals] = useState(DEFAULT_GOALS);
  const [weeklyGoal, setWeeklyGoal] = useState(DEFAULT_WEEKLY_GOAL);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);

    getPreferences(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        const next = normalizePreferences(payload);
        setSelectedGoals(next.goals);
        setWeeklyGoal(next.weeklyGoal);
        setError('');
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (requestError?.status === 401 || (requestError?.status === 403 && requestError?.code === 'ACCOUNT_BLOCKED')) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить настройки.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut]);

  function toggleGoal(goalId) {
    setSelectedGoals((current) => (
      current.includes(goalId) ? current.filter((id) => id !== goalId) : [...current, goalId]
    ));
    setError('');
  }

  function selectWeeklyGoal(minutes) {
    setWeeklyGoal(minutes);
    setError('');
  }

  async function submit(event) {
    event.preventDefault();
    if (loading || saving || selectedGoals.length === 0) return;

    setSaving(true);
    setError('');

    const goals = GOALS.filter((goal) => selectedGoals.includes(goal.id)).map((goal) => goal.id);
    try {
      await savePreferences(token, { goals, weekly_goal_minutes: weeklyGoal });
      await generateProgram(token);
      navigate('/program', { replace: true });
    } catch (requestError) {
      if (requestError?.status === 401 || (requestError?.status === 403 && requestError?.code === 'ACCOUNT_BLOCKED')) {
        signOut();
        return;
      }
      if (requestError?.code === 'PLACEMENT_REQUIRED') {
        navigate('/placement-test', { replace: true });
        return;
      }
      setError(requestError?.message || 'Не удалось сохранить настройки.');
      setSaving(false);
    }
  }

  const disabled = loading || saving;

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="topics-page" aria-labelledby="topics-title" aria-busy={loading}>
          <h1 className="topics-title" id="topics-title">Для чего вы учите английский?</h1>

          <form className="topics-form" onSubmit={submit}>
            <div className="topics-goals" role="group" aria-label="Цели обучения">
              {GOALS.map((goal) => (
                <button
                  key={goal.id}
                  className={'topics-goal' + (selectedGoals.includes(goal.id) ? ' is-selected' : '')}
                  type="button"
                  aria-pressed={selectedGoals.includes(goal.id)}
                  onClick={() => toggleGoal(goal.id)}
                  disabled={disabled}
                >
                  {goal.label}
                </button>
              ))}
            </div>

            <section className="topics-weekly" aria-labelledby="weekly-title">
              <h2 className="topics-section-title" id="weekly-title">Цель на неделю</h2>
              <div className="topics-weekly-options" role="group" aria-labelledby="weekly-title">
                {WEEKLY_GOALS.map((option) => (
                  <button
                    key={option.minutes}
                    className={'topics-chip' + (weeklyGoal === option.minutes ? ' is-selected' : '')}
                    type="button"
                    aria-pressed={weeklyGoal === option.minutes}
                    onClick={() => selectWeeklyGoal(option.minutes)}
                    disabled={disabled}
                  >
                    {option.label}
                  </button>
                ))}
              </div>
            </section>

            <div className="topics-footer">
              {error && <div className="topics-error" role="alert">{error}</div>}
              <button
                className="ui-btn ui-btn-primary topics-submit"
                type="submit"
                disabled={disabled || selectedGoals.length === 0}
              >
                {saving ? 'Создаём план...' : 'Создать план'}
              </button>
            </div>
          </form>
        </main>
      </div>
    </div>
  );
}
