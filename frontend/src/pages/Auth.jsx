// Страница входа и регистрации.
// Эндпоинты страницы:
//   POST /api/auth/login    - есть
//   POST /api/auth/register - есть
//   GET  /api/me            - есть, но отдаёт только user_id и role; полный профиль и level добавляет мок
// Нет в бэкенде:
//   POST /api/auth/forgot-password - восстановление пароля; на странице заглушка NotImplemented
//   POST /api/auth/verify-email    - подтверждение email
//   POST /api/auth/refresh         - обновление JWT; сейчас токен живёт 24 часа

import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { login, register } from '../auth/authApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import NotImplemented from '../components/NotImplemented.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import './Auth.css';

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export default function Auth() {
  const navigate = useNavigate();
  const location = useLocation();
  const { signIn, user } = useAuth();
  const [mode, setMode] = useState('login');
  const [form, setForm] = useState({ name: '', email: '', password: '' });
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [showForgot, setShowForgot] = useState(false);
  const isRegister = mode === 'register';
  const from = location.state?.from;
  const redirectTo = typeof from === 'string' && from.startsWith('/') && from !== '/auth' ? from : '/dashboard';

  useEffect(() => {
    if (user) navigate(redirectTo, { replace: true });
  }, [user, navigate, redirectTo]);

  function changeField(event) {
    const { name, value } = event.target;
    setForm((previous) => ({ ...previous, [name]: value }));
    setError('');
  }

  function switchMode(nextMode) {
    setMode(nextMode);
    setError('');
    setShowForgot(false);
  }

  async function submit(event) {
    event.preventDefault();
    if (submitting) return;

    const name = form.name.trim();
    const email = form.email.trim();
    const password = form.password;

    if (isRegister && !name) {
      setError('Введите имя.');
      return;
    }
    if (!EMAIL_PATTERN.test(email)) {
      setError('Введите корректный email.');
      return;
    }
    if (!password) {
      setError('Введите пароль.');
      return;
    }
    if (isRegister && password.length < 6) {
      setError('Пароль должен быть не короче 6 символов.');
      return;
    }

    setSubmitting(true);
    setError('');
    try {
      const session = isRegister
        ? await register({ name, email, password })
        : await login({ email, password });
      signIn(session.token, session.user);
    } catch (requestError) {
      setError(requestError?.message || 'Не удалось выполнить запрос.');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="auth-page">
          <section className="auth-card" aria-labelledby="auth-title">
            <header className="auth-heading">
              <h1 className="auth-title" id="auth-title">
                {isRegister ? 'Создайте аккаунт' : 'С возвращением'}
              </h1>
              <p className="auth-subtitle">
                {isRegister ? 'Заполните данные, чтобы начать учиться.' : 'Продолжите путь в английском.'}
              </p>
            </header>

            <form className="auth-form" onSubmit={submit} noValidate>
              {error && <div className="auth-error" role="alert">{error}</div>}

              {isRegister && (
                <label className="auth-field">
                  <span className="sr-only">Имя</span>
                  <input
                    className="auth-input"
                    name="name"
                    type="text"
                    placeholder="Имя"
                    autoComplete="name"
                    value={form.name}
                    onChange={changeField}
                    disabled={submitting}
                  />
                </label>
              )}

              <label className="auth-field">
                <span className="sr-only">Email</span>
                <input
                  className="auth-input"
                  name="email"
                  type="email"
                  placeholder="Email"
                  autoComplete="email"
                  autoCapitalize="none"
                  spellCheck="false"
                  value={form.email}
                  onChange={changeField}
                  disabled={submitting}
                />
              </label>

              <label className="auth-field">
                <span className="sr-only">Пароль</span>
                <input
                  className="auth-input"
                  name="password"
                  type="password"
                  placeholder="Пароль"
                  autoComplete={isRegister ? 'new-password' : 'current-password'}
                  value={form.password}
                  onChange={changeField}
                  disabled={submitting}
                />
              </label>

              {isRegister && (
                <p className="auth-hint">Пароль должен содержать минимум 6 символов.</p>
              )}

              <button className="ui-btn ui-btn-primary auth-submit" type="submit" disabled={submitting}>
                {submitting
                  ? (isRegister ? 'Создаём аккаунт...' : 'Входим...')
                  : (isRegister ? 'Зарегистрироваться' : 'Войти')}
              </button>
            </form>

            {!isRegister && (
              <div className="auth-forgot">
                <button className="auth-link" type="button" onClick={() => setShowForgot(true)}>
                  Забыли пароль?
                </button>
                {showForgot && (
                  <>
                    {/* TODO: заменить заглушку формой восстановления пароля, когда появится POST /api/auth/forgot-password. */}
                    <NotImplemented
                      className="auth-forgot-stub"
                      size="sm"
                      description="Восстановление пароля пока не реализовано."
                    />
                  </>
                )}
              </div>
            )}

            <p className="auth-switch">
              {isRegister ? 'Уже есть аккаунт?' : 'Нет аккаунта?'}{' '}
              <button
                className="auth-link"
                type="button"
                onClick={() => switchMode(isRegister ? 'login' : 'register')}
              >
                {isRegister ? 'Войти' : 'Зарегистрироваться'}
              </button>
            </p>
          </section>
        </main>
      </div>
    </div>
  );
}
