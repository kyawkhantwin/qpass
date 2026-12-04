"use client"

import { useEffect, useMemo, useState } from "react"

export function DisplayClock({ timeZone }: { timeZone: string }) {
  const [time, setTime] = useState<Date>()
  const clock = useMemo(
    () =>
      new Intl.DateTimeFormat(undefined, { timeZone, hour: "2-digit", minute: "2-digit", hourCycle: "h23" }),
    [timeZone],
  )

  useEffect(() => {
    const tick = () => setTime(new Date())
    tick()
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [])

  return (
    <time
      className="shrink-0 text-[clamp(1rem,1.8vw,1.75rem)] font-semibold tabular-nums"
      dateTime={time?.toISOString()}
    >
      {time && clock.format(time)}
    </time>
  )
}
