import { createContext, useContext, useEffect, useRef, useState } from 'react';
import { useAuth } from '../../auth/AuthContext.jsx';
import { defaultTypes } from './ExerciseSettings.jsx';
import { dismissGeneration, generateLesson, newGeneration, readGeneration, storeGeneration } from './generation.js';

const GenerationContext = createContext(null);

export function useGeneration() {
  return useContext(GenerationContext);
}

// Смена владельца размонтирует прежнюю сессию вместе с черновиком и уроком.
// Выйдя из аккаунта, нельзя продолжить его запросы в гостевом режиме.
export function GenerationProvider({ children }) {
  const { user, token } = useAuth();
  const owner = token ? `user.${user.id}` : 'guest';
  return <GenerationSession key={owner} storageKey={`lingoway.generation.v1.${owner}`}>
    {children}
  </GenerationSession>;
}

function GenerationSession({ storageKey, children }) {
  const { token, signOut } = useAuth();
  const [restored] = useState(() => readGeneration(storageKey));
  const [state, setState] = useState(() => ({
    job: restored, phase: restored ? 'material' : 'idle',
  }));
  const [draft, setDraft] = useState(() => ({
    text: '', title: '', fileName: '', types: restored?.plan.types ?? defaultTypes,
    count: restored?.plan.count ?? 8, difficulty: restored?.plan.difficulty ?? 'auto',
    topicId: String(restored?.plan.topic_id ?? 1),
  }));
  const active = useRef(null);
  const [dismissedKey, setDismissedKey] = useState(null);

  function edit(fields) {
    setDraft(current => ({ ...current, ...fields }));
  }

  async function run(initial) {
    if (active.current) return;
    const request = new AbortController();
    active.current = request;
    let job = initial;
    // До 202 у нового запроса ещё нет адреса для возобновления опроса.
    // При повторной генерации по готовому тексту ждём Location нового модуля.
    const submitting = !job.materialId || Boolean(job.level && !job.moduleId);
    let expectedKey = submitting ? readGeneration(storageKey)?.key : job.key;
    setState({ job, submitting, phase: job.level ? 'module' : 'material' });
    try {
      const lesson = await generateLesson(job, {
        token, signal: request.signal,
        onProgress(phase, nextJob) {
          if (!job.source && nextJob.source) {
            // Выбранный во время ожидания материал каталога имеет приоритет.
            setDraft(current => current.text ? current : { ...current, ...nextJob.source });
          }
          job = nextJob;
          storeGeneration(storageKey, job, expectedKey);
          expectedKey = job.key;
          setState({ job, phase });
        },
      });
      if (!request.signal.aborted) setState({ job, phase: 'ready', lesson });
    } catch (error) {
      if (request.signal.aborted) return;
      if (error.status === 401 || error.code === 'ACCOUNT_BLOCKED') {
        signOut();
        return;
      }
      const missing = error.code === 'NOT_FOUND';
      const text = missing ? 'Материал, тема или модуль недоступны. Проверьте номер темы и исходный текст.' : error.message;
      const resume = !error.terminal && !missing && !(error.status >= 400 && error.status < 500);
      setState({ job, phase: 'error', notice: { kind: 'error', text, code: error.code, resume } });
    } finally {
      if (active.current === request) active.current = null;
    }
  }

  useEffect(() => {
    if (restored) run(restored);
    return () => {
      active.current?.abort();
      active.current = null;
    };
  }, []);

  const jobKey = state.job?.key;
  useEffect(() => {
    if (!jobKey || state.submitting) return;
    function syncNotification(event) {
      if ((event.key === storageKey || event.key === null) && readGeneration(storageKey)?.key !== jobKey) {
        setDismissedKey(jobKey);
      }
    }
    window.addEventListener('storage', syncNotification);
    return () => window.removeEventListener('storage', syncNotification);
  }, [storageKey, jobKey, state.submitting]);

  function pause() {
    if (state.submitting) return;
    active.current?.abort();
    active.current = null;
    setState(current => ({ ...current, phase: 'paused', notice: {
      kind: 'info', text: 'Ожидание остановлено. Можно продолжить с того же места.', resume: true,
    } }));
  }

  function dismiss() {
    dismissGeneration(storageKey, state.job);
    setDismissedKey(state.job.key);
  }

  const value = {
    ...state, draft, edit, pause, dismiss,
    dismissed: dismissedKey === jobKey,
    busy: ['material', 'module', 'exercises'].includes(state.phase),
    start: (source, plan) => run(newGeneration(state, source, plan)),
    resume: () => run(state.job),
  };
  return <GenerationContext.Provider value={value}>{children}</GenerationContext.Provider>;
}
