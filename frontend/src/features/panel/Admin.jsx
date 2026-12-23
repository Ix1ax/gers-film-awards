import { useEffect, useState } from 'react'
import { BarChart3, Check, ChevronLeft, Download, Film, LockKeyhole, LogOut, Pencil, Plus, Trophy, Users } from 'lucide-react'
import { nomination, resultsFor } from '../../shared/data'
import { coverSource } from '../../shared/cover'
import { Modal, Cover } from '../../shared/parts'
import { ManagerList, VoterList } from './PanelPeople'
import GuestList from './GuestList'
import { exportResults } from './resultImage'
import { api } from '../../api/client'

function Results({ state }) {
  const { rows, total } = resultsFor(state)
  return <div className="result-list">
    <p className="muted">Всего голосов: {total}</p>
    {rows.length === 0 && <p className="muted">В номинации пока нет дел.</p>}
    {rows.map((film) => <div key={film.id} className="result-row">
      <div className="result-name"><strong>{film.title}</strong>{state.closed && film.winner && <span className="winner"><Trophy size={15} /> {rows.filter((row) => row.winner).length > 1 ? 'Разделили 1-е место' : 'Победитель'}</span>}</div>
      <span className="result-score"><small>{film.count} · </small>{film.label}</span>
      <div className="result-track"><div style={{ width: `${film.percent}%` }} /></div>
    </div>)}
  </div>
}

function FilmForm({ existing, submit, close }) {
  const [image, setImage] = useState(() => coverSource(existing?.image))
  const [changed, setChanged] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  return <Modal title={existing ? 'Редактировать дело' : 'Добавить дело'} close={close}>
    <form className="form" onSubmit={async (event) => {
      event.preventDefault()
      const fields = new FormData(event.currentTarget)
      const title = fields.get('title').trim()
      const authors = fields.get('authors').trim()
      if (!title || !authors) return setError('Укажите название дела и его авторов.')
      const payload = { title, authors, description: fields.get('description').trim() }
      if (changed) payload.image = image
      setError('')
      setSaving(true)
      try { await submit(payload) }
      catch (failure) { setError(failure.message) }
      finally { setSaving(false) }
    }}>
      <label>Название<input name="title" defaultValue={existing?.title} maxLength={100} required /></label>
      <label>Авторы<input name="authors" defaultValue={existing?.authors} maxLength={120} required /></label>
      <label>Описание<textarea name="description" rows={3} defaultValue={existing?.description} maxLength={500} /></label>
      <label>Обложка<input type="file" accept="image/png,image/jpeg,image/webp,image/avif" onChange={(event) => {
        const file = event.target.files[0]
        if (!file) return
        if (!['image/jpeg', 'image/png', 'image/webp', 'image/avif'].includes(file.type) || file.size > 12_000_000) {
          return setError('Выберите JPG, PNG, WebP или AVIF размером до 12 МБ.')
        }
        setLoading(true)
        setError('')
        const url = URL.createObjectURL(file)
        const picture = new Image()
        picture.onload = () => {
          const scale = Math.min(1, 960 / Math.max(picture.width, picture.height))
          const canvas = document.createElement('canvas')
          canvas.width = Math.max(1, Math.round(picture.width * scale))
          canvas.height = Math.max(1, Math.round(picture.height * scale))
          const ctx = canvas.getContext('2d')
          ctx.fillStyle = '#1c100f'
          ctx.fillRect(0, 0, canvas.width, canvas.height)
          ctx.drawImage(picture, 0, 0, canvas.width, canvas.height)
          setImage(canvas.toDataURL('image/jpeg', .82))
          setChanged(true)
          setLoading(false)
          URL.revokeObjectURL(url)
        }
        picture.onerror = () => {
          setError('Не удалось открыть обложку.')
          setLoading(false)
          URL.revokeObjectURL(url)
        }
        picture.src = url
      }} /></label>
      {image && <Cover className="upload-preview" src={image} title={existing?.title || 'Обложка'} />}
      {error && <p className="form-error" role="alert">{error}</p>}
      <button className="button gold" disabled={loading || saving}><Check size={17} /> Сохранить дело</button>
    </form>
  </Modal>
}

