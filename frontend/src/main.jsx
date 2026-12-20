import React from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import LlmTesting from './pages/LlmTesting.jsx';
import Auth from './pages/Auth.jsx';
import Dashboard from './pages/Dashboard.jsx';
import DailyTask from './pages/DailyTask.jsx';
import Home from './pages/Home.jsx';
import LessonPage from './pages/Lesson.jsx';
import PlacementTest from './pages/PlacementTest.jsx';
import Practice from './pages/Practice.jsx';
import Profile from './pages/Profile.jsx';
import Program from './pages/Program.jsx';
import Settings from './pages/Settings.jsx';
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
        <Route path="/" element={<Home />} />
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
                <Dashboard />
              </RequirePlacement>
            </RequireAuth>
          }
        />
        <Route
          path="/topics"
          element={<RequireAuth><TopicsGoals /></RequireAuth>}
        />
        <Route
          path="/daily-task"
          element={
            <RequireAuth>
              <RequirePlacement>
                <DailyTask />
              </RequirePlacement>
            </RequireAuth>
          }
        />
        <Route
          path="/program"
          element={
            <RequireAuth>
              <RequirePlacement>
                <Program />
              </RequirePlacement>
            </RequireAuth>
          }
        />
        <Route
          path="/practice"
          element={
            <RequireAuth>
              <RequirePlacement>
                <Practice />
              </RequirePlacement>
            </RequireAuth>
          }
        />
        <Route
          path="/lessons/:lessonId"
          element={
            <RequireAuth>
              <RequirePlacement>
                <LessonPage />
              </RequirePlacement>
            </RequireAuth>
          }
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
          element={<RequireAuth><Profile /></RequireAuth>}
        />
        <Route
          path="/settings"
          element={<RequireAuth><Settings /></RequireAuth>}
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </AuthProvider>
  </BrowserRouter>,
);
