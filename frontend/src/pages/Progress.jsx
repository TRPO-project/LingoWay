import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ErrorMessage, Pagination, Resource } from '../features/catalog/Account.jsx';
import { levels, listPath, useAction, useResource, useSession } from '../features/catalog/account.js';
import Workspace from '../components/Workspace.jsx';
import './Progress.css';

function AddWord({ session, onSaved }) {
  const action = useAction();
  const [message, setMessage] = useState('');
  function submit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const body = Object.fromEntries(new FormData(form));
    setMessage('');
    action.run(async signal => {
      const saved = await session.request('/me/dictionary/words', { method: 'POST', body, signal });
      if (signal.aborted) return;
      form.reset();
      setMessage(`В словаре сохранено «${saved.word}».`);
      onSaved();
    });
  }
  return <form className="panel portal-panel portal-form" onSubmit={submit}>
    <h2>Добавить слово</h2>
    <fieldset disabled={action.pending}>
      <div className="portal-form-grid">
        <label>Слово на английском<input className="text-input" name="word" lang="en" required maxLength={100} /></label>
        <label>Перевод<input className="text-input" name="translation" required maxLength={300} /></label>
        <label>Уровень
          <select className="text-input" name="level" defaultValue={session.user.level || 'A1'}>
            {levels.map(level => <option key={level}>{level}</option>)}
          </select>
        </label>
      </div>
      <div className="portal-actions">
        <button className="primary">{action.pending ? 'Сохраняем…' : 'Сохранить в словарь'}</button>
        {message && <span role="status">{message}</span>}
      </div>
      <ErrorMessage error={action.error} />
    </fieldset>
  </form>;
}

export default function Progress() {
  const session = useSession();
  const [offset, setOffset] = useState(0);
  const report = useResource(session.request, '/me/progress');
  const words = useResource(session.request, listPath('/me/dictionary/words', {}, offset));

  function refresh() {
    setOffset(0);
    words.reload();
    report.reload();
  }

  return <Workspace>
    <section className="portal-page">
      <header className="portal-heading">
        <div><h1>Прогресс</h1><p>Слова из личного словаря и повторение по уровням CEFR</p></div>
        <Link to="/daily-task" className="primary">Задание дня</Link>
      </header>
      <Resource resource={report}>{({ summary, levels }) =>
        <section className="panel portal-panel">
          <h2>Слов в словаре — {summary.total_words}</h2>
          <p>Пора повторить — {summary.words_due_for_review}. Прогресс учитывает, как давно вы повторяли слова.</p>
          <div className="level-progress">
            {levels.map(level => <label key={level.from_level}>
              {level.from_level} → {level.to_level}
              <progress max={100} value={level.progress_percent} />
              <span>{level.progress_percent.toLocaleString('ru-RU')} %</span>
            </label>)}
          </div>
        </section>
      }</Resource>
      <AddWord session={session} onSaved={refresh} />
      <Resource resource={words}>{page =>
        <section className="panel portal-panel">
          <h2>Мой словарь</h2>
          {!page.items.length && <p>Добавьте первое слово, чтобы начать повторять лексику.</p>}
          <ul className="portal-list">
            {page.items.map(item => <li key={item.id}>
              <div><strong lang="en">{item.word}</strong>
                <small>{item.translation || item.definition || item.example_sentence}</small>
              </div>
              <span className="catalog-level">{item.level}</span>
              <span>{item.needs_review ? 'Пора повторить' : `Повторений — ${item.repetitions}`}</span>
            </li>)}
          </ul>
          <Pagination offset={offset} page={page} onChange={setOffset} />
        </section>
      }</Resource>
    </section>
  </Workspace>;
}
