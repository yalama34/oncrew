import { useEffect, useRef, useState } from 'react';

const statuses = {
  building: 'Собираем образ',
  starting: 'Запускаем приложение',
  running: 'Приложение запущено',
  stopping: 'Останавливаем',
  stopped: 'Контейнер остановлен',
  expired: 'Время превью истекло',
  failed: 'Docker-превью не запустилось',
};
const isActive = status => ['building', 'starting', 'running', 'stopping'].includes(status);

export default function useDockerPreview({ runId, canStart, request }) {
  const [session, setSession] = useState(null);
  const [port, setPort] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const current = useRef(null);
  const submitting = useRef(false);
  const generation = useRef(0);
  const panelRef = useRef(null);
  const endpoint = `/runs/${runId}/app-previews`;
  const id = session?.id;
  const active = isActive(session?.status);

  useEffect(() => () => {
    generation.current++;
    if (current.current) request(`${endpoint}/${current.current}`, { method: 'DELETE', keepalive: true }).catch(() => {});
    current.current = null;
  }, [request, endpoint]);

  useEffect(() => {
    if (id) panelRef.current?.scrollIntoView({ block: 'nearest' });
  }, [id]);

  useEffect(() => {
    if (!id || !active) return;
    let closed = false;
    let timer;
    async function poll() {
      try {
        const value = await request(`${endpoint}/${id}`);
        if (closed) return;
        setSession(value);
        setError('');
        if (!isActive(value.status)) {
          current.current = null;
          return;
        }
      } catch (err) {
        if (closed) return;
        if (err.status === 404) {
          setSession(previous => ({ ...previous, status: 'stopped', url: '' }));
          current.current = null;
          return;
        }
        setError(`Не удалось обновить состояние: ${err.message}`);
      }
      timer = setTimeout(poll, 1000);
    }
    timer = setTimeout(poll, 500);
    return () => {
      closed = true;
      clearTimeout(timer);
    };
  }, [id, active, endpoint, request]);

  async function start(event) {
    event.preventDefault();
    if (submitting.current) return;
    submitting.current = true;
    setLoading(true);
    setError('');
    const attempt = ++generation.current;
    try {
      const value = await request(endpoint, { method: 'POST', body: JSON.stringify({ port: port ? Number(port) : 0 }) });
      if (attempt !== generation.current) {
        request(`${endpoint}/${value.id}`, { method: 'DELETE', keepalive: true }).catch(() => {});
        return;
      }
      current.current = value.id;
      setSession(value);
    } catch (err) {
      if (attempt === generation.current) setError(err.message);
    } finally {
      submitting.current = false;
      if (attempt === generation.current) setLoading(false);
    }
  }

  async function stop() {
    try {
      await request(`${endpoint}/${id}`, { method: 'DELETE', keepalive: true });
      setSession(previous => isActive(previous?.status) ? { ...previous, status: 'stopping', url: '' } : previous);
    } catch (err) {
      setError(`Не удалось остановить контейнер: ${err.message}`);
    }
  }

  const url = session?.status === 'running' && /^[0-9a-f-]{36}$/.test(id || '') &&
    session.url === `http://${id}.localhost:8083/` ? session.url : '';

  return {
    action: canStart && !active && <form className="docker-preview-actions" onSubmit={start}>
      <input type="number" min="1" max="65535" value={port} onChange={e => setPort(e.target.value)}
        placeholder="Авто" aria-label="HTTP-порт контейнера" title="HTTP-порт. По умолчанию используется EXPOSE или 8080" />
      <button type="submit" className="secondary preview-action" disabled={loading}>
        {loading ? 'Отправляем…' : 'Запустить в Docker'}
      </button>
    </form>,
    panel: (session || error) && <section className="preview-panel docker-preview-panel" ref={panelRef} aria-label="Docker-превью">
      <div className="preview-bar">
        <div><strong>Docker-превью</strong><small role="status">{statuses[session?.status]}</small></div>
        {active && <button className="text-button" type="button" onClick={stop} disabled={session.status === 'stopping'}>Остановить</button>}
      </div>
      {error && <div className="alert" role="alert">{error}</div>}
      {session?.error && <div className="alert" role="alert">{session.error}</div>}
      {session?.log && <details className="docker-preview-log"><summary>Лог Docker</summary><pre>{session.log}</pre></details>}
      {url && <iframe title="Приложение в Docker" src={url} sandbox="allow-scripts allow-same-origin allow-forms" referrerPolicy="no-referrer" />}
    </section>,
  };
}
