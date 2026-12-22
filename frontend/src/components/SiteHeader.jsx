import { Link, NavLink } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext.jsx';
import { useGeneration } from '../features/llm-testing/GenerationContext.jsx';
import Icon from '../features/llm-testing/Icon.jsx';

const navItems = [
  { to: '/program', label: 'Обучение' },
  { to: '/practice', label: 'Практика' },
  { to: '/materials', label: 'Материалы' },
  { to: '/progress', label: 'Прогресс' },
  { to: '/llm-testing', label: 'Генерация' },
];

function userInitial(user) {
  const source = (user?.name || user?.email || 'A').trim();
  return source ? source[0].toUpperCase() : 'A';
}

const generationLabels = {
  material: 'Подготовка', module: 'Генерация', exercises: 'Загрузка',
  ready: 'Урок готов', error: 'Ошибка', paused: 'Пауза',
};

function GenerationStatus() {
  const { phase, busy, dismissed, dismiss } = useGeneration();
  if (dismissed || phase === 'idle') return null;
  const label = generationLabels[phase];
  const ready = phase === 'ready';
  const hint = ready ? 'Открыть готовый урок' : 'Перейти к генерации упражнений';
  return <div className={`ui-generation is-${phase}`}>
    <Link to={ready ? '/lesson' : '/generate'} title={hint} aria-label={`${label}. ${hint}`}>
      {busy ? <span className="ui-generation-spinner" aria-hidden="true" />
        : <Icon name={ready ? 'check' : phase === 'paused' ? 'minus' : 'alert'} size={15} />}
      <span aria-live="polite" aria-atomic="true">{label}</span>
    </Link>
    {!busy && <button type="button" onClick={dismiss} aria-label="Скрыть уведомление о генерации"
      title="Скрыть уведомление о генерации">×</button>}
  </div>;
}

export default function SiteHeader() {
  const { user } = useAuth();

  return (
    <header className="ui-header">
      <Link className="ui-logo" to="/" aria-label="LingoWay, на главную">
        LingoWay
      </Link>
      <nav className="ui-nav" aria-label="Основные разделы">
        {navItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) => 'ui-nav-link' + (isActive ? ' is-active' : '')}
          >
            {item.label}
          </NavLink>
        ))}
        {user?.role === 'admin' && <NavLink className="ui-nav-link" to="/admin">Управление</NavLink>}
      </nav>
      <div className="ui-user">
        <GenerationStatus />
        {user ? (
          <>
            {user.level && <span className="ui-level">{user.level}</span>}
            <Link className="ui-avatar" to="/profile" aria-label="Профиль">
              {userInitial(user)}
            </Link>
          </>
        ) : (
          <Link className="ui-login" to="/auth">
            Войти
          </Link>
        )}
      </div>
    </header>
  );
}
