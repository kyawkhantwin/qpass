"use client"

import { useEffect, useRef, useState } from "react"
import { DisplayClock } from "./display-clock"
import { createAnnouncementQueue, createChime } from "./announcement-queue"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { create } from "zustand"
import { displayState, issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { ApiError } from "@qms/api-client/core/error"
import { createRealtimeConnection, type ConnectionStatus } from "@qms/realtime/client"
import { Button } from "@qms/ui/components/button"

const usePreferences = create<{ muted: boolean; toggle: () => void }>((set) => ({
  muted: true,
  toggle: () => set((state) => ({ muted: !state.muted })),
}))
const useConnection = create<{ status: ConnectionStatus }>(() => ({ status: "IDLE" }))

export function DisplayScreen({ branchId, csrf, endpoint }: { branchId: string; csrf: string; endpoint: string }) {
  const client = useQueryClient()
  const chime = useRef<ReturnType<typeof createChime> | null>(null)
  const announcements = useRef<ReturnType<typeof createAnnouncementQueue> | null>(null)
  const [controlError, setControlError] = useState<string>()
  const muted = usePreferences((state) => state.muted)
  const toggle = usePreferences((state) => state.toggle)
  const connected = useConnection((state) => state.status === "CONNECTED")
  const query = useQuery({
    queryKey: ["display", branchId],
    queryFn: ({ signal }) => displayState(signal),
    refetchInterval: (query) => query.state.error instanceof ApiError && query.state.error.status === 401 ? false : connected ? 45_000 : 10_000,
  })
  const expired = query.error instanceof ApiError && query.error.status === 401

  useEffect(() => {
    const audio = createChime()
    const queue = createAnnouncementQueue({ isMuted: () => usePreferences.getState().muted, chime: audio.play })
    chime.current = audio
    announcements.current = queue
    return () => {
      queue.clear()
      audio.close()
      announcements.current = null
      chime.current = null
    }
  }, [])

  useEffect(() => {
    if (!endpoint || expired) return
    let refresh: ReturnType<typeof setTimeout> | undefined
    function reconcile() {
      if (refresh) return
      refresh = setTimeout(() => {
        refresh = undefined
        void client.invalidateQueries({ queryKey: ["display", branchId] })
      }, 150)
    }
    const connection = createRealtimeConnection({
      branchId,
      websocketUrl: endpoint,
      issueTicket: (signal) => issueRealtimeTicket(csrf, signal),
      onStatus(status) {
        useConnection.setState({ status })
        if (status === "CONNECTED") reconcile()
      },
      onEvent(event) {
        reconcile()
        if (event.type !== "queue.ticket.called" && event.type !== "queue.ticket.recalled") return
        const counter = event.data.counter_name ?? event.data.counter_code
        if (!counter) return
        announcements.current?.enqueue("Ticket " + [...event.data.ticket_number].join(" ") + ", please proceed to " + counter)
      },
    })
    connection.start()
    return () => {
      connection.stop()
      clearTimeout(refresh)
      announcements.current?.clear()
    }
  }, [branchId, client, csrf, endpoint, expired])

  const state = query.data?.data
  const [featured, ...calls] = state?.active_calls ?? []
  return (
    <main className="flex min-h-svh flex-col gap-8 px-[5vw] py-[4vh]">
      <header className="flex flex-wrap items-start justify-between gap-2">
        <div><h1 className="text-[clamp(1.75rem,4vw,4rem)] font-semibold">{state?.branch.name ?? "Queue Display"}</h1>
        <p role="status">{expired ? <a href="/setup">Display setup required</a> : connected && !query.isError ? "Live" : "Reconnecting · information may be stale"}</p></div>
        {state && <DisplayClock timeZone={state.branch.timezone} />}
      </header>
      <section className="grid flex-1 content-center text-center">
        <h2 className="text-[clamp(1.5rem,3vw,3rem)]">{featured ? "Now calling" : "Waiting for the next call"}</h2>
        {featured && <>
          <p className="my-4 text-[clamp(4rem,12vw,12rem)] leading-none font-bold tabular-nums">{featured.ticket_number}</p>
          <p className="text-[clamp(2rem,5vw,5rem)]">{featured.counter_name ?? featured.counter_code}</p>
          <p className="text-[clamp(1.25rem,2.5vw,2.5rem)]">{featured.service_name}</p>
        </>}
      </section>
      {calls.length > 0 && <ul className="grid grid-cols-[repeat(auto-fit,minmax(12rem,1fr))] gap-3">{calls.map((ticket) => <li key={ticket.id} className="rounded-lg border border-border p-4 text-[clamp(1.5rem,3vw,3rem)]"><strong>{ticket.ticket_number}</strong> · {ticket.counter_name ?? ticket.counter_code}</li>)}</ul>}
      {Boolean(state?.recent_calls.length) && <aside className="text-muted-foreground">
        <h2 className="font-semibold">Recent calls</h2>
        <ul className="flex flex-wrap gap-x-6 gap-y-2">{state?.recent_calls.slice(0, 5).map((item) => <li key={item.id} className="tabular-nums">{item.ticket_number} · {item.counter_name ?? item.counter_code}</li>)}</ul>
      </aside>}
      <footer className="flex flex-wrap items-center justify-between gap-4">
        <p>Please proceed to your assigned counter.</p>
        <div className="flex gap-2">
          <Button variant="outline" aria-pressed={!muted} onClick={async () => {
            setControlError(undefined)
            if (!muted) {
              toggle()
              announcements.current?.clear()
              return
            }
            try {
              await chime.current?.unlock()
              if (usePreferences.getState().muted) toggle()
            } catch {
              setControlError("Sound could not be enabled on this display.")
            }
          }}>{muted ? "Enable sound" : "Mute"}</Button>
          <Button variant="outline" onClick={async () => {
            setControlError(undefined)
            try {
              if (document.fullscreenElement) await document.exitFullscreen()
              else await document.documentElement.requestFullscreen()
            } catch {
              setControlError("Fullscreen is unavailable on this display.")
            }
          }}>Toggle fullscreen</Button>
        </div>
        {controlError && <p role="alert">{controlError}</p>}
      </footer>
    </main>
  )
}
