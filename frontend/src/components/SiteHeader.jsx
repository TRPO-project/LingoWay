import { Link, NavLink } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext.jsx';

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
