import { useEffect, useRef, useState } from 'react'
import { ArrowDown, ArrowRight, Check, ChevronRight, Cookie, Film, LockKeyhole, Ticket, UserRound } from 'lucide-react'
import FilmCarousel from './FilmCarousel'
import { contestTitle, media, nomination } from '../../shared/data'
import { api } from '../../api/client'
import { Notice, useNotice } from '../../shared/notice'
import { Cover, Loader, Modal } from '../../shared/parts'

const cookieName = 'gers_storage_notice'

function noticeAcknowledged() {
  const hasCookie = document.cookie.split(';').some((value) => value.trim() === `${cookieName}=seen`)
  return hasCookie || localStorage.getItem(cookieName) === 'seen'
}
const numberLabel = new Intl.PluralRules('ru')
const filmLabel = (count) => `${count} ${{ one: 'дело', few: 'дела', many: 'дел' }[numberLabel.select(count)] || 'дел'}`

function Hero({ closed }) {
  const background = media('gangster-hero.jpg')
  return <section className="hero-stage" aria-labelledby="hero-title" style={{ '--hero-photo': `url("${background}")` }}>
    <div className="container hero-frame">
      <img className="hero-image" src={background} alt="" fetchPriority="high" />
      <div className="hero-shade" />
      <div className="frame-lines" aria-hidden="true"><i /><i /><i /><i /></div>
      <div className="hero-copy">
        <p className="eyebrow hero-label"><span className="diamond" /> ГЕРС ТЕХНОЛОДЖИ</p>
        <h1 id="hero-title" aria-label={contestTitle}>Конкурс <em>гангстерских<br />зарисовок</em></h1>
        <p className="hero-description">Коллеги сняли свои дела. Ваш голос решит, кто получит приз за лучшую командную работу.</p>
        <div className="hero-actions">
          <a className="button gold" href="#nomination"><Ticket size={19} /> {closed ? 'Смотреть дела' : 'Выбрать дело'} <ArrowDown className="action-arrow" size={17} /></a>
        </div>
      </div>
    </div>
  </section>
}

function LoginForm({ submit }) {
  const [formError, setFormError] = useState('')
  const [busy, setBusy] = useState(false)
  return <form className="form" onSubmit={async (event) => {
    event.preventDefault()
    const { name, table } = Object.fromEntries(new FormData(event.currentTarget))
    setFormError('')
    setBusy(true)
    try { await submit({ name, table }) }
    catch (error) { setFormError(error.message) }
    finally { setBusy(false) }
  }}>
    <label>Логин<input name="name" autoComplete="username" placeholder="Иванов Иван" required maxLength={100} /></label>
    <label>Пароль<input name="table" type="password" autoComplete="current-password" placeholder="Номер столика, если не меняли" required maxLength={128} /></label>
    {formError && <p className="form-error" role="alert">{formError}</p>}
    <button className="button gold" disabled={busy}><Ticket size={18} /> {busy ? 'Вход…' : 'Продолжить'} <ArrowRight size={18} /></button>
  </form>
}

