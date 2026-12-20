import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { getMe } from './authApi.js';

const STORAGE_KEY = 'lingoway.auth';

function readStoredAuth() {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const stored = JSON.parse(raw);
    if (!stored || typeof stored.token !== 'string' || !stored.user) return null;
    return { token: stored.token, user: stored.user };
  } catch {
    return null;
  }
}

function persist(auth) {
  try {
    if (auth) window.localStorage.setItem(STORAGE_KEY, JSON.stringify(auth));
    else window.localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Хранилище может быть недоступно, например в приватном окне.
  }
}

function mergeProfile(user, profile) {
  if (!profile || typeof profile !== 'object') return user;
  const next = { ...user };
  for (const [key, value] of Object.entries(profile)) {
    if (key === 'user_id') continue;
    next[key] = value;
  }
  if (next.id === undefined && profile.user_id !== undefined) next.id = profile.user_id;
  return next;
}

const AuthContext = createContext(null);

// Хранит токен и пользователя между перезагрузками страницы.
// При запуске с сохранённым токеном проверяет его через GET /api/me.
export function AuthProvider({ children }) {
  const [auth, setAuth] = useState(readStoredAuth);

  const signIn = useCallback((token, user) => {
    const next = { token, user };
    setAuth(next);
    persist(next);
  }, []);

  const updateUser = useCallback((user) => {
    setAuth((previous) => {
      if (!previous) return previous;
      const next = { ...previous, user };
      persist(next);
      return next;
    });
  }, []);

  const signOut = useCallback(() => {
    setAuth(null);
    persist(null);
  }, []);

  const token = auth?.token ?? null;
  useEffect(() => {
    if (!token) return undefined;
    const controller = new AbortController();
    let active = true;

    async function refreshUser() {
      try {
        const profile = await getMe(token, { signal: controller.signal });
        if (!active) return;
        setAuth((previous) => {
          if (!previous || previous.token !== token) return previous;
          const next = { ...previous, user: mergeProfile(previous.user, profile) };
          persist(next);
          return next;
        });
      } catch (error) {
        if (!active) return;
        if (error?.status === 401 || (error?.status === 403 && error?.code === 'ACCOUNT_BLOCKED')) {
          signOut();
        }
      }
    }

    refreshUser();
    return () => {
      active = false;
      controller.abort();
    };
  }, [token, signOut]);

  const value = useMemo(() => ({
    token: auth?.token ?? null,
    user: auth?.user ?? null,
    signIn,
    updateUser,
    signOut,
  }), [auth, signIn, updateUser, signOut]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const value = useContext(AuthContext);
  if (!value) throw new Error('useAuth используется вне AuthProvider');
  return value;
}
