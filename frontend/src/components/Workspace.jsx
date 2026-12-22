import SiteHeader from './SiteHeader.jsx';

export default function Workspace({ children }) {
  return <div className="ui-page">
    <div className="ui-container">
      <SiteHeader />
      <main className="llm-testing">
        <div className="workspace">{children}</div>
      </main>
    </div>
  </div>;
}
