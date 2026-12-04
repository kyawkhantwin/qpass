"use client"

import { useEffect, useRef, useState } from "react"
import { DisplayClock } from "./display-clock"
import { createAnnouncementQueue, createChime, ticketAnnouncement } from "./announcement-queue"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { create } from "zustand"
import { displayState, issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { ApiError } from "@qms/api-client/core/error"
import { createRealtimeConnection } from "@qms/realtime/client"
import { setRealtimeStatus, useRealtimeStatus } from "@qms/realtime/status"
import { Button } from "@qms/ui/components/button"
import { AudioLines, Maximize, Volume2, VolumeX } from "@qms/ui/components/display-control-icons"

const usePreferences = create<{ muted: boolean; toggle: () => void }>((set) => ({
  muted: true,
  toggle: () => set((state) => ({ muted: !state.muted })),
}))
export function DisplayScreen({
  branchId,
  csrf,
  endpoint,
}: {
  branchId: string
  csrf: string
  endpoint: string
}) {
  const client = useQueryClient()
  const chime = useRef<ReturnType<typeof createChime> | null>(null)
  const announcements = useRef<ReturnType<typeof createAnnouncementQueue> | null>(null)
  const soundCheck = useRef<HTMLAudioElement | null>(null)
  const [controlError, setControlError] = useState<string>()
  const [controlsVisible, setControlsVisible] = useState(true)
  const [latestCall, setLatestCall] = useState<{ number: string; revision: number }>()
  const muted = usePreferences((state) => state.muted)
  const toggle = usePreferences((state) => state.toggle)
  const connectionStatus = useRealtimeStatus((state) => state.status)
  const connected = connectionStatus === "CONNECTED"
  const query = useQuery({
    queryKey: ["display", branchId],
    queryFn: ({ signal }) => displayState(signal),
    refetchInterval: (query) =>
      query.state.error instanceof ApiError && query.state.error.status === 401
        ? false
        : connected
          ? 45_000
          : 10_000,
  })
  const expired = query.error instanceof ApiError && query.error.status === 401

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    function reveal() {
      clearTimeout(timer)
      setControlsVisible(true)
      timer = setTimeout(() => setControlsVisible(false), 6500)
    }
    reveal()
    window.addEventListener("pointermove", reveal)
    window.addEventListener("pointerdown", reveal)
    return () => {
      clearTimeout(timer)
      window.removeEventListener("pointermove", reveal)
      window.removeEventListener("pointerdown", reveal)
    }
  }, [])

  useEffect(() => {
    const audio = createChime()
    const queue = createAnnouncementQueue({
      isMuted: () => usePreferences.getState().muted,
      chime: audio.play,
      onSpeechError: () =>
        setControlError(
          "Voice announcements are unavailable on this browser. Check the device’s speech settings.",
        ),
    })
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
    let highlight: ReturnType<typeof setTimeout> | undefined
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
        setRealtimeStatus(status)
        if (status === "CONNECTED") reconcile()
      },
      onEvent(event) {
        reconcile()
        if (event.type !== "queue.ticket.called" && event.type !== "queue.ticket.recalled") return
        setLatestCall({ number: event.data.ticket_number, revision: Date.now() })
        clearTimeout(highlight)
        highlight = setTimeout(() => setLatestCall((call) => call && { ...call, number: "" }), 6500)
        const counter = event.data.counter_code || event.data.counter_name
        if (!counter) return
        announcements.current?.enqueue(ticketAnnouncement(event.data.ticket_number, counter))
      },
    })
    connection.start()
    return () => {
      connection.stop()
      clearTimeout(refresh)
      clearTimeout(highlight)
      announcements.current?.clear()
    }
  }, [branchId, client, csrf, endpoint, expired])

  const state = expired ? undefined : query.data?.data
  const active = state?.active_calls ?? []
  const called = active.filter((ticket) => ticket.status === "CALLED")
  const serving = active.filter((ticket) => ticket.status === "SERVING")
  const surge = called.length > 12
  const orderedCalls = latestCall?.number
    ? [...called].sort(
        (a, b) =>
          Number(b.ticket_number === latestCall.number) - Number(a.ticket_number === latestCall.number),
      )
    : called
  return (
    <main className="flex min-h-svh flex-col gap-3 px-[clamp(12px,1.65vw,32px)] py-[2vh] landscape:md:h-dvh landscape:md:overflow-hidden">
      <header className="flex shrink-0 items-center justify-between gap-3 border-b border-border pb-2">
        <div className="min-w-0">
          <h1 className="truncate text-[clamp(1.25rem,2vw,2.25rem)] font-semibold">
            {state?.branch.name ?? "Queue Display"}
          </h1>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <span
            role="status"
            aria-label={connected ? "Live updates connected" : "Live updates disconnected"}
            title={connected ? "Live updates connected" : "Live updates disconnected"}
            className={`size-2.5 rounded-full ${connected ? "bg-success" : "bg-destructive"}`}
          />
          <div
            className={`flex flex-wrap gap-2 transition-opacity duration-200 motion-reduce:transition-none ${controlsVisible ? "opacity-100" : "pointer-events-none opacity-0 focus-within:pointer-events-auto focus-within:opacity-100"}`}
          >
            <Button
              variant="ghost"
              size="icon"
              className="size-11"
              aria-label={muted ? "Enable sound" : "Mute sound"}
              title={muted ? "Enable sound" : "Mute sound"}
              aria-pressed={!muted}
              onClick={async () => {
                setControlError(undefined)
                if (!muted) {
                  toggle()
                  announcements.current?.clear()
                  return
                }
                try {
                  const unlock = chime.current?.unlock()
                  if (usePreferences.getState().muted) toggle()
                  announcements.current?.enqueue("Sound is on.")
                  await unlock
                } catch {
                  setControlError("Sound could not be enabled on this display.")
                }
              }}
            >
              {muted ? <VolumeX aria-hidden="true" /> : <Volume2 aria-hidden="true" />}
            </Button>
            {!muted && (
              <Button
                variant="ghost"
                size="icon"
                className="size-11"
                aria-label="Test sound"
                title="Test sound"
                onClick={async () => {
                  setControlError(undefined)
                  const audio = (soundCheck.current ??= new Audio("/sound-check.wav"))
                  audio.currentTime = 0
                  try {
                    await audio.play()
                  } catch {
                    setControlError("Audio playback was blocked. Unmute this browser tab and check the TV output.")
                  }
                }}
              >
                <AudioLines aria-hidden="true" />
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon"
              className="size-11"
              aria-label="Toggle fullscreen"
              title="Toggle fullscreen"
              onClick={async () => {
                setControlError(undefined)
                try {
                  if (document.fullscreenElement) await document.exitFullscreen()
                  else await document.documentElement.requestFullscreen()
                } catch {
                  setControlError("Fullscreen is unavailable on this display.")
                }
              }}
            >
              <Maximize aria-hidden="true" />
            </Button>
          </div>
          {state && <DisplayClock timeZone={state.branch.timezone} />}
        </div>
      </header>
      {query.isError && !expired && (
        <div
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-muted p-4"
          role="alert"
        >
          <p>
            {state
              ? "Live queue data is temporarily unavailable. The display is showing the most recent update."
              : "Queue data could not be loaded. Check the network connection and try again."}
          </p>
          {!state && (
            <Button variant="outline" onClick={() => void query.refetch()}>
              Try again
            </Button>
          )}
        </div>
      )}
      {state ? (
        <div
          className={`grid min-h-0 flex-1 gap-3 ${surge ? "landscape:md:grid-cols-[minmax(0,76fr)_minmax(0,24fr)]" : "landscape:md:grid-cols-[minmax(0,68fr)_minmax(0,32fr)]"}`}
        >
          <div
            className={`grid min-w-0 gap-3 ${surge ? "landscape:md:grid-rows-[minmax(0,67fr)_minmax(0,33fr)]" : "landscape:md:grid-rows-[minmax(0,55fr)_minmax(0,45fr)]"}`}
          >
            <ActiveStage
              key={latestCall?.revision ?? 0}
              title="Now calling"
              tickets={orderedCalls}
              calling
              highlighted={latestCall?.number}
            />
            <ActiveStage title="Now serving" tickets={serving} compact={surge} />
          </div>
          <WaitingRail tickets={state.waiting_tickets} total={state.total_waiting} surge={surge} />
        </div>
      ) : (
        <section className="grid flex-1 place-content-center text-center">
          <h2 className="text-3xl font-semibold">
            {expired
              ? "Display setup required"
              : query.isError
                ? "Queue data unavailable"
                : "Loading queue display…"}
          </h2>
          {expired && (
            <a className="mt-3 underline" href="/setup">
              Open display setup
            </a>
          )}
        </section>
      )}
      <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3">
        <p>
          {called.length > 0
            ? "Please proceed to your assigned counter."
            : state && state.total_waiting === 0 && serving.length === 0
              ? `Welcome to ${state.branch.name}. Please take a ticket at the kiosk.`
              : "Please keep your ticket ready."}
        </p>
        {controlError && <p role="alert">{controlError}</p>}
      </footer>
    </main>
  )
}

type DisplayState = Awaited<ReturnType<typeof displayState>>["data"]
type ActiveTicket = DisplayState["active_calls"][number]
type WaitingTicket = DisplayState["waiting_tickets"][number]

function ActiveStage({
  title,
  tickets,
  calling = false,
  compact = false,
  highlighted,
}: {
  title: string
  tickets: ActiveTicket[]
  calling?: boolean
  compact?: boolean
  highlighted?: string
}) {
  const [page, setPage] = useState(0)
  const pageSize = calling ? 12 : compact ? 8 : 12
  const pages = Math.max(1, Math.ceil(tickets.length / pageSize))
  const currentPage = page % pages
  useEffect(() => {
    if (pages <= 1) return
    const timer = setTimeout(
      () => setPage((value) => (value + 1) % pages),
      calling ? (highlighted ? 6500 : 5500) : 7000,
    )
    return () => clearTimeout(timer)
  }, [calling, highlighted, page, pages])
  return (
    <section className="min-w-0 rounded-xl border border-border bg-card p-3">
      <h2 className="flex items-center gap-3 text-[clamp(1.25rem,2vw,3rem)] font-semibold">
        {title}
        <span
          className={
            calling
              ? "rounded-md bg-warning/15 px-2 text-warning"
              : "rounded-md bg-success/15 px-2 text-success"
          }
        >
          {tickets.length}
        </span>
        {pages > 1 && (
          <span className="ml-auto text-sm font-normal text-muted-foreground">
            Page {currentPage + 1} / {pages}
          </span>
        )}
      </h2>
      {tickets.length ? (
        <ul
          key={currentPage}
          className={`qpass-page mt-2 grid gap-2 sm:grid-cols-2 ${compact ? "landscape:md:grid-cols-4" : "landscape:md:grid-cols-3"}`}
        >
          {tickets.slice(currentPage * pageSize, (currentPage + 1) * pageSize).map((ticket) => (
            <li
              key={ticket.id}
              className={
                ticket.ticket_number === highlighted
                  ? "flex min-w-0 items-center justify-between gap-2 rounded-xl border border-primary bg-primary/20 px-2 py-1"
                  : calling
                    ? "flex min-w-0 items-center justify-between gap-2 rounded-xl border border-primary/30 bg-primary/10 px-2 py-1"
                    : "flex min-w-0 items-center justify-between gap-2 rounded-xl border border-border bg-background px-2 py-1"
              }
            >
              <strong
                className={
                  calling
                    ? "text-[clamp(1.5rem,2.2vw,4rem)] leading-tight tabular-nums"
                    : "text-[clamp(1.375rem,1.75vw,3.5rem)] leading-tight tabular-nums"
                }
              >
                {ticket.ticket_number}
              </strong>
              <span
                className="truncate rounded bg-muted px-1.5 text-[clamp(1rem,1.35vw,2.5rem)] font-semibold tabular-nums"
                title={ticket.counter_name ?? ticket.counter_code}
              >
                {ticket.counter_code || ticket.counter_name}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="mt-2 text-muted-foreground">
          {calling ? "No tickets being called" : "No tickets in service"}
        </p>
      )}
    </section>
  )
}

function WaitingRail({ tickets, total, surge }: { tickets: WaitingTicket[]; total: number; surge: boolean }) {
  const large = total > 48 || surge
  const compact = total > 24 || surge
  const visible = large ? tickets.slice(0, surge ? 12 : 24) : tickets
  const ranges = new Map<string, string[]>()
  if (large) {
    for (const { ticket_number } of tickets.slice(visible.length)) {
      const prefix = ticket_number.replace(/\d+$/, "")
      const numbers = ranges.get(prefix) ?? []
      numbers.push(ticket_number)
      ranges.set(prefix, numbers)
    }
  }
  const spans = [...ranges.values()].slice(0, 3).map((numbers) => {
    const sorted = [...numbers].sort((a, b) => a.localeCompare(b, "en", { numeric: true }))
    return sorted.length === 1 ? sorted[0] : sorted[0] + "–" + sorted.at(-1)
  })
  return (
    <section className="flex min-w-0 flex-col rounded-xl border border-border bg-card p-3">
      <h2 className="flex items-center justify-between gap-2 text-[clamp(1.25rem,2vw,3rem)] font-semibold">
        Waiting queue <span className="rounded-md bg-muted px-2 tabular-nums">{total}</span>
      </h2>
      {large && <p className="mt-2 font-medium text-muted-foreground">Up next</p>}
      {visible.length > 0 && (
        <ul className={compact ? "mt-2 grid grid-cols-4 gap-1" : "mt-2 grid grid-cols-3 gap-1.5"}>
          {visible.map((ticket) => (
            <li
              key={ticket.ticket_number}
              className={
                compact
                  ? "rounded bg-muted px-0.5 py-0.5 text-center text-[clamp(20px,1.25vw,48px)] leading-tight font-semibold tabular-nums"
                  : "rounded bg-muted px-1 py-1 text-center text-[clamp(20px,1.55vw,60px)] leading-tight font-semibold tabular-nums"
              }
            >
              {ticket.ticket_number}
            </li>
          ))}
        </ul>
      )}
      {total === 0 && <p className="mt-2 text-muted-foreground">No tickets waiting</p>}
      {total > visible.length && (
        <div className="mt-auto pt-3">
          <p className="border-t border-border pt-2 font-semibold">+{total - visible.length} more waiting</p>
          {spans.length > 0 && (
            <p className="text-sm text-muted-foreground">
              Number span{ranges.size > 1 ? "s" : ""}: {spans.join(" · ")}
              {ranges.size > spans.length ? " · …" : ""}
            </p>
          )}
        </div>
      )}
    </section>
  )
}
