import React, { useCallback, useEffect, useRef, useState } from 'react';
import { AccessForm, Profile, Resource } from './Account.jsx';
import Admin from './Admin.jsx';
import Catalog from './Catalog.jsx';
import { fetchTopics, useResource, useSession } from './account.js';
import MaterialEditor from './MaterialEditor.jsx';
import ExerciseSettings, { defaultTypes } from './ExerciseSettings.jsx';
import Lesson from './Lesson.jsx';
import Landing from './Landing.jsx';
import Icon from './Icon.jsx';
import { accountRequest, checkHealth, createMaterial, createModule, extractMaterialFile, getExercises, newRequestKey, waitForReady } from './api.js';

const pages = {
  home: { path: '/', title: 'Практика английского' },
  material: { path: '/generate', title: 'Генерация упражнений' },
  lesson: { path: '/lesson', title: 'Упражнения' },
  catalog: { path: '/catalog', title: 'Каталог материалов' },
  profile: { path: '/profile', title: 'Профиль' },
  login: { path: '/login', title: 'Вход' },
  admin: { path: '/admin', title: 'Администрирование' },
};

// Адрес /lesson открывается только при наличии модуля в памяти текущей вкладки.
function routeFromAddress(hasLesson) {
  const path = window.location.pathname.replace(/\/$/, '') || '/';
  const detail = path.match(/^\/catalog\/([1-9]\d*)$/);
  if (detail) return { page: 'catalog', id: detail[1], path };
  const entry = Object.keys(pages).find(key => pages[key].path === path);
  const page = entry === 'lesson' && !hasLesson ? 'material' : entry ?? 'home';
  return { page, path: pages[page].path };
}

function Header({ view, navigate, canOpenLesson, user }) {
  const [health, setHealth] = useState('checking');
  useEffect(() => {
    const request = new AbortController();
    async function update() {
      try {
        await checkHealth({ signal: request.signal });
        setHealth('online');
      } catch {
        if (!request.signal.aborted) setHealth('offline');
      }
    }
    update();
    const timer = setInterval(update, 30000);
    return () => { clearInterval(timer); request.abort(); };
  }, []);
  function openPage(event, page) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    navigate(page);
  }
  function navLink(page, label) {
    return <a href={pages[page].path} aria-current={view === page ? 'page' : undefined}
      onClick={event => openPage(event, page)}>{label}</a>;
  }
  return <header className="topbar"><div className="topbar-inner">
    <a href="/" className="brand" aria-label="LingoWay — на главную" onClick={e => openPage(e, 'home')}>
      <span className="brand-icon" aria-hidden="true"><i/><i/></span>Lingo<span>Way</span>
    </a>
    <nav className="main-nav" aria-label="Разделы практики">
      {navLink('home', 'Главная')}
      {navLink('catalog', 'Каталог')}
      {navLink('material', 'Генерация')}
      {canOpenLesson && navLink('lesson', 'Урок')}
      {user?.role === 'admin' && navLink('admin', 'Управление')}
      {user ? navLink('profile', 'Профиль') : navLink('login', 'Вход')}
    </nav>
    <span className={'connection ' + health} role="status"><i/>{({checking: 'Проверяем API', online: 'API подключён', offline: 'API недоступен'})[health]}</span>
  </div></header>;
}

function Introduction() {
  return <section className="intro" aria-labelledby="page-title">
    <div><h1 id="page-title">Практика по материалу</h1><p>Добавьте текст на английском и выберите, что хотите потренировать.</p></div>
    <div className="flashcards" aria-hidden="true">
      <div className="flash-back"><i/><i/><i/></div>
      <div className="flash-front"><strong>Aa</strong><i/><i/></div>
      <div className="pencil"><i/></div>
    </div>
  </section>;
}

function freshRequest(signature) {
  return { signature, key: newRequestKey(), url: null, ready: null };
}

