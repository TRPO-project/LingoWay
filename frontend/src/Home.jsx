import { Link } from 'react-router-dom';

// Временная главная. Её заменит лендинг из макета; старый стенд генерации
// переехал на /llm-testing.
export default function Home() {
  return (
    <main className="workspace">
      <section className="intro">
        <div>
          <h1>LingoWay</h1>
          <p>Новый интерфейс ещё в разработке. Стенд для проверки генерации упражнений переехал на отдельную страницу.</p>
          <p style={{ marginTop: 14 }}>
            <Link to="/llm-testing" style={{ color: 'var(--accent-dark)', fontWeight: 600 }}>
              Открыть стенд
            </Link>
          </p>
        </div>
      </section>
    </main>
  );
}
