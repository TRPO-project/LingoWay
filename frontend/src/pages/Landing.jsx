import { Link } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import DocsFooter from '../components/DocsFooter.jsx';
import './Landing.css';

// API страницы: не используются.
const learningPath = [
  { label: 'Говорение', value: 72, color: 'var(--ui-primary)' },
  { label: 'Словарный запас', value: 84, color: 'var(--ui-success)' },
  { label: 'Аудирование', value: 61, color: 'var(--ui-warning)' },
];

export default function Landing() {
  const { user } = useAuth();

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="landing-hero">
          <section className="landing-copy" aria-labelledby="landing-title">
            <h1 className="landing-title" id="landing-title">
              Умный способ учить
              <br />
              английский
            </h1>
            <p className="landing-lead">
              Персональные уроки, реальные материалы и прогресс, который видно.
            </p>
            <div className="landing-actions">
              <Link className="ui-btn ui-btn-primary" to={user ? '/placement-test' : '/auth'}
                state={user ? null : { from: '/program' }}>
                Начать обучение
              </Link>
              <Link className="ui-btn ui-btn-secondary" to="/program">
                Посмотреть программу
              </Link>
            </div>
          </section>
          <aside className="landing-path" aria-label="Пример учебного пути">
            <h2 className="landing-path-title">Ваш путь обучения</h2>
            <p className="landing-path-subtitle">План подстраивается под ваши цели</p>
            <span className="ui-level landing-path-level">B2 → C1</span>
            <ul className="landing-progress">
              {learningPath.map((item) => (
                <li key={item.label} className="landing-progress-item">
                  <span className="landing-progress-label">{item.label}</span>
                  <div
                    className="landing-progress-track"
                    role="progressbar"
                    aria-label={item.label}
                    aria-valuemin="0"
                    aria-valuemax="100"
                    aria-valuenow={item.value}
                  >
                    <div
                      className="landing-progress-fill"
                      style={{ width: item.value + '%', background: item.color }}
                    />
                  </div>
                </li>
              ))}
            </ul>
          </aside>
        </main>
        <DocsFooter />
      </div>
    </div>
  );
}
