import { useState } from 'react';
import { ErrorMessage, Pagination, Resource } from './Account.jsx';
import { CatalogFilters, emptyCatalogFilters, TopicOptions } from './Catalog.jsx';
import { levels, listPath, roles, useAction, useResource } from './account.js';
import Icon from '../llm-testing/Icon.jsx';

const sections = { materials: 'Материалы', topics: 'Темы', users: 'Пользователи' };

export default function Admin({ session, topics }) {
  const [section, setSection] = useState('materials');
  const dashboard = useResource(session.request, '/admin/dashboard');
  return <section className="portal-page">
    <header className="portal-heading"><div><h1>Администрирование</h1><p>Каталог, темы и доступ пользователей</p></div></header>
    <Resource resource={dashboard}>{() => <>
      <div className="source-modes" role="group" aria-label="Раздел администрирования">
        {Object.entries(sections).map(([id, name]) =>
          <button key={id} aria-pressed={section === id} onClick={() => setSection(id)}>{name}</button>)}
      </div>
      {section === 'materials' && <Resource resource={topics}>{items => <AdminMaterials request={session.request} topics={items}/>}</Resource>}
      {section === 'topics' && <AdminTopics request={session.request} topics={topics}/>}
      {section === 'users' && <AdminUsers request={session.request} userId={session.user.id}/>}
    </>}</Resource>
  </section>;
}

function AdminMaterials({ request, topics }) {
  const [filters, setFilters] = useState(emptyCatalogFilters);
  const [offset, setOffset] = useState(0);
  const [selected, setSelected] = useState(null);
  const path = '/admin/catalog/materials';
  const list = useResource(request, selected ? null : listPath(path, filters, offset));
  const detail = useResource(request, selected && selected !== 'new' ? `${path}/${selected}` : null);
  function close() { setSelected(null); }
  function saved(deleted) {
    if (deleted) setOffset(0);
    list.reload();
    close();
  }
  if (selected) return <>
    <button className="portal-link" onClick={close}>← К списку материалов</button>
    {selected === 'new'
      ? <MaterialForm topics={topics} path={path} request={request} onSaved={saved}/>
      : <Resource resource={detail}>{item =>
        <MaterialForm key={item.id} item={item} topics={topics} path={`${path}/${item.id}`} request={request} onSaved={saved}/>
      }</Resource>}
  </>;

  return <>
    <CatalogFilters topics={topics} filters={filters} onApply={values => { setFilters(values); setOffset(0); }}/>
    <div><button className="primary" onClick={() => setSelected('new')} disabled={!topics.length}><Icon name="plus"/> Добавить материал</button></div>
    {topics.length === 0 && <p>Создайте тему, чтобы добавить материал.</p>}
    <Resource resource={list}>{page => <>
      <div className="panel portal-panel">
        {page.items.length === 0 && <p>Материалы не найдены.</p>}
        <ul className="portal-list">{page.items.map(item => <li key={item.id}>
          <div><strong>{item.title}</strong><small>{item.level} · {topics.find(topic => topic.id === item.topic_id)?.name ?? item.topic_id}</small></div>
          <button className="lesson-secondary" onClick={() => setSelected(item.id)}>Редактировать</button>
        </li>)}</ul>
      </div>
      <Pagination offset={offset} page={page} onChange={setOffset}/>
    </>}</Resource>
  </>;
}

