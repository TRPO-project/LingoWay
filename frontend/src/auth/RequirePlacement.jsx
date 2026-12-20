import { useEffect, useState } from 'react';
import { Link, Navigate, useLocation } from 'react-router-dom';
import { getPlacementStatus } from '../api/placementApi.js';
import SiteHeader from '../components/SiteHeader.jsx';
import { useAuth } from './AuthContext.jsx';
import './RequirePlacement.css';

// Пускает в дашборд только после завершённого Placement Test.
// API страницы: GET /api/placement-test/status - реальный маршрут.
export default function RequirePlacement({ children }) {
  const { token, signOut } = useAuth();
  const location = useLocation();
  const [status, setStatus] = useState('loading');
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setStatus('loading');
    setError('');

    getPlacementStatus(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        setStatus(payload.completed ? 'completed' : 'incomplete');
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (requestError?.status === 401 || (requestError?.status === 403 && requestError?.code === 'ACCOUNT_BLOCKED')) {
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

  if (!token) {
    return (
      <Navigate
        to="/auth"
        replace
        state={{ from: location.pathname + location.search }}
      />
    );
  }
  if (status === 'incomplete') return <Navigate to="/placement-test" replace />;
  if (status === 'completed') return children;

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="placement-gate">
          {status === 'error' ? (
            <>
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
                <Link className="ui-btn ui-btn-secondary" to="/">На главную</Link>
              </div>
            </>
          ) : (
            <>
              <h1 className="placement-gate-title">Проверяем Placement Test</h1>
              <p className="placement-gate-text" role="status">Пожалуйста, подождите.</p>
            </>
          )}
        </main>
      </div>
    </div>
  );
}