export default function VotingPage() {
  const [state, setState] = useState({ films: [], closed: false, guest: null, vote: '' })
  const [requestPending, setRequestPending] = useState(false)
  const [initial, setInitial] = useState(true)
  const [statusError, setStatusError] = useState('')
  const [showNotice, setShowNotice] = useState(() => !noticeAcknowledged())
  const [dialog, setDialog] = useState(null)
  const [toast, notify] = useNotice()
  const [loading, setLoading] = useState(() => !sessionStorage.getItem('gers-intro') && !matchMedia('(prefers-reduced-motion: reduce)').matches)
  const revision = useRef(0)
  const { guest, vote: currentVote } = state

  async function refresh(signal) {
    const version = ++revision.current
    try {
      const next = await api('/contest', { signal })
      if (version === revision.current) {
        setState(next)
        setStatusError('')
      }
    } catch (error) {
      if (error.name !== 'AbortError' && version === revision.current) setStatusError(error.message)
    } finally {
      if (!signal?.aborted && version === revision.current) setInitial(false)
    }
  }

  useEffect(() => {
    if (!loading) return
    const start = performance.now()
    const photo = document.querySelector('.hero-image')
    const tasks = [document.fonts.ready, photo?.decode().catch(() => {})]
    let endTimer
    const finish = () => {
      endTimer = setTimeout(() => {
        sessionStorage.setItem('gers-intro', '1')
        setLoading(false)
      }, Math.max(0, 620 - (performance.now() - start)))
    }
    const timeout = setTimeout(finish, 1250)
    Promise.allSettled(tasks).then(() => { clearTimeout(timeout); finish() })
    return () => { clearTimeout(timeout); clearTimeout(endTimer) }
  }, [loading])

  useEffect(() => {
    const controller = new AbortController()
    const navigate = () => {
      if (!location.hash) window.scrollTo(0, 0)
      if (location.hash === '#nomination') requestAnimationFrame(() => document.getElementById('nomination')?.scrollIntoView())
    }
    const sync = () => { if (!document.hidden) refresh(controller.signal) }
    refresh(controller.signal)
    window.addEventListener('hashchange', navigate)
    document.addEventListener('visibilitychange', sync)
    if (location.hash === '#nomination') navigate()
    const timer = setInterval(sync, 15000 + Math.random() * 5000)
    return () => {
      controller.abort()
      clearInterval(timer)
      window.removeEventListener('hashchange', navigate)
      document.removeEventListener('visibilitychange', sync)
    }
  }, [])

  async function enter(credentials, film) {
    const person = await api('/guest/login', { method: 'POST', body: credentials })
    setState((current) => ({ ...current, guest: person }))
    await refresh()
    setDialog(film ? { kind: 'film', film } : null)
    if (!film) notify('Вы вошли. Теперь можно голосовать.')
  }

  async function vote(film) {
    if (!guest) {
      setDialog({ kind: 'login', film })
      return
    }
    setRequestPending(true)
    try {
      const result = await api('/guest/vote', { method: 'PUT', body: { film: film.id } })
      ++revision.current
      setState((current) => ({ ...current, vote: result.vote }))
      setDialog(null)
      notify(currentVote ? 'Ваш выбор изменён' : 'Ваш голос принят')
    } catch (error) {
      await refresh()
      if (error.status === 401) setDialog({ kind: 'login', film })
      else {
        setDialog(null)
        notify(error.message)
      }
    } finally {
      setRequestPending(false)
    }
  }

  async function logout() {
    try {
      await api('/guest/logout', { method: 'POST', body: {} })
      ++revision.current
      setState((current) => ({ ...current, guest: null, vote: '' }))
      setDialog(null)
    } catch (error) {
      setDialog(null)
      notify(error.message)
    }
  }

  function acknowledgeNotice() {
    document.cookie = `${cookieName}=seen; Path=${import.meta.env.BASE_URL}; Max-Age=15552000; SameSite=Lax${location.protocol === 'https:' ? '; Secure' : ''}`
    if (!noticeAcknowledged()) localStorage.setItem(cookieName, 'seen')
    setShowNotice(false)
  }

  const close = () => setDialog(null)
  const openRules = () => setDialog({ kind: 'rules' })
  const film = dialog?.film && state.films.find((item) => item.id === dialog.film.id)

  return <>
    <a className="skip" href="#nomination">К содержимому</a>
    <header className="site-header">
      <div className="container header-inner" id="top">
        <nav className="nav" aria-label="Основное меню">
          <a href="#nomination" className="current">Голосование</a>
          <button type="button" onClick={openRules}>Правила</button>
        </nav>
        <button className="button outline profile" onClick={() => setDialog({ kind: guest ? 'account' : 'login' })}><UserRound size={17} /><span>{guest ? guest.name.split(/\s+/)[0] : 'Войти'}</span></button>
      </div>
    </header>

    <main>
      <Hero closed={state.closed} />
      <section id="nomination" className="ballot" aria-labelledby="nomination-title"><div className="container nomination">
        <div className="nomination-head">
          <div className="nomination-title">
            <p className="eyebrow">НОМИНАЦИЯ</p>
            <h2 id="nomination-title">{nomination.title}</h2>
          </div>
          {!initial && !statusError && !state.closed && <span className="status"><i /> Голосование открыто</span>}
        </div>
        {state.closed ? <p className="closed-notice" role="status"><LockKeyhole size={17} aria-hidden="true" /> Голосование закрыто, подводим итоги</p> :
          <div className="nomination-meta"><p>Отдайте голос за дело, в котором команда проявила себя лучше всего.</p><span><Film size={16} /> {filmLabel(state.films.length)}</span></div>}
        {initial && <p className="muted" role="status">Загружаем дела…</p>}
        {statusError && <div className="voting-note" role="alert"><span>{statusError}</span><button type="button" onClick={() => refresh()}>Повторить</button></div>}
        {!initial && !statusError && <FilmCarousel films={state.films} currentVote={currentVote} closed={state.closed} onOpen={(item) => setDialog({ kind: 'film', film: item })} />}
        {!state.closed && <div className="voting-note"><Ticket size={18} /><span>У вас один голос. Свой выбор можно изменить до закрытия голосования.</span><button type="button" onClick={openRules}>Правила <ChevronRight size={15} /></button></div>}
      </div></section>
    </main>

    <footer className="site-footer"><div className="container footer-inner">
      <p>Корпоративный конкурс · Герс Технолоджи</p>
      <button type="button" className="footer-link" onClick={() => setDialog({ kind: 'storage' })}>Cookie и данные</button>
    </div></footer>

    {dialog?.kind === 'login' && <Modal title="Вход для голосования" close={close}><LoginForm submit={(person) => enter(person, film)} /></Modal>}
    {dialog?.kind === 'rules' && <Modal title="Как голосовать" className="paper-modal" close={close}>
      <ol className="rules-steps">
        <li><div><h3>Выберите дело</h3><p>Листайте кадры и откройте дело, которое хотите поддержать.</p></div></li>
        <li><div><h3>Отдайте один голос</h3><p>Введите выданный логин и пароль (по умолчанию номер столика), затем подтвердите голос.</p></div></li>
        <li><div><h3>Смените выбор, если передумали</h3><p>Голос можно изменить до закрытия. Затем оргкомитет подведёт итоги.</p></div></li>
      </ol>
      <a className="button paper-action" href="#nomination" onClick={close}>К делам <ArrowRight size={17} /></a>
    </Modal>}
    {dialog?.kind === 'storage' && <Modal title="Cookie и данные в браузере" className="paper-modal" close={close}>
      <div className="storage-copy">
        <p>Мы используем cookie для входа и запоминаем, что вы прочитали это уведомление.</p>
        <p>Фамилия, имя, номер столика и голос обрабатываются на сервере конкурса.</p>
        <p>Результаты и список проголосовавших доступны оргкомитету.</p>
      </div>
      <button className="button paper-action" onClick={() => { acknowledgeNotice(); close() }}>Понятно <Check size={17} /></button>
    </Modal>}
    {dialog?.kind === 'account' && guest && <Modal title="Ваш профиль" close={close}>
      <p className="account-name">{guest.name}</p><p className="muted">Столик № {guest.table}</p>
      <button className="button outline" onClick={logout}>Выйти</button>
    </Modal>}
    {dialog?.kind === 'film' && film && <Modal title={film.title} close={close}>
      <Cover className="film-modal-poster" src={film.image} title={film.title} />
      <p className="film-modal-author">{film.authors}</p>
      {film.description && <p className="muted">{film.description}</p>}
      <button className={`button ${state.closed || currentVote === film.id ? 'outline' : 'gold'}`} disabled={requestPending || state.closed || currentVote === film.id} onClick={() => vote(film)}>
        {state.closed ? <LockKeyhole size={17} /> : currentVote === film.id ? <Check size={17} /> : <Ticket size={18} />}
        {state.closed ? 'Голосование закрыто' : currentVote === film.id ? 'Ваш голос за это дело' : !guest ? 'Войти и проголосовать' : currentVote ? 'Изменить свой голос' : 'Отдать голос'}
      </button>
    </Modal>}
    {showNotice && <aside className="storage-notice" aria-label="Уведомление о файлах cookie">
      <Cookie size={20} />
      <div><p><strong>Файлы cookie</strong></p><p>Используем cookie для входа. <button type="button" onClick={() => setDialog({ kind: 'storage' })}>Подробнее</button></p></div>
      <button type="button" className="button gold" onClick={acknowledgeNotice}>Понятно</button>
    </aside>}
    <Notice message={toast} />
    {loading && <Loader />}
  </>
}

















