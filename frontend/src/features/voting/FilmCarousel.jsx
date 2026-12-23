import { useEffect, useMemo, useState } from 'react'
import { ArrowLeft, ArrowRight, Check, Ticket } from 'lucide-react'
import useEmblaCarousel from 'embla-carousel-react'
import { WheelGesturesPlugin } from 'embla-carousel-wheel-gestures'
import { Cover } from '../../shared/parts'

export default function FilmCarousel({ films, currentVote, closed, onOpen }) {
  const count = films.length
  const slides = count === 2 ? [...films, ...films] : films
  const [startIndex] = useState(() => Math.max(0, films.findIndex((film) => film.id === currentVote)))
  const [position, setPosition] = useState(startIndex)
  const plugins = useMemo(() => [WheelGesturesPlugin()], [])
  const [viewport, carousel] = useEmblaCarousel({
    loop: count > 1,
    watchDrag: count > 1,
    containScroll: false,
    startIndex,
    breakpoints: { '(prefers-reduced-motion: reduce)': { duration: 0 } },
  }, plugins)
  const active = count ? position % count : 0
  const film = films[active]

  useEffect(() => {
    if (!carousel) return
    const select = (api) => setPosition(api.selectedScrollSnap())
    select(carousel)
    carousel.on('select', select).on('reInit', select)
    return () => { carousel.off('select', select).off('reInit', select) }
  }, [carousel])

  if (!film) return <p className="muted">В номинации пока нет дел.</p>

  function step(direction) {
    if (count < 2) return
    if (direction === 'previous') carousel?.scrollPrev()
    else carousel?.scrollNext()
  }

  return <section className="film-carousel" aria-label="Дела номинации" tabIndex={0} onKeyDown={(event) => {
    if (count > 1 && (event.key === 'ArrowLeft' || event.key === 'ArrowRight')) {
      event.preventDefault()
      step(event.key === 'ArrowLeft' ? 'previous' : 'next')
    }
  }}>
    <div ref={viewport} className={`carousel-viewport${count > 1 ? ' carousel-draggable' : ''}`} onDragStart={(event) => event.preventDefault()}>
      <div className="carousel-rail">
        {slides.map((item, index) => <button key={`${item.id}-${index}`} className="carousel-slide" type="button" aria-current={index === position} tabIndex={index === position ? 0 : -1}
          aria-label={index === position ? `О деле «${item.title}»` : `Показать дело «${item.title}»`}
          onClick={() => index === position ? onOpen(item) : carousel?.scrollTo(index)}>
          <Cover src={item.image} title={item.title} />
          {item.id === currentVote && <span className="selected-tag"><Check size={15} /> Ваш выбор</span>}
        </button>)}
      </div>
    </div>

    <div className="carousel-caption" aria-live="polite" aria-atomic="true"><h3>{film.title}</h3><p>{film.authors}</p></div>
    <button className="button carousel-vote" onClick={() => onOpen(film)}>
      {closed ? <ArrowRight size={17} /> : film.id === currentVote ? <Check size={17} /> : <Ticket size={17} />}
      {closed ? 'О деле' : film.id === currentVote ? 'Ваш голос' : 'Голосовать'}
    </button>
    {count > 1 && <div className="carousel-controls">
      <button type="button" aria-label="Предыдущее дело" onClick={() => step('previous')}><ArrowLeft size={20} /></button>
      <span className="carousel-count" aria-live="polite" aria-label={`Дело ${active + 1} из ${count}`}><strong>{active + 1}</strong> / {count}</span>
      <button type="button" aria-label="Следующее дело" onClick={() => step('next')}><ArrowRight size={20} /></button>
    </div>}
  </section>
}




