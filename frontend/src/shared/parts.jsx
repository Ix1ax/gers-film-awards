import { useEffect, useRef, useState } from 'react'
import { Aperture, X } from 'lucide-react'
import { coverSource, drawTitleCover } from './cover'

function TitleCover({ title, className }) {
  const canvas = useRef(null)
  useEffect(() => {
    const node = canvas.current
    let cancelled = false
    const paint = () => {
      if (!cancelled) drawTitleCover(node.getContext('2d'), title, 0, 0, node.width, node.height)
    }
    paint()
    document.fonts.load('800 32px Unbounded', title.toLocaleUpperCase('ru')).then(paint, () => {})
    return () => { cancelled = true }
  }, [title])

  return <canvas ref={canvas} width={760} height={420} className={`title-cover ${className}`} aria-hidden="true" />
}

export function Cover({ src, title, className = '' }) {
  const source = coverSource(src)
  const [unavailable, setUnavailable] = useState('')
  if (source && unavailable !== source) {
    return <img className={className} src={source} alt="" onError={() => setUnavailable(source)} />
  }
  return <TitleCover title={title} className={className} />
}

export function Modal({ title, children, close, className = '' }) {
  const ref = useRef(null)
  const dismiss = useRef(close)
  dismiss.current = close
  useEffect(() => {
    const dialog = ref.current
    const previous = document.activeElement
    const overflow = document.body.style.overflow
    dialog.showModal()
    document.body.style.overflow = 'hidden'
    return () => {
      dialog.close()
      document.body.style.overflow = overflow
      previous?.focus()
    }
  }, [])

  return <dialog ref={ref} className={`modal ${className}`} aria-labelledby="modal-heading" onCancel={(event) => {
    event.preventDefault()
    dismiss.current()
  }} onClick={(event) => {
    if (event.target === event.currentTarget) {
      const bounds = event.currentTarget.getBoundingClientRect()
      if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) dismiss.current()
    }
  }}>
    <div className="modal-heading"><h2 id="modal-heading">{title}</h2><button className="button icon-button" type="button" aria-label="Закрыть окно" onClick={close}><X size={20} /></button></div>
    {children}
  </dialog>
}

export function Loader() {
  return <div className="loader" aria-hidden="true">
    <div className="loader-seal"><Aperture size={38} strokeWidth={1.1} /></div>
  </div>
}




