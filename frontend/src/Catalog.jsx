import { useState } from 'react';
import { ErrorMessage, Pagination, Resource } from './Account.jsx';
import { levels, listPath, useAction, useResource } from './account.js';
import Icon from './Icon.jsx';

export function TopicOptions({ topics }) {
  return topics.map(topic => <option key={topic.id} value={topic.id}>{topic.name}</option>);
}

export function CatalogFilters({ topics, filters, onApply, children }) {
  function apply(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    onApply({ q: form.get('q').trim(), topic_id: form.getAll('topic_id').join(','), level: form.getAll('level').join(',') });
  }
  return <form className="panel portal-panel portal-filters" onSubmit={apply}>
    <label>Поиск по названию<input className="text-input" name="q" maxLength={100} defaultValue={filters.q} placeholder="Название материала"/></label>
    <details className="portal-filter-panel">
      <summary>Темы{filters.topic_id ? ` (${filters.topic_id.split(',').length})` : ''}</summary>
      <div className="portal-chips">{topics.map(topic => <label key={topic.id}>
        <input type="checkbox" name="topic_id" value={topic.id} defaultChecked={filters.topic_id.split(',').includes(String(topic.id))}/>
        {topic.name}
      </label>)}</div>
    </details>
    <details className="portal-filter-panel">
      <summary>Уровни{filters.level ? ` (${filters.level.split(',').length})` : ''}</summary>
      <div className="portal-chips">{levels.map(level => <label key={level}>
        <input type="checkbox" name="level" value={level} defaultChecked={filters.level.split(',').includes(level)}/>{level}
      </label>)}</div>
    </details>
    {children}
    <button className="primary">Применить</button>
  </form>;
}

export const emptyCatalogFilters = { q: '', topic_id: '', level: '' };

export default function Catalog({ id, request, topics, preferred, navigate, onPractice }) {
  const [filters, setFilters] = useState({ ...emptyCatalogFilters, topic_id: preferred.join(',') });
  const [mode, setMode] = useState('');
  const [offset, setOffset] = useState(0);
  const list = useResource(request, id ? null : listPath('/catalog/materials', { ...filters, favorite: mode }, offset));
  const detail = useResource(request, id ? `/catalog/materials/${id}` : null);
  const action = useAction();
  const [filterVersion, setFilterVersion] = useState(0);
  const topicName = id => topics.find(topic => topic.id === id)?.name ?? `Тема №${id}`;

  function favorite(item, resource) {
    action.run(async signal => {
      await request(`/catalog/materials/${item.id}/favorite`, { method: item.is_favorite ? 'DELETE' : 'PUT', signal });
      if (!signal.aborted) {
        if (mode === 'true' && item.is_favorite && list.data?.items.length === 1 && offset > 0) setOffset(offset - 20);
        resource.reload();
      }
    });
  }

  if (id) return <section className="portal-page">
    <button className="portal-link" onClick={() => navigate('catalog')}>← К каталогу</button>
    <ErrorMessage error={action.error}/>
    <Resource resource={detail}>{item => <article className="panel portal-panel catalog-detail">
      <MaterialMeta item={item} topic={topicName(item.topic_id)}/>
      <h1>{item.title}</h1>
      {item.description && <p className="portal-muted">{item.description}</p>}
      <div className="portal-actions">
        <FavoriteButton item={item} pending={action.pending} onClick={() => favorite(item, detail)}/>
        {item.type === 'text' && [...item.body].length <= 20000 &&
          <button className="primary" onClick={() => onPractice(item)}><Icon name="spark"/> Создать упражнения</button>}
        {item.type === 'link' && <a className="primary" href={item.url} target="_blank" rel="noopener noreferrer">
          Открыть источник <Icon name="arrow"/>
        </a>}
      </div>
      {item.type === 'text' && <div className="catalog-text" lang="en">{item.body}</div>}
    </article>}</Resource>
  </section>;

  return <section className="portal-page">
    <header className="portal-heading">
      <div><h1>Каталог материалов</h1><p>Тексты и ссылки для практики английского</p></div>
      <button className="lesson-secondary" onClick={() => navigate('profile')}>Мои темы</button>
    </header>
    <div className="source-modes" role="group" aria-label="Раздел каталога">
      {[['', 'Все материалы'], ['true', 'Избранное']].map(([value, name]) =>
        <button key={name} aria-pressed={mode === value} onClick={() => { setMode(value); setOffset(0); }}>{name}</button>)}
    </div>
    <CatalogFilters key={filterVersion} topics={topics} filters={filters}
      onApply={values => { setFilters(values); setOffset(0); }}>
      {(filters.q || filters.topic_id || filters.level) && <button type="button" className="lesson-secondary"
        onClick={() => { setFilters(emptyCatalogFilters); setFilterVersion(n => n + 1); setOffset(0); }}>Сбросить</button>}
    </CatalogFilters>
    <ErrorMessage error={action.error}/>
    <Resource resource={list}>{page => <>
      {page.items.length === 0 && <p className="panel portal-panel">{mode === 'true' ? 'В избранном нет материалов по этим фильтрам.' : 'Материалы не найдены.'}</p>}
      <div className="catalog-grid">
        {page.items.map(item => <article key={item.id} className="panel catalog-card">
          <MaterialMeta item={item} topic={topicName(item.topic_id)}/>
          <h2><a href={`/catalog/${item.id}`} onClick={event => {
            if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
            event.preventDefault();
            navigate('catalog', item.id);
          }}>{item.title}</a></h2>
          {item.description && <p>{item.description}</p>}
          <FavoriteButton item={item} pending={action.pending} onClick={() => favorite(item, list)}/>
        </article>)}
      </div>
      <Pagination offset={offset} page={page} onChange={setOffset}/>
    </>}</Resource>
  </section>;
}

function MaterialMeta({ item, topic }) {
  return <div className="catalog-meta">
    <span className="catalog-level">{item.level}</span>
    <span>{topic}</span>
    <span><Icon name={item.type === 'text' ? 'file' : 'arrow'} size={15}/>{item.type === 'text' ? 'Текст' : 'Ссылка'}</span>
  </div>;
}

function FavoriteButton({ item, pending, onClick }) {
  return <button className="lesson-secondary favorite-button" aria-pressed={item.is_favorite} disabled={pending} onClick={onClick}>
    <Icon name={item.is_favorite ? 'check' : 'plus'} size={15}/>
    {item.is_favorite ? 'В избранном' : 'В избранное'}
  </button>;
}