function MaterialForm({ item, topics, path, request, onSaved }) {
  const [type, setType] = useState(item?.type ?? 'text');
  const action = useAction();
  function submit(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget));
    body.topic_id = Number(body.topic_id);
    action.run(async signal => {
      await request(path, { method: item ? 'PUT' : 'POST', body, signal });
      if (!signal.aborted) onSaved(false);
    });
  }
  return <section className="panel portal-panel portal-form">
    <h2>{item ? 'Редактировать материал' : 'Новый материал'}</h2>
    <ErrorMessage error={action.error}/>
    <form onSubmit={submit}><fieldset disabled={action.pending}>
      <label>Название<input className="text-input" name="title" defaultValue={item?.title} maxLength={200} required/></label>
      <label>Описание<textarea className="text-input" name="description" rows={3} defaultValue={item?.description ?? ''} maxLength={500}/></label>
      <div className="portal-form-grid">
        <label>Тема<select className="text-input" name="topic_id" defaultValue={item?.topic_id} required><TopicOptions topics={topics}/></select></label>
        <label>Уровень<select className="text-input" name="level" defaultValue={item?.level}>{levels.map(level => <option key={level}>{level}</option>)}</select></label>
        <label>Тип<select className="text-input" name="type" value={type} onChange={event => setType(event.target.value)}>
          <option value="text">Текст</option><option value="link">Ссылка</option>
        </select></label>
      </div>
      <label hidden={type !== 'text'}>Текст материала<textarea className="text-input" rows={9} name="body"
        defaultValue={item?.body ?? ''} required={type === 'text'} disabled={type !== 'text'} maxLength={100000}/></label>
      <label hidden={type !== 'link'}>Ссылка<input className="text-input" type="url" name="url"
        defaultValue={item?.url ?? ''} required={type === 'link'} disabled={type !== 'link'} maxLength={2048}/></label>
      <div className="portal-actions">
        <button className="primary">{action.pending ? 'Подождите…' : 'Сохранить материал'}</button>
        {item && <DeleteButton disabled={action.pending} label="Удалить материал"
          message="Материал исчезнет из каталога и избранного."
          onDelete={() => action.run(async signal => {
            await request(path, { method: 'DELETE', signal });
            if (!signal.aborted) onSaved(true);
          })}/>}
      </div>
    </fieldset></form>
  </section>;
}

function DeleteButton({ label, message, disabled, onDelete }) {
  const [confirm, setConfirm] = useState(false);
  if (!confirm) return <button type="button" className="lesson-secondary portal-danger" disabled={disabled}
    onClick={() => setConfirm(true)}>{label}</button>;
  return <div className="portal-confirm">
    <p>{message}</p>
    <div className="portal-actions">
      <button type="button" className="lesson-secondary portal-danger" disabled={disabled} onClick={onDelete}>Подтвердить удаление</button>
      <button type="button" className="lesson-secondary" disabled={disabled} onClick={() => setConfirm(false)}>Отмена</button>
    </div>
  </div>;
}

function AdminTopics({ request, topics }) {
  const [selected, setSelected] = useState(null);
  return <Resource resource={topics}>{items => <>
    <TopicForm key={selected?.id ?? 'new'} topic={selected} request={request} onCancel={() => setSelected(null)}
      onSaved={() => { setSelected(null); topics.reload(); }}/>
    <div className="panel portal-panel">
      {items.length === 0 && <p>Тем пока нет.</p>}
      <ul className="portal-list">{items.map(topic => <li key={topic.id}>
        <div><strong>{topic.name}</strong><small>{topic.slug} · №{topic.id}</small></div>
        <button className="lesson-secondary" onClick={() => setSelected(topic)}>Редактировать</button>
      </li>)}</ul>
    </div>
  </>}</Resource>;
}

function TopicForm({ topic, request, onSaved, onCancel }) {
  const action = useAction();
  const path = topic ? `/admin/topics/${topic.id}` : '/admin/topics';
  function submit(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget));
    action.run(async signal => {
      await request(path, { method: topic ? 'PATCH' : 'POST', body, signal });
      if (!signal.aborted) onSaved();
    });
  }
  return <form className="panel portal-panel portal-form" onSubmit={submit}>
    <h2>{topic ? 'Редактировать тему' : 'Новая тема'}</h2>
    <ErrorMessage error={action.error}/>
    <fieldset disabled={action.pending}>
      <div className="portal-form-grid">
        <label>Название<input name="name" className="text-input" defaultValue={topic?.name} maxLength={100} required/></label>
        <label>Идентификатор<input name="slug" className="text-input" defaultValue={topic?.slug} disabled={Boolean(topic)}
          required={!topic} pattern="[a-z0-9]+(?:-[a-z0-9]+)*" maxLength={50} placeholder="business-english"/></label>
      </div>
      <div className="portal-actions">
        <button className="primary">{topic ? 'Сохранить тему' : 'Добавить тему'}</button>
        {topic && <>
          <button className="lesson-secondary" type="button" onClick={onCancel}>Отмена</button>
          <DeleteButton label="Удалить тему" message={`Тема «${topic.name}» будет удалена.`}
            onDelete={() => action.run(async signal => {
              await request(path, { method: 'DELETE', signal });
              if (!signal.aborted) onSaved();
            })}/>
        </>}
      </div>
    </fieldset>
  </form>;
}

