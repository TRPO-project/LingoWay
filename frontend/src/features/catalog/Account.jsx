import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useAction, useResource, useSession, useTopics } from './account.js';

export function ErrorMessage({ error }) {
  return error && <p className="feedback error portal-feedback" role="alert">{error.message}</p>;
}

export function Resource({ resource, children }) {
  if (resource.error) return <>
    <ErrorMessage error={resource.error}/>
    <button className="lesson-secondary" onClick={resource.reload}>Повторить загрузку</button>
  </>;
  if (resource.pending) return <p className="portal-loading" role="status">Загрузка…</p>;
  return resource.data != null ? children(resource.data) : null;
}

export function Pagination({ offset, page, onChange }) {
  if (!offset && !page?.has_more) return null;
  return <nav className="portal-actions portal-pagination" aria-label="Страницы">
    <button className="lesson-secondary" disabled={!offset} onClick={() => onChange(Math.max(0, offset - 20))}>Назад</button>
    <span>Страница {Math.floor(offset / 20) + 1}</span>
    <button className="lesson-secondary" disabled={!page?.has_more} onClick={() => onChange(offset + 20)}>Далее</button>
  </nav>;
}

export function ProfileTopics() {
  const session = useSession();
  const topics = useTopics(session);
  const selection = useResource(session.request, '/me/topics');
  return <section className="llm-testing">
    <Resource resource={topics}>{allTopics =>
      <Resource resource={selection}>{saved =>
        <TopicSelection key={saved.items.map(item => item.id).join(',')} topics={allTopics} saved={saved}
          request={session.request} onSaved={selection.reload}/>
      }</Resource>
    }</Resource>
  </section>;
}

function TopicSelection({ topics, saved, request, onSaved }) {
  const [ids, setIds] = useState(() => saved.items.map(item => item.id));
  const action = useAction();
  const ordered = ids.map(id => topics.find(topic => topic.id === id)).filter(Boolean);
  function move(index, delta) {
    const next = [...ids];
    [next[index], next[index + delta]] = [next[index + delta], next[index]];
    setIds(next);
  }
  async function save(event) {
    event.preventDefault();
    await action.run(async signal => {
      await request('/me/topics', { method: 'PUT', body: { topic_ids: ids }, signal });
      if (!signal.aborted) onSaved();
    });
  }
  return <form className="panel portal-panel portal-form" onSubmit={save}>
    <h2>Мои темы</h2>
    <p>Выберите до {saved.max_topics} тем. Каталог предложит их в качестве начального фильтра.</p>
    <p>Чтобы учесть сохранённые темы в программе, <Link to="/topics">перейдите к целям</Link> и создайте план заново.</p>
    <ErrorMessage error={action.error}/>
    {topics.length === 0 && <p>Тем пока нет.</p>}
    <fieldset disabled={action.pending}>
      <div className="portal-chips" aria-label="Темы">
        {topics.map(topic => <label key={topic.id}><input type="checkbox" checked={ids.includes(topic.id)}
          disabled={!ids.includes(topic.id) && ids.length >= saved.max_topics}
          onChange={event => setIds(event.target.checked ? [...ids, topic.id] : ids.filter(id => id !== topic.id))}/>
          {topic.name}</label>)}
      </div>
      {ordered.length > 0 && <ol className="portal-reorder" aria-label="Приоритет выбранных тем">
        {ordered.map((topic, index) => <li key={topic.id}><span>{index + 1}. {topic.name}</span>
          <button type="button" className="lesson-secondary" aria-label={`Поднять тему «${topic.name}»`}
            disabled={index === 0} onClick={() => move(index, -1)}>↑</button>
          <button type="button" className="lesson-secondary" aria-label={`Опустить тему «${topic.name}»`}
            disabled={index === ordered.length - 1} onClick={() => move(index, 1)}>↓</button>
        </li>)}
      </ol>}
      <div className="portal-actions">
        <button className="primary" disabled={!ids.length || ids.join(',') === saved.items.map(item => item.id).join(',')}>
          {action.pending ? 'Сохраняем…' : 'Сохранить темы'}
        </button>
        <Link className="lesson-secondary" to="/catalog">В каталог</Link>
      </div>
    </fieldset>
  </form>;
}
