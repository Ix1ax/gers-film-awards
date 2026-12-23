import { useEffect, useState } from 'react'
import { ChevronLeft, LogIn } from 'lucide-react'
import { api } from '../../api/client'
import { Notice, useNotice } from '../../shared/notice'
import Admin from './Admin'

export function Panel() {
  const [manager, setManager] = useState(null)
  const [checking, setChecking] = useState(true)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [message, notify] = useNotice()

  useEffect(() => {
    const controller = new AbortController()
    api('/panel/session', { signal: controller.signal }).then(setManager).catch((failure) => {
      if (failure.name !== 'AbortError' && failure.status !== 401) setError(failure.message)
    }).finally(() => { if (!controller.signal.aborted) setChecking(false) })
    return () => controller.abort()
  }, [])

  async function logout() {
    try {
      await api('/panel/logout', { method: 'POST', body: {} })
      setManager(null)
    } catch (failure) { notify(failure.message) }
  }

  return <>
    {manager ? <Admin manager={manager} logout={logout} notify={notify} expire={() => setManager(null)} /> :
      <main className="container panel-login" id="panel-content">
        <a className="back" href={import.meta.env.BASE_URL}><ChevronLeft size={17} /> На афишу</a>
        <div className="panel-login-card">
          <h1>Вход в оргкомитет</h1>
          {checking ? <p role="status">Проверяем вход…</p> :
            <form className="form" onSubmit={async (event) => {
              event.preventDefault()
              const credentials = Object.fromEntries(new FormData(event.currentTarget))
              setError('')
              setBusy(true)
              try { setManager(await api('/panel/login', { method: 'POST', body: credentials })) }
              catch (failure) { setError(failure.message) }
              finally { setBusy(false) }
            }}>
              <label>Логин<input name="login" autoComplete="username" autoCapitalize="none" spellCheck={false} required maxLength={40} /></label>
              <label>Пароль<input name="password" type="password" autoComplete="current-password" required maxLength={128} /></label>
              {error && <p className="form-error" role="alert">{error}</p>}
              <button className="button gold" disabled={busy}><LogIn size={17} /> {busy ? 'Вход…' : 'Войти'}</button>
            </form>}
        </div>
      </main>}
    <Notice message={message} />
  </>
}
