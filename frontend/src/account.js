import { useCallback, useEffect, useRef, useState } from 'react';
import { accountRequest } from './api.js';

const storageKey = 'lingoway.session';

export function useSession() {
  const [token, setToken] = useState(() => sessionStorage.getItem(storageKey));
  const activeToken = useRef(token);
  const [identity, setIdentity] = useState(null);
  const [message, setMessage] = useState('');
  const [retry, setRetry] = useState(0);

  const changeToken = useCallback((next, notice = '') => {
    activeToken.current = next;
    if (next) sessionStorage.setItem(storageKey, next);
    else sessionStorage.removeItem(storageKey);
    setMessage(notice);
    setToken(next);
  }, []);

  const request = useCallback(async (path, options) => {
    try {
      return await accountRequest(path, { ...options, token });
    } catch (error) {
      if (token && activeToken.current === token) {
        if (error.status === 401 || error.code === 'ACCOUNT_BLOCKED') {
          changeToken(null, error.code === 'ACCOUNT_BLOCKED' ? 'Аккаунт заблокирован.' : 'Сессия истекла. Войдите снова.');
        } else if (error.status === 403 && path.startsWith('/admin/')) {
          setRetry(value => value + 1);
        }
      }
      throw error;
    }
  }, [token, changeToken]);

  useEffect(() => {
    if (!token) return;
    const controller = new AbortController();
    request('/me', { signal: controller.signal }).then(
      user => {
        if (!controller.signal.aborted) setIdentity({ token, retry, user });
      },
      error => {
        if (!controller.signal.aborted) setIdentity({ token, retry, error });
      },
    );
    return () => controller.abort();
  }, [token, request, retry]);

  const verified = token && identity?.token === token && identity.retry === retry ? identity : null;
  return {
    user: verified?.user,
    pending: Boolean(token && !verified),
    error: verified?.error,
    message,
    request,
    signIn: changeToken,
    signOut: () => changeToken(null),
    retry: () => setRetry(value => value + 1),
  };
}

export function useResource(load, key) {
  const [version, setVersion] = useState(0);
  const [state, setState] = useState(null);
  useEffect(() => {
    if (!load || key === null) return;
    const controller = new AbortController();
    load(key, { signal: controller.signal }).then(
      data => {
        if (!controller.signal.aborted) setState({ key, version, load, data });
      },
      error => {
        if (!controller.signal.aborted) setState({ key, version, load, error });
      },
    );
    return () => controller.abort();
  }, [load, key, version]);
  const result = state?.key === key && state.version === version && state.load === load ? state : null;
  return { ...result, pending: Boolean(load && key !== null && !result), reload: () => setVersion(n => n + 1) };
}

export function useAction() {
  const active = useRef(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState(null);
  useEffect(() => () => active.current?.abort(), []);

  async function run(action) {
    if (active.current) return;
    const controller = new AbortController();
    active.current = controller;
    setPending(true);
    setError(null);
    try {
      return await action(controller.signal);
    } catch (error) {
      if (!controller.signal.aborted) setError(error);
    } finally {
      active.current = null;
      if (!controller.signal.aborted) setPending(false);
    }
  }
  return { run, pending, error };
}

export async function fetchTopics(request, signal) {
  const items = [];
  let page;
  do {
    page = await request(`/topics?limit=100&offset=${items.length}`, { signal });
    items.push(...page.items);
  } while (page.has_more && page.items.length);
  return items;
}

export const levels = ['A1', 'A2', 'B1', 'B2', 'C1', 'C2'];
export const roles = { student: 'Ученик', teacher: 'Преподаватель', admin: 'Администратор' };

export function listPath(path, filters, offset) {
  const params = new URLSearchParams({ limit: 20, offset });
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, value);
  }
  return `${path}?${params}`;
}
