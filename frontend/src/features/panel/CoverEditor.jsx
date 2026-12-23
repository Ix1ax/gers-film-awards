import { useEffect, useMemo, useRef, useState } from 'react'
import { Check, RotateCcw, RotateCw, X } from 'lucide-react'

const WIDTH = 1280, HEIGHT = 720
const clamp = (n, min, max) => Math.min(max, Math.max(min, n))
const defaults = { mode: 'fit', background: 'blur', zoom: 1, angle: 0, x: 0, y: 0 }

function makeBackdrop(image) {
  const c = document.createElement('canvas')
  c.width = 320; c.height = 180
  const ctx = c.getContext('2d')
  ctx.fillStyle = '#1c100f'
  ctx.fillRect(0, 0, c.width, c.height)
  const scale = Math.max(c.width / image.naturalWidth, c.height / image.naturalHeight) * 1.17
  const w = image.naturalWidth * scale, h = image.naturalHeight * scale
  ctx.filter = 'blur(10px)'
  ctx.drawImage(image, (c.width - w) / 2, (c.height - h) / 2, w, h)
  ctx.filter = 'none'
  ctx.fillStyle = 'rgba(20,12,11,0.6)'
  ctx.fillRect(0, 0, c.width, c.height)
  return c
}

function render(canvas, image, settings, backdrop) {
  const ctx = canvas.getContext('2d')
  const { mode, zoom, angle, x, y } = settings
  const rad = angle * Math.PI / 180
  const sin = Math.abs(Math.sin(rad)), cos = Math.abs(Math.cos(rad))
  const iw = image.naturalWidth, ih = image.naturalHeight
  const base = mode === 'fit'
    ? Math.min(WIDTH / (iw * cos + ih * sin), HEIGHT / (iw * sin + ih * cos))
    : Math.max((WIDTH * cos + HEIGHT * sin) / iw, (WIDTH * sin + HEIGHT * cos) / ih)
  const scale = base * zoom
  ctx.fillStyle = '#1c100f'
  ctx.fillRect(0, 0, WIDTH, HEIGHT)
  if (settings.background === 'blur') ctx.drawImage(backdrop, 0, 0, WIDTH, HEIGHT)
  ctx.save()
  ctx.translate(WIDTH / 2 + x, HEIGHT / 2 + y)
  ctx.rotate(rad)
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(image, -iw * scale / 2, -ih * scale / 2, iw * scale, ih * scale)
  ctx.restore()
}

export default function CoverEditor({ image, apply, cancel }) {
  const canvas = useRef(null)
  const drag = useRef(null)
  const backdrop = useMemo(() => makeBackdrop(image), [image])
  const [settings, setSettings] = useState(defaults)
  const [error, setError] = useState('')
  const patch = (next) => setSettings(current => ({ ...current, ...next }))
  useEffect(() => { render(canvas.current, image, settings, backdrop) }, [image, settings, backdrop])
  const turn = delta => patch({ angle: ((settings.angle + delta + 540) % 360) - 180 })
  const step = event => {
    const offsets = { ArrowLeft: [-20, 0], ArrowRight: [20, 0], ArrowUp: [0, -20], ArrowDown: [0, 20] }
    const offset = offsets[event.key]
    if (!offset) return
    event.preventDefault()
    patch({ x: clamp(settings.x + offset[0], -WIDTH / 2, WIDTH / 2), y: clamp(settings.y + offset[1], -HEIGHT / 2, HEIGHT / 2) })
  }
  return <section className="cover-editor" aria-label="Редактор обложки">
    <div className="cover-editor-header"><strong>Кадр 16:9</strong><small>1280×720</small></div>
    <canvas ref={canvas} width={WIDTH} height={HEIGHT} tabIndex={0} aria-label="Предпросмотр. Перетаскивайте мышью или стрелками." onKeyDown={step}
      onPointerDown={e => {
        if (e.pointerType === 'mouse' && e.button !== 0) return
        const rect = e.currentTarget.getBoundingClientRect()
        drag.current = { id: e.pointerId, startX: e.clientX, startY: e.clientY, x: settings.x, y: settings.y, width: rect.width, height: rect.height }
        e.currentTarget.setPointerCapture(e.pointerId)
      }}
      onPointerMove={e => {
        const d = drag.current
        if (!d || d.id !== e.pointerId) return
        patch({ x: clamp(d.x + (e.clientX - d.startX) * WIDTH / d.width, -WIDTH / 2, WIDTH / 2), y: clamp(d.y + (e.clientY - d.startY) * HEIGHT / d.height, -HEIGHT / 2, HEIGHT / 2) })
      }}
      onPointerUp={() => { drag.current = null }} onPointerCancel={() => { drag.current = null }} onLostPointerCapture={() => { drag.current = null }}

    />
    <p className="muted">Передвигайте изображение прямо на кадре. Именно этот кадр увидят участники.</p>
    <div className="cover-modes">
      <button type="button" className={'button '+(settings.mode === 'fit' ? 'gold' : 'outline')} aria-pressed={settings.mode === 'fit'} onClick={() => patch({ mode: 'fit', zoom: 1, x: 0, y: 0 })}>Вписать целиком</button>
      <button type="button" className={'button '+(settings.mode === 'fill' ? 'gold' : 'outline')} aria-pressed={settings.mode === 'fill'} onClick={() => patch({ mode: 'fill', zoom: 1, x: 0, y: 0 })}>Заполнить кадр</button>
    </div>
    <div className="cover-modes">
      <button type="button" className={'button '+(settings.background === 'blur' ? 'gold' : 'outline')} aria-pressed={settings.background === 'blur'} onClick={() => patch({ background: 'blur' })}>Размытый фон</button>
      <button type="button" className={'button '+(settings.background === 'dark' ? 'gold' : 'outline')} aria-pressed={settings.background === 'dark'} onClick={() => patch({ background: 'dark' })}>Тёмный фон</button>
    </div>
    <label className="cover-slider">Масштаб <output>{Math.round(settings.zoom * 100)}%</output><input type="range" min={0.5} max={3} step={0.01} value={settings.zoom} onChange={e => patch({ zoom: Number(e.target.value) })} /></label>
    <label className="cover-slider">Поворот <output>{settings.angle}°</output><input type="range" min={-180} max={180} step={1} value={settings.angle} onChange={e => patch({ angle: Number(e.target.value) })} /></label>
    <div className="cover-modes">
      <button type="button" className="button outline" onClick={() => turn(-90)} aria-label="Повернуть влево на 90 градусов"><RotateCcw size={16}/> −90°</button>
      <button type="button" className="button outline" onClick={() => turn(90)} aria-label="Повернуть вправо на 90 градусов"><RotateCw size={16}/> +90°</button>
      <button type="button" className="button outline" onClick={() => setSettings(defaults)}>Сбросить</button>
    </div>
    {error && <p className="form-error" role="alert">{error}</p>}
    <div className="cover-modes">
      <button type="button" className="button outline" onClick={cancel}><X size={16}/> Отмена</button>
      <button type="button" className="button gold" onClick={() => {
        render(canvas.current, image, settings, backdrop)
        let result = canvas.current.toDataURL('image/jpeg', 0.88)
        if (result.length > 1390000) result = canvas.current.toDataURL('image/jpeg', 0.72)
        if (result.length > 1390000) { setError('Не удалось сжать обложку до 1 МБ.'); return }
        apply(result)
      }}><Check size={17}/> Применить кадр</button>
    </div>
  </section>
}