function GenerationTasks({ tasks }) {
  const [id, setId] = useState(null);
  const job = useResource(accountRequest, id ? `/llm-requests/${id}` : null);
  const labels = { queued: 'В очереди', running: 'В работе', succeeded: 'Готово', failed: 'Ошибка' };
  return <details className="panel portal-panel generation-task">
    <summary>Статус фоновых задач</summary>
    <div className="portal-actions">
      {tasks.map(([label, task]) => <button key={label} type="button" className="lesson-secondary"
        onClick={() => { setId(task.id); job.reload(); }}>{label} №{task.id}</button>)}
    </div>
    <Resource resource={job}>{result =>
      <p role="status">{labels[result.status] ?? result.status}{result.error && ` · ${result.error.message}`}</p>
    }</Resource>
  </details>;
}

export default function App() {
  const [route, setRoute] = useState(() => routeFromAddress(false));
  const view = route.page;
  const session = useSession();
  const loadTopics = useCallback((_, { signal }) => fetchTopics(session.request, signal), [session.request]);
  const topics = useResource(loadTopics, session.user ? '/topics' : null);
  const selection = useResource(session.request, session.user ? '/me/topics' : null);
  const [text, setText] = useState('');
  const [title, setTitle] = useState('');
  const [fileName, setFileName] = useState('');
  const [types, setTypes] = useState(defaultTypes);
  const [count, setCount] = useState(8);
  const [difficulty, setDifficulty] = useState('auto');
  const [topicId, setTopicId] = useState('1');
  const [activity, setActivity] = useState('');
  const [notice, setNotice] = useState(null);
  const [assessment, setAssessment] = useState(null);
  const [lesson, setLesson] = useState(null);
  const [tasks, setTasks] = useState({});
  // Импорт и генерация делят один контроллер, чтобы следующая операция
  // дождалась окончания предыдущей и не перезаписала её состояние.
  const controller = useRef(null);
  const sourceRequest = useRef(null);
  const moduleRequest = useRef(null);
  const textRef = useRef(null);
  const focusImportedText = useRef(false);
  const noticeRef = useRef(null);

  useEffect(() => {
    function syncAddress() {
      const current = routeFromAddress(Boolean(lesson));
      if (window.location.pathname !== current.path) window.history.replaceState(null, '', current.path);
      setRoute(current);
    }
    syncAddress();
    window.addEventListener('popstate', syncAddress);
    return () => window.removeEventListener('popstate', syncAddress);
  }, [lesson]);
  useEffect(() => { document.title = pages[view].title + ' · LingoWay'; }, [view]);
  useEffect(() => {
    if (topics.data?.length && !topics.data.some(topic => String(topic.id) === topicId)) {
      setTopicId(String(topics.data[0].id));
    }
  }, [topics.data, topicId]);
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    if (!activity && focusImportedText.current) {
      focusImportedText.current = false;
      textRef.current?.focus();
    }
  }, [activity]);
  useEffect(() => {
    if (notice?.kind === 'error') noticeRef.current?.scrollIntoView({ block: 'nearest' });
  }, [notice]);

  function switchView(next, id) {
    const path = id ? `${pages[next].path}/${id}` : pages[next].path;
    if (window.location.pathname !== path) window.history.pushState(null, '', path);
    setRoute({ page: next, id, path });
    window.scrollTo(0, 0);
  }
  function changeText(value) {
    setText(value);
    setNotice(null);
  }
  function practiceMaterial(item) {
    if (controller.current) {
      switchView('material');
      return;
    }
    changeText(item.body);
    setTitle(item.title);
    setFileName('');
    setTopicId(String(item.topic_id));
    setDifficulty(item.level);
    switchView('material');
  }
  async function importFile(file) {
    if (controller.current) return;
    const request = new AbortController();
    controller.current = request;
    setActivity('file');
    setNotice(null);
    try {
      const result = await extractMaterialFile(file, { signal: request.signal });
      setText(result.text);
      setFileName(file.name);
      if (!title.trim()) setTitle(file.name.replace(/\.[^.]+$/, '').slice(0, 200));
      focusImportedText.current = true;
    } catch (error) {
      if (!request.signal.aborted) setNotice({kind: 'error', text: error.message, code: error.code});
    } finally {
      controller.current = null;
      setActivity('');
    }
  }

  async function generate(event) {
    event.preventDefault();
    if (controller.current) return;
    const sourceText = text.trim();
    let validation;
    if (!sourceText) validation = 'Добавьте английский текст или загрузите файл.';
    else if (Array.from(sourceText).length > 20000) validation = 'Сократите материал до 20 000 символов.';
    else if (!types.length) validation = 'Выберите хотя бы один тип упражнений.';
    else if (!Number.isInteger(count) || count < Math.max(2,types.length) || count > 30) validation = 'Выберите от 2 до 30 заданий, хотя бы по одному на каждый выбранный тип.';
    else if (!Number.isSafeInteger(Number(topicId)) || Number(topicId) < 1) validation = 'В дополнительных параметрах укажите положительный номер существующей темы.';
    if (validation) {
      setNotice({kind: 'error', text: validation});
      if (!sourceText) textRef.current?.focus();
      return;
    }
    const request = new AbortController();
    controller.current = request;
    setNotice(null);
    const sourceTitle = title.trim() || Array.from(sourceText.split('\n')[0]).slice(0, 64).join('');
    const materialPayload = {kind: 'text', title: sourceTitle, text: sourceText};
    const signature = JSON.stringify(materialPayload);
    let phase = 'material';
    try {
      setActivity('material');
      // Сохраняем ключ до отправки. При обрыве связи повторяем тот же POST, а если
      // получили Location — продолжаем чтение по нему без создания второй записи.
      if (sourceRequest.current?.signature !== signature) {
        sourceRequest.current = freshRequest(signature);
        moduleRequest.current = null;
        setTasks({});
      }
      const source = sourceRequest.current;
      source.url ??= await createMaterial(materialPayload, { key: source.key, signal: request.signal,
        onAccepted: material => { if (material?.id) setTasks({ material }); } });
      source.ready ??= await waitForReady(source.url, { signal: request.signal });
      setAssessment({ text: sourceText, level: source.ready.level });
      phase = 'createModule';
      setActivity('module');
      const payload = {title: sourceTitle, topic_id: Number(topicId), difficulty: difficulty === 'auto' ? source.ready.level : difficulty, count, types};
      // Свой ключ для модуля позволяет поменять набор упражнений и использовать
      // уже подготовленный материал. Порядок типов входит в параметры генерации.
      const moduleSignature = JSON.stringify([source.url, payload]);
      if (moduleRequest.current?.signature !== moduleSignature) moduleRequest.current = freshRequest(moduleSignature);
      const output = moduleRequest.current;
      output.url ??= await createModule(source.url, payload, { key: output.key, signal: request.signal,
        onAccepted: module => { if (module?.id) setTasks(current => ({ ...current, module })); } });
      phase = 'readModule';
      output.ready ??= await waitForReady(output.url, { signal: request.signal });
      setActivity('exercises');
      const exercises = await getExercises(output.url, { signal: request.signal });
      if (exercises.length !== count) throw new Error('Список упражнений получен не полностью. Повторите загрузку.');
      setLesson({module: output.ready, exercises});
      // Следующий явный запуск создаст другой набор по тому же готовому материалу.
      moduleRequest.current = null;
      if (window.location.pathname === pages.material.path) switchView('lesson');
    } catch (error) {
      if (request.signal.aborted) {
        setNotice({kind: 'info', text: 'Ожидание остановлено. Можно продолжить с того же места.', resume: true});
      } else {
        if (error.terminal || error.code === 'NOT_FOUND') {
          if (phase === 'material') sourceRequest.current = null;
          moduleRequest.current = null;
        }
        const missingTopic = phase === 'createModule' && error.code === 'NOT_FOUND';
        const message = missingTopic ? 'Сервер не нашёл тему или исходный материал. Проверьте ID темы в дополнительных параметрах.' : error.message;
        // После исправления темы перечитываем материал по прежнему адресу.
        if (missingTopic) sourceRequest.current.ready = null;
        setNotice({kind: 'error', text: message, code: error.code, resume: !error.terminal && !missingTopic});
      }
    } finally {
      controller.current = null;
      setActivity('');
    }
  }

  const generating = Boolean(activity && activity !== 'file');
  const progressText = {
    material: 'Готовим материал и определяем уровень CEFR…',
    module: 'Материал готов. Модель составляет упражнения…',
    exercises: 'Загружаем упражнения готового модуля…',
  }[activity];
  const accountPage = ['login', 'profile', 'catalog', 'admin'].includes(view);
  let accountContent;
  if (accountPage) {
    if (session.pending) {
      accountContent = <p role="status">Проверяем сессию…</p>;
    } else if (session.error) {
      accountContent = <Resource resource={{ error: session.error, reload: session.retry }}/>;
    } else if (!session.user) {
      accountContent = <AccessForm session={session} onSuccess={registered => {
        if (view === 'login') switchView(registered ? 'profile' : 'catalog');
      }}/>;
    } else if (view === 'catalog') {
      accountContent = <Resource resource={topics}>{items =>
        <Resource resource={selection}>{saved =>
          <Catalog id={route.id} request={session.request} topics={items}
            preferred={saved.items.map(item => item.id)} navigate={switchView} onPractice={practiceMaterial}/>
        }</Resource>
      }</Resource>;
    } else if (view === 'admin') {
      accountContent = session.user.role === 'admin'
        ? <Admin session={session} topics={topics}/>
        : <section className="portal-heading"><div><h1>Управление</h1><p>Раздел доступен администраторам.</p></div>
          <button className="lesson-secondary" onClick={() => switchView('catalog')}>В каталог</button></section>;
    } else {
      accountContent = <Profile session={session} topics={topics} selection={selection} onCatalog={() => switchView('catalog')}/>;
    }
  }
  return <>
    <Header view={view} navigate={switchView} canOpenLesson={Boolean(lesson)} user={session.user}/>
    <main className="workspace">
      {view === 'home' && <Landing onGenerate={() => switchView('material')}/>}
      {accountContent}
      <div hidden={view !== 'material'}>
        <Introduction/>
        {generating && <div className="feedback working" role="status"><i className="spinner"/><span>{progressText}</span><button type="button" onClick={() => controller.current?.abort()}>Остановить ожидание</button></div>}
        {notice && <div ref={noticeRef} className={'feedback ' + notice.kind} role={notice.kind === 'error' ? 'alert' : 'status'}>
          <Icon name={notice.kind === 'error' ? 'alert' : 'chat'}/><span>{notice.text}{notice.code && <small>{notice.code}</small>}</span>
        </div>}
        <form className="material-layout" onSubmit={generate} noValidate>
          <MaterialEditor title={title} setTitle={setTitle} text={text} setText={changeText} disabled={Boolean(activity)} uploading={activity === 'file'} fileName={fileName} textRef={textRef} onFile={importFile}
            detectedLevel={assessment?.text === text.trim() ? assessment.level : null}/>
          <ExerciseSettings types={types} onTypes={setTypes} count={count} setCount={setCount} difficulty={difficulty} setDifficulty={setDifficulty} topicId={topicId} setTopicId={setTopicId} topics={topics.data} disabled={Boolean(activity)} busy={generating}
            actionLabel={notice?.resume ? 'Продолжить генерацию' : 'Создать упражнения'}/>
        </form>
        {(tasks.material || tasks.module) && <GenerationTasks key={`${tasks.material?.id}/${tasks.module?.id}`}
          tasks={Object.entries({ 'Подготовка текста': tasks.material, 'Генерация модуля': tasks.module }).filter(([, task]) => task)}/>}
      </div>
      {/* Скрытый урок остаётся смонтированным, поэтому переход в форму сохраняет ответы. */}
      {lesson && <div hidden={view !== 'lesson'}><Lesson {...lesson} onBack={() => switchView('material')}/></div>}
    </main>
  </>;
}
