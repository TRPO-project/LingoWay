// Экран программы обучения: юниты, статусы и переходы к урокам.
// API страницы:
//   GET  /api/me/program - текущая программа пользователя.
//   POST /api/me/program - создать программу или перегенерировать её.
// Без завершённого Placement Test оба запроса вернут 409 PLACEMENT_REQUIRED.
// В программу попадают только курсовые модули, созданные администратором.

import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { generateProgram, getProgram } from '../api/programApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import './Program.css';

const statusLabels = {
  done: 'Пройдено',
  in_progress: 'В процессе',
  locked: 'Закрыто',
};

const actionLabels = {
  done: 'Повторить',
  in_progress: 'Продолжить',
  locked: 'Предпросмотр',
};

function taskWord(count) {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) return 'задание';
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return 'задания';
  return 'заданий';
}

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

export default function Program() {
  const { token, signOut } = useAuth();
  const navigate = useNavigate();
  const [program, setProgram] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [generating, setGenerating] = useState(false);
  const [generateError, setGenerateError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');
    setGenerateError('');

    getProgram(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        setProgram(payload);
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        if (requestError?.code === 'PLACEMENT_REQUIRED') {
          navigate('/placement-test', { replace: true });
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить программу обучения.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, navigate, attempt]);

  async function createProgram() {
    if (generating) return;
    setGenerating(true);
    setGenerateError('');
    try {
      const payload = await generateProgram(token);
      setProgram(payload);
    } catch (requestError) {
      if (isAuthError(requestError)) {
        signOut();
        return;
      }
      if (requestError?.code === 'PLACEMENT_REQUIRED') {
        navigate('/placement-test', { replace: true });
        return;
      }
      setGenerateError(requestError?.message || 'Не удалось создать программу обучения.');
    } finally {
      setGenerating(false);
    }
  }

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="program-page">
          {loading && (
            <div className="program-state" role="status">Загружаем программу обучения...</div>
          )}

          {!loading && error && (
            <div className="program-state program-state--error" role="alert">
              <p>{error}</p>
              <div className="program-state-actions">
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

          {!loading && !error && program && (
            <>
              <header className="program-head">
                <h1 className="program-title">
                  Программа обучения {program.from_level} → {program.to_level}
                </h1>
                <span className="program-progress">{program.progress_percent}% пройдено</span>
              </header>

              {generateError && (
                <div className="program-state program-state--error" role="alert">
                  <p>{generateError}</p>
                </div>
              )}

              {program.units.length === 0 ? (
                program.generated_at ? (
                  <div className="program-state">
                    <p>Для вашего уровня пока нет готовых уроков. Вы можете создать упражнения по своему тексту.</p>
                    <div className="program-state-actions">
                      <button
                        className="ui-btn ui-btn-primary"
                        type="button"
                        onClick={createProgram}
                        disabled={generating}
                      >
                        {generating ? 'Обновляем программу...' : 'Обновить программу'}
                      </button>
                      <Link className="ui-btn ui-btn-primary" to="/generate">Создать упражнения</Link>
                      <Link className="ui-btn ui-btn-secondary" to="/topics">
                        Изменить цели
                      </Link>
                    </div>
                  </div>
                ) : (
                  <div className="program-state">
                    <p>Программа ещё не создана. Создайте её по выбранным целям обучения.</p>
                    <div className="program-state-actions">
                      <button
                        className="ui-btn ui-btn-primary"
                        type="button"
                        onClick={createProgram}
                        disabled={generating}
                      >
                        {generating ? 'Создаём программу...' : 'Создать программу'}
                      </button>
                      <Link className="ui-btn ui-btn-secondary" to="/topics">
                        Изменить цели
                      </Link>
                    </div>
                  </div>
                )
              ) : (
                <ol className="program-units">
                  {program.units.map((unit, index) => {
                    const status = unit.status;
                    const actionLabel = actionLabels[status] || 'Открыть';
                    const actionClass = status === 'in_progress'
                      ? 'ui-btn ui-btn-primary'
                      : 'ui-btn ui-btn-secondary';
                    const position = unit.position ?? index + 1;
                    return (
                      <li key={unit.id} className="program-unit">
                        <span className={'program-unit-status is-' + status}>
                          {statusLabels[status] || actionLabel}
                        </span>
                        <h2 className="program-unit-title">
                          {position}. {unit.title}
                        </h2>
                        <span className="program-unit-meta">
                          {unit.completed_lessons} / {unit.total_lessons} {taskWord(unit.total_lessons)}
                        </span>
                        {unit.lesson_id ? (
                          <Link
                            className={actionClass + ' program-unit-action'}
                            to={`/lessons/${unit.lesson_id}`}
                          >
                            {actionLabel}
                          </Link>
                        ) : (
                          <button
                            className={actionClass + ' program-unit-action'}
                            type="button"
                            disabled
                          >
                            {actionLabel}
                          </button>
                        )}
                      </li>
                    );
                  })}
                </ol>
              )}
            </>
          )}
        </main>
      </div>
    </div>
  );
}
