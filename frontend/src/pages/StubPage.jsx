import NotImplemented from '../components/NotImplemented.jsx';
import SiteHeader from '../components/SiteHeader.jsx';

// Временная страница раздела, который ещё не реализован.
// API страницы: не используются.
export default function StubPage({ title, description }) {
  return (
    <div className="ui-page">
      <div className="ui-container">
        <SiteHeader />
        <main className="ui-stub">
          <h1 className="ui-stub-title">{title}</h1>
          {/* TODO: заменить заглушку настоящим экраном раздела. */}
          <NotImplemented description={description} size="lg" centered />
        </main>
      </div>
    </div>
  );
}
