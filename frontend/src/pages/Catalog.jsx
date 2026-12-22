import { Link, Navigate, useParams } from 'react-router-dom';
import Workspace from '../components/Workspace.jsx';
import { Resource } from '../features/catalog/Account.jsx';
import Admin from '../features/catalog/Admin.jsx';
import Catalog from '../features/catalog/Catalog.jsx';
import { useResource, useSession, useTopics } from '../features/catalog/account.js';

export default function CatalogPage() {
  const { id } = useParams();
  const session = useSession();
  const topics = useTopics(session);
  const selection = useResource(session.request, '/me/topics');
  if (id && !/^[1-9]\d*$/.test(id)) return <Navigate to="/catalog" replace />;
  return <Workspace>
    <Resource resource={topics}>{items =>
      <Resource resource={selection}>{saved =>
        <Catalog id={id} request={session.request} topics={items}
          preferred={saved.items.map(item => item.id)} />
      }</Resource>
    }</Resource>
  </Workspace>;
}

export function AdminPage() {
  const session = useSession();
  const topics = useTopics(session);
  return <Workspace>
    {session.user.role === 'admin'
      ? <Admin session={session} topics={topics} />
      : <section className="portal-heading">
        <div><h1>Управление</h1><p>Раздел доступен администраторам.</p></div>
        <Link className="lesson-secondary" to="/catalog">В каталог</Link>
      </section>}
  </Workspace>;
}
