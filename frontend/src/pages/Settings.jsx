// Экран настроек профиля.
// API страницы:
//   GET   /api/me/settings - только мок; нет в OpenAPI и реальном API.
//   PATCH /api/me/settings - только мок; нет в OpenAPI и реальном API.
//   GET /api/me - email для карточки «Аккаунт» приходит из AuthContext; реальный
//                 ответ содержит только user_id и role, поля добавляет мок.
// Маршруты вынесены в раздел "Необходимо реализовать API" в docs/CONTRACTS.md.
// Нет в OpenAPI и реальном API:
//   смена пароля, подключённые аккаунты и удаление аккаунта. Сейчас это заглушки.

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getSettings, updateSettings } from '../api/settingsApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import NotImplemented from '../components/NotImplemented.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import {
  dailyGoalLabel,
  dailyGoals,
  difficulties,
  difficultyLabels,
  languageVariantLabels,
  languageVariants,
  notificationsLabel,
} from '../features/profile-settings/options.js';
import './Settings.css';

function isAuthError(error) {
  return error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED');
}

function nextInCycle(values, current) {
  const index = values.indexOf(current);
  return values[(index + 1) % values.length];
}

export default function Settings() {
  const { token, user, signOut } = useAuth();
  const [settings, setSettings] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [saveError, setSaveError] = useState('');
  const [saving, setSaving] = useState(false);
  const [accountNotice, setAccountNotice] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);
    setError('');

    getSettings(token, { signal: controller.signal })
      .then((payload) => {
        if (!active) return;
        setSettings(payload);
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (isAuthError(requestError)) {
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
  }, [token, signOut, attempt]);

  async function changeSetting(key, value) {
    if (!settings || saving) return;
    const next = { ...settings, [key]: value };
    setSaving(true);
    setSaveError('');
    try {
      const saved = await updateSettings(token, next);
      setSettings(saved);
    } catch (requestError) {
      if (isAuthError(requestError)) {
        signOut();
        return;
      }
      setSaveError(requestError?.message || 'Не удалось сохранить настройки.');
    } finally {
      setSaving(false);
    }
  }

  function showAccountNotice(message) {
    setAccountNotice(message);
  }

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="settings-page">
          {loading && (
            <div className="settings-state" role="status">Загружаем настройки...</div>
          )}

          {!loading && error && (
            <div className="settings-state settings-state--error" role="alert">
              <p>{error}</p>
              <div className="settings-state-actions">
                <button
                  className="ui-btn ui-btn-primary"
                  type="button"
                  onClick={() => setAttempt((value) => value + 1)}
                >
                  Повторить
                </button>
                <Link className="ui-btn ui-btn-secondary" to="/profile">К профилю</Link>
              </div>
            </div>
          )}

          {!loading && !error && settings && (
            <>
              <header className="settings-head">
                <h1 className="settings-title">Настройки</h1>
              </header>

              {saveError && <div className="settings-error" role="alert">{saveError}</div>}

              <div className="settings-grid">
                <section className="settings-card" aria-labelledby="settings-learning-title">
                  <h2 className="settings-card-title" id="settings-learning-title">Обучение</h2>
                  <p className="settings-card-subtitle">Настройте обучение под себя</p>
                  <div className="settings-rows">
                    <button
                      className="settings-row"
                      type="button"
                      onClick={() => changeSetting('daily_goal_minutes', nextInCycle(dailyGoals, settings.daily_goal_minutes))}
                      disabled={saving}
                    >
                      <span className="settings-row-label">Дневная цель</span>
                      <span className="settings-row-value">{dailyGoalLabel(settings.daily_goal_minutes)}</span>
                      <span className="settings-row-chevron" aria-hidden="true">›</span>
                    </button>
                    <button
                      className="settings-row"
                      type="button"
                      onClick={() => changeSetting('notifications', !settings.notifications)}
                      disabled={saving}
                    >
                      <span className="settings-row-label">Уведомления</span>
                      <span className="settings-row-value">{notificationsLabel(settings.notifications)}</span>
                      <span className="settings-row-chevron" aria-hidden="true">›</span>
                    </button>
                    <button
                      className="settings-row"
                      type="button"
                      onClick={() => changeSetting('difficulty', nextInCycle(difficulties, settings.difficulty))}
                      disabled={saving}
                    >
                      <span className="settings-row-label">Сложность</span>
                      <span className="settings-row-value">
                        {difficultyLabels[settings.difficulty] || settings.difficulty}
                      </span>
                      <span className="settings-row-chevron" aria-hidden="true">›</span>
                    </button>
                    <button
                      className="settings-row"
                      type="button"
                      onClick={() => changeSetting('language_variant', nextInCycle(languageVariants, settings.language_variant))}
                      disabled={saving}
                    >
                      <span className="settings-row-label">Вариант английского</span>
                      <span className="settings-row-value">
                        {languageVariantLabels[settings.language_variant] || settings.language_variant}
                      </span>
                      <span className="settings-row-chevron" aria-hidden="true">›</span>
                    </button>
                  </div>
                </section>

                <section className="settings-card" aria-labelledby="settings-account-title">
                  <h2 className="settings-card-title" id="settings-account-title">Аккаунт</h2>
                  <p className="settings-card-subtitle">Безопасность и доступ</p>
                  <div className="settings-rows">
                    <div className="settings-account-row">
                      <span>Email</span>
                      <span className="settings-account-value">{user?.email || 'не указан'}</span>
                    </div>
                    <button
                      className="settings-account-row settings-account-button"
                      type="button"
                      onClick={() => showAccountNotice('Смена пароля пока не реализована.')}
                    >
                      Пароль
                    </button>
                    <button
                      className="settings-account-row settings-account-button"
                      type="button"
                      onClick={() => showAccountNotice('Подключение внешних аккаунтов пока не реализовано.')}
                    >
                      Подключённые аккаунты
                    </button>
                    <button
                      className="settings-account-row settings-account-button settings-delete"
                      type="button"
                      onClick={() => showAccountNotice('Удаление аккаунта пока не реализовано.')}
                    >
                      Удалить аккаунт
                    </button>
                  </div>
                  {accountNotice && (
                    <NotImplemented
                      className="settings-account-notice"
                      size="sm"
                      description={accountNotice}
                    />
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
