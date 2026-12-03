"use client"

import { useEffect, useState } from "react"
import { formatDuration } from "@qms/utils/duration"

export function ServiceTimer({ startedAt }: { startedAt: string }) {
  const [now, setNow] = useState<number>()
  useEffect(() => {
    const tick = () => setNow(Date.now())
    tick()
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [])
  return <p className="tabular-nums">Service duration {now === undefined ? "—" : formatDuration((now - Date.parse(startedAt)) / 1000)}</p>
}
