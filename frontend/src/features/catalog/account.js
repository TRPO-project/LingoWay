import { useCallback, useEffect, useRef, useState } from 'react';
import { useAuth } from '../../auth/AuthContext.jsx';
import { accountRequest } from '../llm-testing/api.js';

// Все разделы используют один токен, включая каталог и управление.
export function useSession() {
  const { user, token, signOut } = useAuth();
  const request = useCallback(async (path, options) => {
    try {
      return await accountRequest(path, { ...options, token });
    } catch (error) {
      if (!options?.signal?.aborted && (error.status === 401 || error.code === 'ACCOUNT_BLOCKED')) signOut();
      throw error;
    }
  }, [token, signOut]);
  return { user, token, request };
}

export function useTopics({ user, request }) {
  const load = useCallback((_, { signal }) => fetchTopics(request, signal), [request]);
  return useResource(load, user ? '/topics' : null);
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
