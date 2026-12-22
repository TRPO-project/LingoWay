// Экран практики: уроки из программы пользователя.
// API страницы:
//   GET /api/lessons?limit=100 - реальный список уроков программы.
// Уроки появляются после генерации программы. Теории и словаря у курсовых уроков нет.

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { getLessons } from '../api/lessonsApi.js';
import { useAuth } from '../auth/AuthContext.jsx';
import SiteHeader from '../components/SiteHeader.jsx';
import './Practice.css';

export default function Practice() {
  const { token, signOut } = useAuth();
  const [lessons, setLessons] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;
    setLoading(true);

    getLessons(token, { signal: controller.signal })
      .then((items) => {
        if (!active) return;
        setLessons(items);
        setError('');
      })
      .catch((requestError) => {
        if (!active || requestError?.name === 'AbortError') return;
        if (requestError?.status === 401 || (requestError?.status === 403 && requestError?.code === 'ACCOUNT_BLOCKED')) {
          signOut();
          return;
        }
        setError(requestError?.message || 'Не удалось загрузить уроки.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut]);

  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="practice-page">
          <header className="practice-head">
            <h1 className="practice-title">Практика</h1>
            <p className="practice-lead">
              Уроки вашей программы: задания и итог.
            </p>
            <Link className="ui-btn ui-btn-secondary" to="/generate">Создать упражнения по тексту</Link>
          </header>

          {loading && <p className="practice-status" role="status">Загружаем уроки...</p>}
          {error && <div className="practice-error" role="alert">{error}</div>}
          {!loading && !error && lessons.length === 0 && (
            <div className="practice-status">
              <p>В программе пока нет уроков.</p>
              <Link className="ui-btn ui-btn-primary" to="/program">Перейти к программе</Link>
            </div>
          )}
          {!loading && !error && lessons.length > 0 && (
            <div className="practice-grid">
              {lessons.map((lesson) => (
                <article className="practice-card" key={lesson.id}>
                  <div className="practice-card-top">
                    <span className="practice-topic">{lesson.topic_name}</span>
                    <span className="practice-difficulty">{lesson.difficulty}</span>
                  </div>
                  <h2 className="practice-card-title">{lesson.title}</h2>
                  <p className="practice-card-meta">
                    Заданий: {lesson.question_count}
                  </p>
                  <Link className="ui-btn ui-btn-secondary practice-card-link" to={`/lessons/${lesson.id}`}>
                    Открыть урок
                  </Link>
                </article>
              ))}
            </div>
          )}
        </main>
      </div>
    </div>
  );
}
