import { Navigate, Outlet, Route, Routes } from 'react-router-dom';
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
import CatalogPage, { AdminPage } from './pages/Catalog.jsx';
import Progress from './pages/Progress.jsx';
import TopicsGoals from './pages/TopicsGoals.jsx';
import RequireAuth from './auth/RequireAuth.jsx';
import RequirePlacement from './auth/RequirePlacement.jsx';
import { GenerationProvider } from './features/llm-testing/GenerationContext.jsx';

// Для личных разделов достаточно входа. Программа и задания курса
// становятся доступны после завершения теста уровня.
export default function App() {
  return <GenerationProvider><Routes>
    <Route path="/" element={<Home />} />
    <Route path="/llm-testing" element={<LlmTesting />} />
    <Route path="/generate" element={<LlmTesting />} />
    <Route path="/lesson" element={<LlmTesting />} />
    <Route path="/auth" element={<Auth />} />
    <Route element={<RequireAuth><Outlet /></RequireAuth>}>
      <Route path="/placement-test" element={<PlacementTest />} />
      <Route path="/topics" element={<TopicsGoals />} />
      <Route path="/materials" element={<CatalogPage />} />
      <Route path="/catalog/:id?" element={<CatalogPage />} />
      <Route path="/admin" element={<AdminPage />} />
      <Route path="/progress" element={<Progress />} />
      <Route path="/profile" element={<Profile />} />
      <Route path="/settings" element={<Settings />} />
      <Route element={<RequirePlacement><Outlet /></RequirePlacement>}>
        <Route path="/dashboard" element={<Dashboard />} />
        <Route path="/daily-task" element={<DailyTask />} />
        <Route path="/program" element={<Program />} />
        <Route path="/practice" element={<Practice />} />
        <Route path="/lessons/:lessonId" element={<LessonPage />} />
      </Route>
    </Route>
    <Route path="/login" element={<Navigate to="/auth" replace />} />
    <Route path="*" element={<Navigate to="/" replace />} />
  </Routes></GenerationProvider>;
}
