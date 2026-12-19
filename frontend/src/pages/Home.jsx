// Главная страница: лендинг для гостей и новых пользователей, дашборд для прошедших Placement Test.
// API страницы:
//   GET /api/placement-test/status - маршрут описан в контракте, пока только мок.
// Нет в реальном API:
//   сохранение статуса Placement Test и настоящий экран дашборда.

import { useEffect, useState } from 'react';
import { getPlacementStatus } from '../api/placementApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import Dashboard from './Dashboard.jsx';
import Landing from './Landing.jsx';
import '../auth/RequirePlacement.css';

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

export default function Home() {
  const { token, signOut } = useAuth();
  const [status, setStatus] = useState(token ? 'loading' : 'landing');
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) {
      setStatus('landing');
      setError('');
      return undefined;
    }
    const controller = new AbortController();
    let active = true;
    setStatus('loading');
    setError('');

    getPlacementStatus(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        setStatus(payload.completed ? 'dashboard' : 'landing');
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось проверить статус Placement Test.');
        setStatus('error');
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, attempt]);

  if (!token || status === 'landing') return <Landing />;
  if (status === 'dashboard') return <Dashboard />;

  if (status === 'error') {
    return (
      <div className="ui-page">
        <div className="ui-container">
          <SiteHeader />
          <main className="placement-gate">
            <h1 className="placement-gate-title">Не удалось проверить Placement Test</h1>
            <p className="placement-gate-text" role="alert">{error}</p>
            <div className="placement-gate-actions">
              <button
                className="ui-btn ui-btn-primary"
                type="button"
                onClick={() => setAttempt((value) => value + 1)}
              >
                Повторить
              </button>
            </div>
          </main>
        </div>
      </div>
    );
  }

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="placement-gate">
          <h1 className="placement-gate-title">Проверяем Placement Test</h1>
          <p className="placement-gate-text" role="status">Пожалуйста, подождите.</p>
        </main>
      </div>
    </div>
  );
}
