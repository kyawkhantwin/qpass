"use client"

import { useEffect, useMemo, useState } from "react"
import { branchClockFormatter, branchDateFormatter } from "@qms/utils/date"

export function DisplayClock({ timeZone }: { timeZone: string }) {
  const [time, setTime] = useState<Date>()
  const clock = useMemo(() => branchClockFormatter(timeZone), [timeZone])
  const date = useMemo(() => branchDateFormatter(timeZone), [timeZone])

  useEffect(() => {
    const tick = () => setTime(new Date())
    tick()
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [])

  return <div className="text-right">
    <time className="block text-[clamp(1.75rem,4vw,4rem)] font-semibold tabular-nums" dateTime={time?.toISOString()}>{time && clock.format(time)}</time>
    <span className="text-muted-foreground">{time && date.format(time)}</span>
  </div>
}