function AdminUsers({ request, userId }) {
  const [filters, setFilters] = useState({ q: '', role: '', blocked: '' });
  const [offset, setOffset] = useState(0);
  const [id, setId] = useState(null);
  const list = useResource(request, id ? null : listPath('/admin/users', filters, offset));
  const detail = useResource(request, id ? `/admin/users/${id}` : null);
  function apply(event) {
    event.preventDefault();
    const values = Object.fromEntries(new FormData(event.currentTarget));
    setFilters({ ...values, q: values.q.trim() });
    setOffset(0);
  }
  if (id) return <>
    <button className="portal-link" onClick={() => setId(null)}>← К списку пользователей</button>
    <Resource resource={detail}>{user =>
      <UserForm key={user.id} user={user} own={user.id === userId} request={request}
        onSaved={() => { list.reload(); setId(null); }}/>
    }</Resource>
  </>;
  return <>
    <form className="panel portal-panel portal-filters" onSubmit={apply}>
      <label>Имя или email<input name="q" className="text-input" defaultValue={filters.q} maxLength={100}/></label>
      <label>Роль<select className="text-input" name="role" defaultValue={filters.role}>
        <option value="">Любая</option>
        {Object.entries(roles).map(([value, name]) => <option key={value} value={value}>{name}</option>)}
      </select></label>
      <label>Доступ<select className="text-input" name="blocked" defaultValue={filters.blocked}>
        <option value="">Все</option><option value="false">Активные</option><option value="true">Заблокированы</option>
      </select></label>
      <button className="primary">Найти</button>
    </form>
    <Resource resource={list}>{page => <>
      <div className="panel portal-panel">
        {page.items.length === 0 && <p>Пользователи не найдены.</p>}
        <ul className="portal-list">{page.items.map(user => <li key={user.id}>
          <div><strong>{user.name}</strong><small>{user.email}</small></div>
          <span>{roles[user.role]}{user.is_blocked && ' · Заблокирован'}</span>
          <button className="lesson-secondary" onClick={() => setId(user.id)}>Открыть</button>
        </li>)}</ul>
      </div>
      <Pagination offset={offset} page={page} onChange={setOffset}/>
    </>}</Resource>
  </>;
}

function UserForm({ user, own, request, onSaved }) {
  const [role, setRole] = useState(user.role);
  const [blocked, setBlocked] = useState(user.is_blocked);
  const action = useAction();
  const changed = role !== user.role || blocked !== user.is_blocked;
  function submit(event) {
    event.preventDefault();
    if (own || !changed) return;
    const body = {};
    if (role !== user.role) body.role = role;
    if (blocked !== user.is_blocked) body.is_blocked = blocked;
    action.run(async signal => {
      await request(`/admin/users/${user.id}`, { method: 'PATCH', body, signal });
      if (!signal.aborted) onSaved();
    });
  }
  return <form className="panel portal-panel portal-form" onSubmit={submit}>
    <h2>{user.name}</h2><p>{user.email} · №{user.id}</p>
    <ErrorMessage error={action.error}/>
    {own && <p>Это ваш аккаунт. Его права может изменить другой администратор.</p>}
    <fieldset disabled={own || action.pending}>
      <label>Роль<select className="text-input" value={role} onChange={event => setRole(event.target.value)}>
        {user.role === 'teacher' && <option value="teacher" disabled>Преподаватель</option>}
        <option value="student">Ученик</option><option value="admin">Администратор</option>
      </select></label>
      <label className="portal-checkbox"><input type="checkbox" checked={blocked} onChange={event => setBlocked(event.target.checked)}/> Аккаунт заблокирован</label>
      <button className="primary" disabled={!changed}>Сохранить изменения</button>
    </fieldset>
  </form>;
}
