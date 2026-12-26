export function carouselPage(ids: string[], capacity: number, pending?: string[]) {
  const active = new Set(ids)
  const rest = pending?.filter((id) => active.has(id))
  const cycle = rest?.length && ids.length > capacity ? rest : ids
  return {
    current: cycle.slice(0, capacity),
    remaining: cycle.slice(capacity),
    restarted: cycle !== rest,
  }
}
