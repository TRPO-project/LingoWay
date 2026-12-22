import { useEffect, useRef, useState } from 'react';
import { Link, Navigate, useLocation, useMatch, useNavigate } from 'react-router-dom';
import Workspace from '../components/Workspace.jsx';
import { Resource } from '../features/catalog/Account.jsx';
import { useResource, useSession, useTopics } from '../features/catalog/account.js';
import MaterialEditor from '../features/llm-testing/MaterialEditor.jsx';
import ExerciseSettings from '../features/llm-testing/ExerciseSettings.jsx';
import Lesson from '../features/llm-testing/Lesson.jsx';
import Icon from '../features/llm-testing/Icon.jsx';
import { useGeneration } from '../features/llm-testing/GenerationContext.jsx';
import { checkHealth, extractMaterialFile } from '../features/llm-testing/api.js';

function Connection() {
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
  return <span className={'connection ' + health} role="status"><i/>{({checking: 'Проверяем API', online: 'API подключён', offline: 'API недоступен'})[health]}</span>;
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

function GenerationTasks({ tasks, request }) {
  const [id, setId] = useState(null);
  const job = useResource(request, id ? `/llm-requests/${id}` : null);
  const labels = { queued: 'В очереди', running: 'В работе', succeeded: 'Готово', failed: 'Ошибка' };
  return <details className="panel portal-panel generation-task">
    <summary>Статус фоновых задач</summary>
    <div className="portal-actions">
      {tasks.map(([label, task]) => <button key={label} type="button" className="lesson-secondary"
        onClick={() => { setId(task); job.reload(); }}>{label} №{task}</button>)}
    </div>
    <Resource resource={job}>{result =>
      <p role="status">{labels[result.status] ?? result.status}{result.error && ` · ${result.error.message}`}</p>
    }</Resource>
  </details>;
}

// Только редактор, в котором нажали «Создать», автоматически открывает урок.
// При уходе со страницы сбрасывается намерение перейти, но работа продолжается.
export default function LlmTesting() {
  const session = useSession();
  const generation = useGeneration();
  const { draft, edit, job, lesson, busy: generating, phase } = generation;
  const { text, title, fileName, types, count, difficulty, topicId } = draft;
  const { token } = session;
  const navigate = useNavigate();
  const showLesson = useMatch('/lesson') !== null;
  const topics = useTopics(session);
  const { pathname, state } = useLocation();
  const source = state?.source;
  const [uploading, setUploading] = useState(false);
  const [formNotice, setFormNotice] = useState(null);
  const notice = formNotice ?? generation.notice;
  const activity = uploading ? 'file' : generating ? phase : '';
  const upload = useRef(null);
  const autoOpen = useRef(false);
  const textRef = useRef(null);
  const focusImportedText = useRef(false);
  const noticeRef = useRef(null);

  // Текст каталога переносим в форму один раз и убираем из истории браузера.
  useEffect(() => {
    if (!source) return;
    edit({ text: source.body, title: source.title, fileName: '', difficulty: source.level, topicId: String(source.topic_id) });
    navigate(pathname, { replace: true, state: null });
  }, [source, pathname, navigate]);
  useEffect(() => { window.scrollTo(0, 0); }, [showLesson]);
  useEffect(() => {
    if (generating || !autoOpen.current) return;
    autoOpen.current = false;
    if (lesson) navigate('/lesson');
  }, [generating, lesson, navigate]);
  useEffect(() => {
    if (topics.data?.length && !topics.data.some(topic => String(topic.id) === topicId)) {
      edit({ topicId: String(topics.data[0].id) });
    }
  }, [topics.data, topicId]);
  useEffect(() => () => upload.current?.abort(), []);
  useEffect(() => {
    if (!activity && focusImportedText.current) {
      focusImportedText.current = false;
      textRef.current?.focus();
    }
  }, [activity]);
  useEffect(() => {
    if (notice?.kind === 'error') noticeRef.current?.scrollIntoView({ block: 'nearest' });
  }, [notice]);

  function changeText(value) {
    edit({ text: value });
    setFormNotice(null);
  }

  async function importFile(file) {
    if (upload.current || generating) return;
    const request = new AbortController();
    upload.current = request;
    setUploading(true);
    setFormNotice(null);
    try {
      const result = await extractMaterialFile(file, { token, signal: request.signal });
      if (request.signal.aborted) return;
      edit({ text: result.text, fileName: file.name, title: title.trim() || file.name.replace(/\.[^.]+$/, '').slice(0, 200) });
      focusImportedText.current = true;
    } catch (error) {
      if (!request.signal.aborted) setFormNotice({kind: 'error', text: error.message, code: error.code});
    } finally {
      upload.current = null;
      if (!request.signal.aborted) setUploading(false);
    }
  }

  function resume() {
    autoOpen.current = true;
    setFormNotice(null);
    generation.resume();
  }

  function generate(event) {
    event.preventDefault();
    if (upload.current || generating) return;
    const sourceText = text.trim();
    let validation;
    if (!sourceText) validation = 'Добавьте английский текст или загрузите файл.';
    else if (Array.from(sourceText).length > 20000) validation = 'Сократите материал до 20 000 символов.';
    else if (!types.length) validation = 'Выберите хотя бы один тип упражнений.';
    else if (!Number.isInteger(count) || count < Math.max(2,types.length) || count > 30) validation = 'Выберите от 2 до 30 заданий, хотя бы по одному на каждый выбранный тип.';
    else if (!Number.isSafeInteger(Number(topicId)) || Number(topicId) < 1) validation = 'В дополнительных параметрах укажите положительный номер существующей темы.';
    if (validation) {
      setFormNotice({kind: 'error', text: validation});
      if (!sourceText) textRef.current?.focus();
      return;
    }
    const sourceTitle = title.trim() || Array.from(sourceText.split('\n')[0]).slice(0, 64).join('');
    autoOpen.current = true;
    setFormNotice(null);
    generation.start({ title: sourceTitle, text: sourceText }, {
      topic_id: Number(topicId), difficulty, count, types,
    });
  }

  const progressText = {
    material: 'Готовим материал и определяем уровень CEFR…',
    module: 'Материал готов. Модель составляет упражнения…',
    exercises: 'Загружаем упражнения готового модуля…',
  }[phase];
  if (showLesson && !lesson && !generating) return <Navigate to="/generate" replace />;
  return <Workspace>
    <div hidden={showLesson && Boolean(lesson)}>
      <Introduction/>
      <div className="generator-toolbar">
        <Link to="/catalog">Выбрать материал из каталога</Link>
        <a href="/docs/lesson/" target="_blank" rel="noopener">Как создать урок <span aria-hidden="true">↗</span></a>
        {lesson && !generating && <Link to="/lesson">Вернуться к уроку</Link>}
        <Connection/>
      </div>
      {!token && <p className="guest-notice">
        Гостевой текст доступен другим гостям по номеру материала.{' '}
        <Link to="/auth" state={{ from: pathname }}>Войдите</Link> перед загрузкой, чтобы сохранить материал и результаты в своём аккаунте.
      </p>}
      {generating && <div className="feedback working" role="status">
        <i className="spinner"/>
        <span>{generation.submitting
          ? 'Отправляем запрос. Перед закрытием вкладки дождитесь подтверждения сервера.'
          : `${progressText} Можно перейти в другой раздел. Статус останется в шапке.`}</span>
        <button type="button" disabled={generation.submitting} onClick={generation.pause}>Остановить ожидание</button>
      </div>}
      {notice && <div ref={noticeRef} className={'feedback ' + notice.kind} role={notice.kind === 'error' ? 'alert' : 'status'}>
        <Icon name={notice.kind === 'error' ? 'alert' : 'chat'}/><span>{notice.text}{notice.code && <small>{notice.code}</small>}</span>
        {notice.resume && !job?.source && <button type="button" onClick={resume}>Продолжить ожидание</button>}
      </div>}
      <form className="material-layout" onSubmit={generate} noValidate>
        <MaterialEditor title={title} setTitle={value => edit({title: value})} text={text} setText={changeText} disabled={Boolean(activity)} uploading={activity === 'file'} fileName={fileName} textRef={textRef} onFile={importFile}
          detectedLevel={job?.source?.text === text.trim() ? job.level : null}/>
        <ExerciseSettings types={types} onTypes={value => edit({types: value})} count={count} setCount={value => edit({count: value})} difficulty={difficulty} setDifficulty={value => edit({difficulty: value})} topicId={topicId} setTopicId={value => edit({topicId: value})} topics={topics.data} disabled={Boolean(activity)} busy={generating}
          actionLabel={notice?.resume && job?.source ? 'Продолжить генерацию' : 'Создать упражнения'}/>
      </form>
      {(job?.materialRequestId || job?.moduleRequestId) && <GenerationTasks request={session.request} key={`${job.materialRequestId}/${job.moduleRequestId}`}
        tasks={Object.entries({ 'Подготовка текста': job.materialRequestId, 'Генерация модуля': job.moduleRequestId }).filter(([, task]) => task)}/>}
    </div>
    {/* Скрытый урок остаётся смонтированным, поэтому переход в форму сохраняет ответы. */}
    {lesson && <div hidden={!showLesson}><Lesson {...lesson} token={token} onBack={() => navigate('/generate')}/></div>}
  </Workspace>;
}
