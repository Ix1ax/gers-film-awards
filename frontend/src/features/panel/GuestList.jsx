import { useEffect, useMemo, useState } from 'react'
import { Check, Pencil, Search } from 'lucide-react'
import { Modal } from '../../shared/parts'
import { api } from '../../api/client'

const normalize = (v) => String(v ?? '').toLowerCase().replaceAll('ё', 'е').trim()

function Editor({ guest, close, save }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [reset, setReset] = useState(false)
  return <Modal title="Редактировать гостя" close={close}>
    <form className="form" onSubmit={async (event) => {
      event.preventDefault()
      const fields = new FormData(event.currentTarget)
      setBusy(true); setError('')
      try { await save({ name: fields.get('name'), login: fields.get('login'), table: Number(fields.get('table')), password: reset ? '' : fields.get('password'), resetPassword: reset }) }
      catch (e) { setError(e.message) } finally { setBusy(false) }
    }}>
      <label>Имя и фамилия<input name="name" required maxLength={100} defaultValue={guest.name} /></label>
      <label>Логин<input name="login" required maxLength={100} defaultValue={guest.login} autoComplete="off" /></label>
      <label>Номер столика<input name="table" type="number" min={1} max={9999} required defaultValue={guest.table} /></label>
      <label>Новый пароль<input name="password" type="password" autoComplete="new-password" maxLength={128} disabled={reset} placeholder="Оставить текущий пароль" /></label>
      <label><input type="checkbox" checked={reset} onChange={(e) => setReset(e.target.checked)} /> Использовать номер столика как пароль</label>
      <p className="muted">Текущий пароль {guest.customPassword ? 'настроен отдельно' : 'совпадает с номером столика'}. Голос гостя сохраняется.</p>
      {error && <p className="form-error" role="alert">{error}</p>}
      <button className="button gold" disabled={busy}><Check size={17} /> {busy ? 'Сохранение…' : 'Сохранить'}</button>
    </form>
  </Modal>
}

export default function GuestList({ onError, notify }) {
  const [guests, setGuests] = useState(null)
  const [query, setQuery] = useState('')
  const [table, setTable] = useState('')
  const [vote, setVote] = useState('')
  const [page, setPage] = useState(0)
  const [editing, setEditing] = useState(null)
  useEffect(() => {
    const controller = new AbortController()
    const refresh = () => api('/panel/guests', { signal: controller.signal }).then(setGuests).catch(e => { if (e.name !== 'AbortError') onError(e) })
    refresh()
    const timer = setInterval(refresh, 15000)
    return () => { clearInterval(timer); controller.abort() }
  }, [])
  const tables = useMemo(() => [...new Set((guests || []).map(g => g.table))].sort((a,b) => a-b), [guests])
  const films = useMemo(() => [...new Set((guests || []).map(g => g.film).filter(Boolean))].sort(), [guests])
  const filtered = (guests || []).filter(g => normalize(query).split(/\s+/).every(word => normalize(g.name + ' ' + g.login).includes(word)) && (!table || String(g.table) === table) && (!vote || (vote === '__none' ? !g.film : g.film === vote)))
  const pages = Math.ceil(filtered.length / 20)
  const active = Math.min(page, Math.max(0, pages - 1))
  return <>
    <div className="panel-title"><h2>Гости</h2><p className="muted">{guests?.length ?? 0} гостей</p></div>
    <div className="voter-filters">
      <label>Имя, фамилия или логин<span className="search-field"><Search size={16}/><input value={query} onChange={e => { setQuery(e.target.value); setPage(0) }} placeholder="Поиск гостя"/></span></label>
      <label>Столик<select value={table} onChange={e=>{setTable(e.target.value);setPage(0)}}><option value="">Все столы</option>{tables.map(t=><option key={t} value={t}>Стол {t}</option>)}</select></label>
      <label>Голосование<select value={vote} onChange={e=>{setVote(e.target.value);setPage(0)}}><option value="">Все голоса</option><option value="__none">Не голосовал</option>{films.map(f=><option key={f} value={f}>{f}</option>)}</select></label>
    </div>
    {!guests ? <p className="muted">Загружаем гостей…</p> : <div className="table-scroll"><table className="voter-table"><thead><tr><th>Гость</th><th>Логин</th><th>Стол</th><th>Голос</th><th>Действие</th></tr></thead><tbody>
      {filtered.slice(active*20,active*20+20).map(g=><tr key={g.id}><td data-field="Гость">{g.name}</td><td data-field="Логин">{g.login}</td><td data-field="Стол">{g.table}</td><td data-field="Голос">{g.film || 'Не голосовал'}</td><td data-field="Действие"><button className="button icon-button" aria-label={'Редактировать '+g.name} onClick={()=>setEditing(g)}><Pencil size={16}/></button></td></tr>)}
    </tbody></table>{filtered.length===0 && <p className="muted">Гости не найдены.</p>}</div>}
    <div className="voter-pagination"><span>{filtered.length} гостей</span><div><button className="button outline" disabled={active===0} onClick={()=>setPage(active-1)}>Назад</button><button className="button outline" disabled={active+1>=pages} onClick={()=>setPage(active+1)}>Далее</button></div></div>
    {editing && <Editor key={editing.id} guest={editing} close={()=>setEditing(null)} save={async payload=>{
      try { const saved=await api('/panel/guests/'+editing.id,{method:'PUT',body:payload}); setGuests(items=>items.map(g=>g.id===saved.id?saved:g));setEditing(null);notify('Данные гостя сохранены') }
      catch(e){if(e.status===401)onError(e);throw e}
    }}/>}
  </>
}

