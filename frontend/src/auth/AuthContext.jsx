import { createContext, useCallback, useContext, useMemo, useState } from 'react';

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

const AuthContext = createContext(null);

// Хранит токен и пользователя между перезагрузками страницы.
// TODO: при старте с сохранённым токеном проверять его через GET /api/me,
// обновлять данные пользователя и выходить из аккаунта при 401.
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
