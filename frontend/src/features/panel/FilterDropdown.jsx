import { useEffect, useId, useRef, useState } from 'react'
import { Check, ChevronDown } from 'lucide-react'

export default function FilterDropdown({ label, value, options, onChange, opensUp = false }) {
  const id = useId()
  const root = useRef(null)
  const trigger = useRef(null)
  const items = useRef([])
  const [open, setOpen] = useState(false)
  const selected = Math.max(0, options.findIndex((option) => option.value === value))

  useEffect(() => {
    if (!open) return
    items.current[selected]?.focus()
    const dismiss = (event) => {
      if (!root.current?.contains(event.target)) setOpen(false)
    }
    document.addEventListener('pointerdown', dismiss)
    return () => document.removeEventListener('pointerdown', dismiss)
  }, [open, selected])

  function close() {
    setOpen(false)
    trigger.current?.focus()
  }

  return <div ref={root} className={`filter-dropdown${opensUp ? ' opens-up' : ''}`} onBlur={(event) => {
    if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false)
  }}>
    <span id={`${id}-label`} className="filter-label">{label}</span>
    <div className="filter-field">
      <button ref={trigger} type="button" className="filter-trigger" aria-labelledby={`${id}-label ${id}-value`} aria-expanded={open} aria-haspopup="listbox" aria-controls={open ? `${id}-list` : undefined}
        onClick={() => setOpen(!open)} onKeyDown={(event) => {
          if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault()
            setOpen(true)
          }
        }}>
        <span id={`${id}-value`}>{options[selected]?.label}</span><ChevronDown size={16} aria-hidden="true" />
      </button>
      {open && <div id={`${id}-list`} className="filter-options" role="listbox" aria-labelledby={`${id}-label`} onKeyDown={(event) => {
        if (event.key === 'Escape') {
          event.preventDefault()
          close()
          return
        }
        const index = items.current.indexOf(document.activeElement)
        const next = {
          ArrowDown: Math.min(options.length - 1, index + 1),
          ArrowUp: Math.max(0, index - 1),
          Home: 0,
          End: options.length - 1,
        }[event.key]
        if (next === undefined) return
        event.preventDefault()
        items.current[next]?.focus()
      }}>
        {options.map((option, index) => <button key={option.value} ref={(node) => { items.current[index] = node }} role="option" aria-selected={index === selected} tabIndex={-1}
          type="button" onClick={() => { onChange(option.value); close() }}>
          <span>{option.label}</span>{index === selected && <Check size={15} aria-hidden="true" />}
        </button>)}
      </div>}
    </div>
  </div>
}
