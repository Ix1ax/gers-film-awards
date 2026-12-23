import { useEffect, useState } from 'react'
import { Check, ChevronLeft, ChevronRight, Copy, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { Modal } from '../../shared/parts'
import { api } from '../../api/client'
import FilterDropdown from './FilterDropdown'


export function VoterList({ films, onError }) {
  const [query, setQuery] = useState('')
  const [filmId, setFilmId] = useState('')
  const [perPage, setPerPage] = useState(5)
  const [page, setPage] = useState(0)
  const [result, setResult] = useState(null)

  useEffect(() => {
    const controller = new AbortController()
    const params = new URLSearchParams({ q: query, film: filmId, limit: perPage, page })
    setResult(null)
    const refresh = () => api(`/panel/voters?${params}`, { signal: controller.signal }).then(setResult).catch((error) => {
      if (error.name !== 'AbortError') onError(error)
    })
    const delay = setTimeout(refresh, 200)
    const timer = setInterval(refresh, 14000)
    return () => {
      clearTimeout(delay)
      clearInterval(timer)
      controller.abort()
    }
  }, [query, filmId, perPage, page])

  const { rows = [], total = 0, page: active = 0 } = result || {}
  const pages = Math.ceil(total / perPage)
  const offset = active * perPage

  return <>
    <div className="panel-title"><h2>Кто проголосовал</h2></div>
    <div className="voter-filters">
      <label>Поиск по фамилии и имени<span className="search-field"><Search size={16} /><input type="search" placeholder="Например, Волкова Анна" value={query} onChange={(event) => {
        setQuery(event.target.value)
        setPage(0)
      }} /></span></label>
      <FilterDropdown label="Дело" value={filmId} options={[{ value: '', label: 'Все дела' }, ...films.map((film) => ({ value: film.id, label: film.title }))]} onChange={(value) => {
        setFilmId(value)
        setPage(0)
      }} />
    </div>
    {!result ? <p className="muted filter-empty">Загружаем участников…</p> : total > 0 ? <div className="table-scroll"><table className="voter-table"><thead><tr><th scope="col">ФИО</th><th scope="col">Столик</th><th scope="col">Дело</th></tr></thead><tbody>
      {rows.map((vote) => <tr key={vote.id}>
        <td data-field="ФИО">{vote.name}</td>
        <td data-field="Столик">{vote.table}</td>
        <td data-field="Дело">{vote.film}</td>
      </tr>)}
    </tbody></table></div> : <p className="muted filter-empty">По этим фильтрам никого не нашли.</p>}
    <div className="voter-pagination">
      <FilterDropdown label="На странице" value={perPage} options={[5, 10, 20].map((value) => ({ value, label: String(value) }))} opensUp onChange={(value) => {
        setPerPage(value)
        setPage(0)
      }} />
      <div>
        <span aria-live="polite">{total ? `${offset + 1}–${Math.min(offset + perPage, total)} из ${total}` : '0 участников'}</span>
        <button type="button" className="button icon-button" aria-label="Предыдущая страница" disabled={active === 0} onClick={() => setPage(active - 1)}><ChevronLeft size={17} /></button>
        <button type="button" className="button icon-button" aria-label="Следующая страница" disabled={active + 1 >= pages} onClick={() => setPage(active + 1)}><ChevronRight size={17} /></button>
      </div>
    </div>
  </>
}

function ManagerForm({ manager, save, close }) {
  const stored = manager?.login
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return <Modal title={manager ? 'Доступ менеджера' : 'Новый менеджер'} close={close}>
    <form className="form" onSubmit={async (event) => {
      event.preventDefault()
      const fields = new FormData(event.currentTarget)
      const name = fields.get('name').trim()
      const login = fields.get('login').trim().toLowerCase()
      const password = fields.get('password').trim()
      if (!name) return setError('Укажите ФИО менеджера.')
      if (!/^[a-z0-9._-]{3,40}$/.test(login)) return setError('Логин должен содержать от 3 до 40 латинских букв, цифр, точек, дефисов или подчёркиваний.')
      if ((!stored || password) && password.length < 12) return setError('Пароль должен содержать минимум 12 символов.')
      setError('')
      setBusy(true)
      try {
        await save({ name, login, password })
      } catch (failure) {
        setError(failure.message)
      } finally {
        setBusy(false)
      }
    }}>
      <label>ФИО менеджера<input name="name" defaultValue={manager?.name} required maxLength={100} /></label>
      <label>Логин<input name="login" defaultValue={stored} autoCapitalize="none" spellCheck={false} required maxLength={40} /></label>
      <label>{stored ? 'Новый пароль' : 'Пароль'}<input name="password" type="password" autoComplete="new-password" placeholder={stored ? 'Оставить текущий пароль' : 'Минимум 12 символов'} required={!stored} maxLength={128} /></label>
      {error && <p className="form-error" role="alert">{error}</p>}
      <button className="button gold" disabled={busy}><Check size={17} /> {busy ? 'Сохранение…' : 'Сохранить доступ'}</button>
    </form>
  </Modal>
}

export function ManagerList({ onError, notify }) {
  const [managers, setManagers] = useState([])
  const [editing, setEditing] = useState(null)
  const [deleting, setDeleting] = useState(null)
  const [removing, setRemoving] = useState(false)
  const [handover, setHandover] = useState(null)
  const closeEditor = () => setEditing(null)

  useEffect(() => {
    const controller = new AbortController()
    api('/panel/managers', { signal: controller.signal }).then(setManagers).catch((error) => {
      if (error.name !== 'AbortError') onError(error)
    })
    return () => controller.abort()
  }, [])

  return <>
    <div className="panel-title"><h2>Менеджеры</h2><button className="button gold" onClick={() => setEditing({})}><Plus size={17} /> Добавить менеджера</button></div>
    {managers.map((manager) => <div className="manager-row" key={manager.id}>
      <div><strong>{manager.name}</strong><p>{manager.login}</p></div>
      {manager.role === 'owner' ? <span>Главный менеджер</span> : <div className="manager-actions">
        <button className="button icon-button" aria-label={`Редактировать: ${manager.name}`} onClick={() => setEditing(manager)}><Pencil size={16} /></button>
        <button className="button icon-button danger" aria-label={`Удалить: ${manager.name}`} onClick={() => setDeleting(manager)}><Trash2 size={16} /></button>
      </div>}
    </div>)}
    {editing && <ManagerForm manager={editing.id ? editing : null} close={closeEditor} save={async (record) => {
      try {
        const saved = await api(editing.id ? `/panel/managers/${editing.id}` : '/panel/managers', {
          method: editing.id ? 'PUT' : 'POST', body: record,
        })
        setManagers((items) => editing.id ? items.map((item) => item.id === saved.id ? saved : item) : [...items, saved])
        closeEditor()
        if (record.password) setHandover({ login: saved.login, password: record.password })
        else notify('Доступ обновлён')
      } catch (error) {
        if (error.status === 401) onError(error)
        throw error
      }
    }} />}
    {deleting && <Modal title="Удалить менеджера?" close={() => setDeleting(null)}>
      <p className="muted">У {deleting.name} больше не будет доступа к кабинету.</p>
      <div className="dialog-actions"><button className="button outline" onClick={() => setDeleting(null)}>Отмена</button>
        <button className="button danger danger-solid" disabled={removing} onClick={async () => {
          setRemoving(true)
          try {
            await api(`/panel/managers/${deleting.id}`, { method: 'DELETE' })
            setManagers((items) => items.filter((item) => item.id !== deleting.id))
            setDeleting(null)
            notify('Менеджер удалён')
          } catch (error) {
            setDeleting(null)
            onError(error)
          } finally { setRemoving(false) }
        }}>Удалить</button>
      </div>
    </Modal>}
    {handover && <Modal title="Данные для входа" close={() => setHandover(null)}>
      <p className="muted">Передайте логин и пароль менеджеру. Пароль показывается только сейчас.</p>
      <dl className="credentials-preview"><dt>Логин</dt><dd>{handover.login}</dd><dt>Пароль</dt><dd>{handover.password}</dd></dl>
      <div className="dialog-actions">
        <button className="button outline" onClick={async () => {
          try {
            await navigator.clipboard.writeText(`Кабинет: ${new URL('panel', location.origin + import.meta.env.BASE_URL)}\nЛогин: ${handover.login}\nПароль: ${handover.password}`)
            notify('Данные скопированы')
            setHandover(null)
          } catch {
            notify('Выделите и скопируйте данные вручную.')
          }
        }}><Copy size={17} /> Скопировать</button>
        <button className="button gold" onClick={() => setHandover(null)}>Готово</button>
      </div>
    </Modal>}
  </>
}