export default function Admin({ notify, manager, logout, expire }) {
  const [state, setState] = useState({ films: [], closed: false })
  const [tab, setTab] = useState('films')
  const [editor, setEditor] = useState(null)
  const [confirm, setConfirm] = useState(false)
  const [savingStatus, setSavingStatus] = useState(false)
  const [downloading, setDownloading] = useState(false)
  const [statistics, setStatistics] = useState(null)
  const owner = manager.role === 'owner'

  function failure(error) {
    if (error.status === 401) expire()
    notify(error.message)
  }

  useEffect(() => {
    const controller = new AbortController()
    api('/contest', { signal: controller.signal }).then(setState).catch((error) => {
      if (error.name !== 'AbortError') failure(error)
    })
    return () => controller.abort()
  }, [])

  useEffect(() => {
    if (tab !== 'results') return
    const controller = new AbortController()
    const refresh = () => api('/panel/results', { signal: controller.signal }).then(setStatistics).catch((error) => {
      if (error.name !== 'AbortError') failure(error)
    })
    refresh()
    const timer = setInterval(refresh, 12000)
    return () => {
      clearInterval(timer)
      controller.abort()
    }
  }, [tab])

  async function setContestStatus() {
    setSavingStatus(true)
    try {
      const updated = await api('/panel/contest', { method: 'PUT', body: { closed: !state.closed } })
      setState((current) => ({ ...current, closed: updated.closed }))
      setStatistics((current) => current && ({ ...current, closed: updated.closed }))
      notify(updated.closed ? 'Голосование закрыто' : 'Голосование открыто')
      setConfirm(false)
    } catch (error) { failure(error) }
    finally { setSavingStatus(false) }
  }

  return <main className="container admin" id="panel-content">
    <a className="back" href={import.meta.env.BASE_URL}><ChevronLeft size={17} /> На афишу</a>
    <div className="admin-head">
      <div><p className="eyebrow">КАБИНЕТ МЕНЕДЖЕРА</p><h1>Оргкомитет</h1></div>
      <div className="admin-identity"><div><strong>{manager.name}</strong><p>{owner ? 'Главный менеджер' : 'Менеджер'}</p></div><button className="button outline" onClick={logout}><LogOut size={16} /> Выйти</button></div>
    </div>
    <div className="admin-status"><div><strong>{state.closed ? 'Голосование завершено' : 'Голосование открыто'}</strong><p>{nomination.title}</p></div>
      <button className="button outline" onClick={() => setConfirm(true)}><LockKeyhole size={17} /> {state.closed ? 'Открыть снова' : 'Закрыть голосование'}</button>
    </div>
    <div className="tabs" aria-label="Разделы оргкомитета">
      {[['films', 'Дела', Film], ['results', 'Статистика', BarChart3], ['voters', 'Голоса', Users], ['guests', 'Гости', Users], ...(owner ? [['team', 'Менеджеры', Users]] : [])]
        .map(([id, label, Icon]) => <button key={id} type="button" className={id === tab ? 'active' : ''} aria-pressed={id === tab} onClick={() => setTab(id)}><Icon size={17} /> {label}</button>)}
    </div>
    <section className="admin-panel">
      {tab === 'films' && <>
        <div className="panel-title"><h2>Дела конкурса</h2><button className="button gold" onClick={() => setEditor({})}><Plus size={18} /> Добавить дело</button></div>
        {state.films.map((film) => <div key={film.id} className="admin-film"><Cover src={film.image} title={film.title} /><div><strong>{film.title}</strong><p>{film.authors}</p></div><button className="button icon-button" aria-label={`Редактировать: ${film.title}`} onClick={() => setEditor(film)}><Pencil size={17} /></button></div>)}
      </>}
      {tab === 'results' && <>
        <div className="panel-title"><h2>Результаты</h2><button className="button outline" disabled={downloading || !statistics} onClick={async () => {
          setDownloading(true)
          try { await exportResults(statistics) } catch { notify('Не удалось скачать изображение.') }
          finally { setDownloading(false) }
        }}><Download size={17} /> {downloading ? 'Подготовка…' : 'Скачать PNG'}</button></div>
        {statistics ? <Results state={statistics} /> : <p className="muted" role="status">Загружаем результаты…</p>}
      </>}
      {tab === 'voters' && <VoterList films={state.films} onError={failure} />}
      {tab === 'guests' && <GuestList onError={failure} notify={notify} />}
      {tab === 'team' && owner && <ManagerList onError={failure} notify={notify} />}
    </section>
    {editor && <FilmForm existing={editor.id ? editor : null} close={() => setEditor(null)} submit={async (payload) => {
      const path = editor.id ? `/panel/works/${encodeURIComponent(editor.id)}` : '/panel/works'
      try {
        const film = await api(path, { method: editor.id ? 'PUT' : 'POST', body: payload })
        setState((current) => ({ ...current, films: editor.id ? current.films.map((old) => old.id === film.id ? film : old) : [...current.films, film] }))
        setEditor(null)
        notify('Дело сохранено')
      } catch (error) {
        if (error.status === 401) expire()
        throw error
      }
    }} />}
    {confirm && <Modal title={state.closed ? 'Открыть голосование?' : 'Закрыть голосование?'} close={() => setConfirm(false)}>
      <p className="muted">{state.closed ? 'Зрители снова смогут голосовать и менять свой выбор.' : 'Зрители увидят сообщение о закрытии и больше не смогут менять свои голоса.'}</p>
      <div className="dialog-actions"><button className="button outline" onClick={() => setConfirm(false)}>Отмена</button><button className="button gold" disabled={savingStatus} onClick={setContestStatus}>{state.closed ? 'Открыть' : 'Закрыть'}</button></div>
    </Modal>}
  </main>
}








