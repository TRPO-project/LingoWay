import { useState } from 'react';
import { accountRequest } from './api.js';
import { roles, useAction } from './account.js';
import Icon from './Icon.jsx';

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

export function AccessForm({ session, onSuccess }) {
  const [register, setRegister] = useState(false);
  return <section className="portal-auth">
    <div className="portal-auth-aside">
      <Icon name="book" size={36}/>
      <h1>Ваш LingoWay</h1>
      <p>Войдите, чтобы читать материалы, сохранять избранное и выбирать темы для практики.</p>
    </div>
    <AuthFields key={String(register)} register={register} setRegister={setRegister}
      session={session} onSuccess={onSuccess}/>
  </section>;
}

function AuthFields({ register, setRegister, session, onSuccess }) {
  const action = useAction();
  async function submit(event) {
    event.preventDefault();
    const data = Object.fromEntries(new FormData(event.currentTarget));
    data.email = data.email.trim();
    if (register) data.name = data.name.trim();
    await action.run(async signal => {
      const { token } = await accountRequest(register ? '/auth/register' : '/auth/login',
        { method: 'POST', body: data, signal });
      if (!signal.aborted) {
        session.signIn(token);
        onSuccess(register);
      }
    });
  }
  return <form className="portal-form" onSubmit={submit}>
    <h2>{register ? 'Создать аккаунт' : 'Вход в аккаунт'}</h2>
    {session.message && <p role="status">{session.message}</p>}
    <ErrorMessage error={action.error}/>
    <fieldset disabled={action.pending}>
      {register && <label>Имя<input className="text-input" name="name" autoComplete="name" required maxLength={100}/></label>}
      <label>Электронная почта<input className="text-input" name="email" type="email" autoComplete="email" required/></label>
      <label>Пароль<input className="text-input" name="password" type="password" required minLength={register ? 6 : undefined}
        autoComplete={register ? 'new-password' : 'current-password'}/></label>
      <button className="primary">{action.pending ? 'Подождите…' : register ? 'Зарегистрироваться' : 'Войти'}</button>
      <button type="button" className="portal-link" onClick={() => setRegister(!register)}>
        {register ? 'Уже есть аккаунт? Войти' : 'Создать аккаунт'}
      </button>
    </fieldset>
  </form>;
}

export function Profile({ session, topics, selection, onCatalog }) {
  return <section className="portal-page">
    <header className="portal-heading">
      <div><h1>Профиль</h1><p>{roles[session.user.role]} · №{session.user.user_id}</p></div>
      <button className="lesson-secondary" onClick={session.signOut}>Выйти</button>
    </header>
    <Resource resource={topics}>{allTopics =>
      <Resource resource={selection}>{saved =>
        <TopicSelection key={saved.items.map(item => item.id).join(',')} topics={allTopics} saved={saved}
          request={session.request} onSaved={selection.reload} onCatalog={onCatalog}/>
      }</Resource>
    }</Resource>
  </section>;
}

function TopicSelection({ topics, saved, request, onSaved, onCatalog }) {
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
        <button type="button" className="lesson-secondary" onClick={onCatalog}>В каталог</button>
      </div>
    </fieldset>
  </form>;
}
