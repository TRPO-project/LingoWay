// Экран профиля пользователя.
// API страницы:
//   GET /api/me/profile - только мок; нет в OpenAPI и реальном API, вынесен в раздел
//                         "Необходимо реализовать API" в docs/CONTRACTS.md.
//   GET /api/me - имя, email и уровень приходят из AuthContext; реальный ответ
//                 содержит только user_id и role, поля добавляет мок.
// Нет в OpenAPI и реальном API:
//   редактирование имени и аватара, отдельный профиль пользователя.

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getProfile } from '../api/profileApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import {
  difficultyLabels,
  languageVariantLabels,
  notificationsLabel,
} from '../features/profile-settings/options.js';
import './Profile.css';

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

function userInitial(user) {
  const source = (user?.name || user?.email || 'A').trim();
  return source ? source[0].toUpperCase() : 'A';
}

export default function Profile() {
  const { token, user, signOut } = useAuth();
  const [profile, setProfile] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');

    getProfile(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        setProfile(payload);
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить профиль.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut, attempt]);

  const name = user?.name || user?.email || 'Пользователь';
  const level = user?.level || 'B2';
  const preferences = profile?.preferences || {};

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="profile-page" aria-label="Профиль">
          {loading && (
            <div className="profile-state" role="status">Загружаем профиль...</div>
          )}

          {!loading && error && (
            <div className="profile-state profile-state--error" role="alert">
              <p>{error}</p>
              <div className="profile-state-actions">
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

          {!loading && !error && profile && (
            <>
              <section className="profile-hero" aria-labelledby="profile-name">
                <span className="profile-avatar" aria-hidden="true">{userInitial(user)}</span>
                <div className="profile-identity">
                  <h1 className="profile-name" id="profile-name">{name}</h1>
                  <p className="profile-meta">Английский · {level}</p>
                </div>
                <Link className="ui-btn ui-btn-secondary profile-edit" to="/settings">
                  Редактировать профиль
                </Link>
              </section>

              <div className="profile-grid">
                <section className="profile-card" aria-labelledby="profile-goals-title">
                  <h2 className="profile-card-title" id="profile-goals-title">Учебные цели</h2>
                  <p className="profile-card-subtitle">Текущий фокус</p>
                  {profile.learning_goals.length > 0 ? (
                    <ul className="profile-goals">
                      {profile.learning_goals.map((goal) => (
                        <li key={goal} className="profile-goal">
                          <span className="profile-goal-check" aria-hidden="true">✓</span>
                          <span>{goal}</span>
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p className="profile-empty">Цели пока не выбраны.</p>
                  )}
                </section>

                <section className="profile-card" aria-labelledby="profile-preferences-title">
                  <h2 className="profile-card-title" id="profile-preferences-title">Предпочтения</h2>
                  <p className="profile-card-subtitle">Персонализация обучения</p>
                  <div className="profile-preferences">
                    <Link className="profile-preference" to="/settings">
                      <span>Ежедневные напоминания</span>
                      <span className="profile-preference-value">
                        {notificationsLabel(preferences.notifications)}
                      </span>
                      <span className="profile-preference-arrow" aria-hidden="true">›</span>
                    </Link>
                    <Link className="profile-preference" to="/settings">
                      <span>Сложность</span>
                      <span className="profile-preference-value">
                        {difficultyLabels[preferences.difficulty] || preferences.difficulty}
                      </span>
                      <span className="profile-preference-arrow" aria-hidden="true">›</span>
                    </Link>
                    <Link className="profile-preference" to="/settings">
                      <span>Вариант английского</span>
                      <span className="profile-preference-value">
                        {languageVariantLabels[preferences.language_variant] || preferences.language_variant}
                      </span>
                      <span className="profile-preference-arrow" aria-hidden="true">›</span>
                    </Link>
                  </div>
                </section>
              </div>
            </>
          )}
        </main>
      </div>
    </div>
  );
}
