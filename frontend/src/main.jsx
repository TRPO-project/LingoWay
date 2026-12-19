import React from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import LlmTesting from './pages/LlmTesting.jsx';
import Auth from './pages/Auth.jsx';
import Landing from './pages/Landing.jsx';
import LessonPage from './pages/Lesson.jsx';
import PlacementTest from './pages/PlacementTest.jsx';
import Practice from './pages/Practice.jsx';
import StubPage from './pages/StubPage.jsx';
import TopicsGoals from './pages/TopicsGoals.jsx';
import { AuthProvider } from './auth/AuthContext.jsx';
import RequireAuth from './auth/RequireAuth.jsx';
import RequirePlacement from './auth/RequirePlacement.jsx';
import './styles.css';
import './ui.css';

createRoot(document.getElementById('root')).render(
  <BrowserRouter>
    <AuthProvider>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/llm-testing" element={<LlmTesting />} />
        {/* TODO: заменить заглушки настоящими экранами по мере готовности. */}
        <Route path="/auth" element={<Auth />} />
        <Route
          path="/placement-test"
          element={<RequireAuth><PlacementTest /></RequireAuth>}
        />
        <Route
          path="/dashboard"
          element={
            <RequireAuth>
              <RequirePlacement>
                <StubPage title="Дашборд" description="Экран дашборда появится позже." />
              </RequirePlacement>
            </RequireAuth>
          }
        />
        <Route
          path="/topics"
          element={<RequireAuth><TopicsGoals /></RequireAuth>}
        />
        <Route
          path="/program"
          element={<StubPage title="Программа обучения" description="Экран программы обучения появится позже." />}
        />
        <Route
          path="/practice"
          element={<RequireAuth><Practice /></RequireAuth>}
        />
        <Route
          path="/lessons/:lessonId"
          element={<RequireAuth><LessonPage /></RequireAuth>}
        />
        <Route
          path="/materials"
          element={<StubPage title="Материалы" description="Библиотека материалов появится позже." />}
        />
        <Route
          path="/progress"
          element={<StubPage title="Прогресс" description="Экран прогресса появится позже." />}
        />
        <Route
          path="/profile"
          element={<StubPage title="Профиль" description="Экран профиля появится позже." />}
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </AuthProvider>
  </BrowserRouter>,
);
