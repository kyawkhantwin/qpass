"use client"

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react"

// Browsers store timeout delays as signed 32-bit milliseconds.
const maxTimeout = 2_147_483_647

function useCapacity(maxColumns: number, heightScale: number) {
  const viewport = useRef<HTMLDivElement>(null)
  const probe = useRef<HTMLUListElement>(null)
  const [size, setSize] = useState({ columns: 1, rows: 1, rowHeight: 0 })
  useEffect(() => {
    const element = viewport.current
    const sample = probe.current
    if (!element || !sample) return
    function measure() {
      if (!element || !sample) return
      const css = getComputedStyle(element)
      const gap = parseFloat(css.getPropertyValue("--queue-gap"))
      const width = Math.max(parseFloat(css.getPropertyValue("--queue-card-width")), Math.ceil(sample.getBoundingClientRect().width))
      const rowHeight = Math.max(
        Math.ceil(parseFloat(css.getPropertyValue("--queue-card-height")) * heightScale),
        ...Array.from(sample.children, (card) => Math.ceil(card.getBoundingClientRect().height)),
      )
      const columns = Math.max(1, Math.min(maxColumns, Math.floor((element.clientWidth + gap) / (width + gap))))
      const rows = Math.max(1, Math.floor((element.clientHeight + gap) / (rowHeight + gap)))
      setSize((previous) => previous.columns === columns && previous.rows === rows && previous.rowHeight === rowHeight
        ? previous : { columns, rows, rowHeight })
    }
    measure()
    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", measure)
      return () => window.removeEventListener("resize", measure)
    }
    const observer = new ResizeObserver(measure)
    observer.observe(element)
    observer.observe(sample)
    return () => observer.disconnect()
  }, [heightScale, maxColumns])
  return { viewport, probe, ...size }
}

export function QueueCarousel<T>({
  items, itemKey, renderItem, interval, maxColumns, heightScale,
}: {
  items: T[]
  itemKey: (item: T) => string
  renderItem: (item: T) => ReactNode
  interval: number
  maxColumns: number
  heightScale: number
}) {
  const { viewport, probe, columns, rows, rowHeight } = useCapacity(maxColumns, heightScale)
  const perSlide = columns * rows
  const [rotation, setRotation] = useState<{ ids: string[]; index: number; previous?: string[]; revision: number }>({
    ids: [], index: 0, revision: 0,
  })
  const latest = items.map(itemKey)
  const byID = new Map(items.map((item) => [itemKey(item), item]))
  const stillActive = rotation.ids.filter((id) => byID.has(id))
  const rotating = latest.length > perSlide
  const ids = rotating && stillActive.length > perSlide ? stillActive : latest
  const lastIndex = Math.max(0, Math.ceil(ids.length / perSlide) - 1)
  const index = Math.min(rotation.index, lastIndex)
  const current = ids.slice(index * perSlide, (index + 1) * perSlide)
  const currentSlide = useRef({ latest, ids, index, lastIndex, current })
  useEffect(() => { currentSlide.current = { latest, ids, index, lastIndex, current } })

  useEffect(() => {
    if (!rotating) return
    let timer: number
    let nextSlideAt = performance.now() + interval
    function schedule() {
      const remaining = Math.ceil(nextSlideAt - performance.now())
      timer = window.setTimeout(advance, Math.min(maxTimeout, Math.max(0, remaining)))
    }
    function advance() {
      if (performance.now() < nextSlideAt) {
        schedule()
        return
      }
      const frame = currentSlide.current
      const wrap = frame.index >= frame.lastIndex
      setRotation((previous) => ({
        index: wrap ? 0 : frame.index + 1,
        ids: wrap ? frame.latest : frame.ids,
        previous: frame.current,
        revision: previous.revision + 1,
      }))
      nextSlideAt = performance.now() + interval
      schedule()
    }
    schedule()
    return () => window.clearTimeout(timer)
  }, [interval, rotating])

  useEffect(() => {
    if (!rotation.previous) return
    const finish = setTimeout(() => setRotation((previous) => ({ ...previous, previous: undefined })), 400)
    return () => clearTimeout(finish)
  }, [rotation.previous])

  const previous = rotating ? rotation.previous : undefined
  function draw(slide: string[], outgoing = false) {
    return (
      <ul
        key={outgoing ? "outgoing" : rotation.revision}
        aria-hidden={outgoing || undefined}
        className={previous ? (outgoing ? "qpass-slide-out" : "qpass-slide-in") : undefined}
      >
        {slide.map((id) => {
          const ticket = byID.get(id)
          return ticket ? renderItem(ticket) : <li key={id} aria-hidden="true" />
        })}
      </ul>
    )
  }

  return (
    <div className="qpass-carousel-layout" style={{ "--queue-height-scale": heightScale } as CSSProperties}>
      <div ref={viewport} className="qpass-carousel-viewport" style={{
        "--queue-columns": columns,
        "--queue-row-height": rowHeight > 0 ? `${rowHeight}px` : undefined,
      } as CSSProperties}>
        <ul ref={probe} aria-hidden="true" className="qpass-carousel-measure">{items.map(renderItem)}</ul>
        {previous && draw(previous, true)}
        {draw(current)}
      </div>
      {lastIndex > 0 && (
        <div className="qpass-carousel-footer">
          <div className="qpass-carousel-bars" role="img" aria-label={`Slide ${index + 1} of ${lastIndex + 1}`}>
            {Array.from({ length: Math.min(8, lastIndex + 1) }, (_, bar) => (
              <span key={bar} data-current={bar === Math.round(index * Math.min(7, lastIndex) / lastIndex) || undefined} />
            ))}
          </div>
        </div>
      )}
    </div>
  )
}
