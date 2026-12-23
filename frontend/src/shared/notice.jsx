import { useEffect, useRef, useState } from 'react'
import { Sparkles } from 'lucide-react'

export function useNotice() {
  const [message, setMessage] = useState('')
  const timer = useRef(null)
  useEffect(() => () => clearTimeout(timer.current), [])
  return [
    message,
    (value) => {
      clearTimeout(timer.current)
      setMessage(value)
      timer.current = setTimeout(() => setMessage(''), 3600)
    },
  ]
}

export function Notice({ message }) {
  return <div className="toast-region" aria-live="polite">{message && <div className="toast"><Sparkles size={17} /> {message}</div>}</div>
}
