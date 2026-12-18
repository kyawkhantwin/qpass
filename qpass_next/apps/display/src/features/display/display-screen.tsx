"use client"

import { version } from "../../../package.json"

import { useEffect, useRef, useState, type CSSProperties } from "react"
import { flushSync } from "react-dom"
import { mergeTicketEvent, projectTickets, type TicketEvent } from "./live-tickets"
import { createSnapshotRefresh } from "./snapshot-refresh"
import { QueueCarousel } from "./queue-carousel"
import { DisplaySettings, useDisplayOptions, type DisplayOptions } from "./display-settings"
import { displayMessages } from "./display-messages"
import { DisplayClock } from "./display-clock"
import { createAnnouncementQueue, createChime, ticketAnnouncement } from "./announcement-queue"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { create } from "zustand"
import { displayState, issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { ApiError } from "@qms/api-client/core/error"
import { createRealtimeConnection } from "@qms/realtime/client"
import { setRealtimeStatus, useRealtimeStatus } from "@qms/realtime/status"
import { Button } from "@qms/ui/components/button"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"
import { AudioLines, Maximize, Monitor, MonitorOff, Volume2, VolumeX } from "@qms/ui/components/display-control-icons"

const usePreferences = create<{ muted: boolean; toggle: () => void }>((set) => ({
  muted: true,
  toggle: () => set((state) => ({ muted: !state.muted })),
}))
export function DisplayScreen({
  branchId,
  csrf,
  endpoint,
  view,
}: {
  branchId: string
  csrf: string
  endpoint: string
  view: "queue" | "service"
}) {
  const [displayOptions, saveDisplayOptions] = useDisplayOptions(branchId, view)
  const client = useQueryClient()
  const chime = useRef<ReturnType<typeof createChime> | null>(null)
  const announcements = useRef<ReturnType<typeof createAnnouncementQueue> | null>(null)
  const soundCheck = useRef<HTMLAudioElement | null>(null)
  const [controlError, setControlError] = useState<string>()
  const [controlsVisible, setControlsVisible] = useState(true)
  const [events, setEvents] = useState<TicketEvent[]>([])
  const [latestCall, setLatestCall] = useState<{ id: string; eventId: string; revision?: number }>()
  const [announcing, setAnnouncing] = useState<{ id: string; number: string; counter: string }>()
  const muted = usePreferences((state) => state.muted)
  const toggle = usePreferences((state) => state.toggle)
  const connectionStatus = useRealtimeStatus((state) => state.status)
  const connected = connectionStatus === "CONNECTED"
  const queryKey = ["display", branchId]
  const query = useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      const startedAt = performance.now()
      try {
        const snapshot = await displayState(signal)
        console.debug("display.snapshot.received", { branchId, revision: snapshot.data.branch_revision, durationMs: performance.now() - startedAt })
        const current = client.getQueryData<Awaited<ReturnType<typeof displayState>>>(queryKey)
        return current && (current.data.branch_revision ?? 0) > (snapshot.data.branch_revision ?? 0) ? current : snapshot
      } catch (error) {
        console.warn("display.snapshot.failed", { branchId, durationMs: performance.now() - startedAt, status: error instanceof ApiError ? error.status : undefined })
        throw error
      }
    },
    refetchInterval: (query) =>
      query.state.error instanceof ApiError && query.state.error.status === 401
        ? false
        : connected
          ? 45_000
          : 10_000,
  })
  const expired = query.error instanceof ApiError && query.error.status === 401

  useEffect(() => {
    if (!displayOptions.neverSleep || expired || !navigator.wakeLock) return

    let lock: WakeLockSentinel | undefined
    let requesting = false
    let disposed = false

    async function keepAwake() {
      if (document.visibilityState !== "visible" || requesting || (lock && !lock.released)) return
      requesting = true
      try {
        const acquired = await navigator.wakeLock.request("screen")
        if (disposed) await acquired.release()
        else lock = acquired
      } catch {
        // The browser can deny a wake lock based on device power settings.
      } finally {
        requesting = false
      }
    }

    void keepAwake()
    document.addEventListener("visibilitychange", keepAwake)
    return () => {
      disposed = true
      document.removeEventListener("visibilitychange", keepAwake)
      if (lock && !lock.released) void lock.release().catch(() => undefined)
    }
  }, [displayOptions.neverSleep, expired])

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
    const queryKey = ["display", branchId]
    const lastEventByTicket = new Map<string, number>()
    const refresh = createSnapshotRefresh(() => {
      // A boot, polling, or focus request may already have begun before the event.
      if (client.isFetching({ queryKey })) refresh.request()
      return client.invalidateQueries({ queryKey }, { cancelRefetch: false })
    })
    const connection = createRealtimeConnection({
      branchId,
      websocketUrl: endpoint,
      issueTicket: (signal) => issueRealtimeTicket(csrf, signal),
      onStatus(status) {
        console.debug("display.realtime.status", { branchId, status })
        setRealtimeStatus(status)
        if (status === "CONNECTED") refresh.request()
        else announcements.current?.clear()
      },
      onEvent(event) {
        const snapshot = client.getQueryData<Awaited<ReturnType<typeof displayState>>>(queryKey)?.data
        const snapshotRevision = snapshot?.branch_revision ?? 0
        const revision = event.branch_revision
        const { ticket_id: id, ticket_number: number, business_date: date } = event.data
        const details = { branchId, eventId: event.event_id, ticketId: id, counterId: event.data.counter_id, revision, occurredAt: event.occurred_at }
        console.debug("display.event.received", details)
        refresh.request()
        if (date && snapshot && date < snapshot.business_date) return

        if (revision !== undefined) {
          setEvents((previous) => mergeTicketEvent(previous, { ...event, branch_revision: revision }, snapshotRevision))
          const previous = lastEventByTicket.get(id) ?? 0
          if (revision <= previous) {
            console.debug("display.event.stale", details)
            return
          }
          lastEventByTicket.delete(id)
          lastEventByTicket.set(id, revision)
          if (lastEventByTicket.size > 512) {
            const oldest = lastEventByTicket.keys().next()
            if (!oldest.done) lastEventByTicket.delete(oldest.value)
          }
        }
        if (event.type !== "queue.ticket.called" && event.type !== "queue.ticket.recalled") return

        // Keep call ordering independent of the snapshot: a snapshot can include a
        // call before its notification arrives, and the notification still owns audio.
        if (revision !== undefined && revision <= snapshotRevision &&
            !snapshot?.active_calls.some((ticket) => ticket.id === id && ticket.status === "CALLED")) {
          console.debug("display.call.superseded", details)
          return
        }
        if (view === "service") {
          setLatestCall((previous) => previous && revision !== undefined && (previous.revision ?? 0) > revision
            ? previous : { id, eventId: event.event_id, revision })
        }
        const counter = event.data.counter_code || event.data.counter_name
        if (!counter) return
        announcements.current?.enqueue(ticketAnnouncement(number, counter), {
          beforeSpeak() {
            // The announcement tile must commit before the browser starts speech.
            if (view === "service") flushSync(() => setAnnouncing({ id, number, counter }))
            console.debug("display.audio.started", details)
          },
          afterSpeak() {
            setAnnouncing(undefined)
            console.debug("display.audio.finished", details)
          },
        })
      },
    })
    connection.start()
    return () => {
      refresh.dispose()
      connection.stop()
      announcements.current?.clear()
    }
  }, [branchId, client, csrf, endpoint, expired, view])

  const state = expired ? undefined : query.data?.data
  const liveEvents = expired ? [] : events.filter((event) => event.branch_id === branchId)
  const { active, recent, waiting, totalWaiting, gap } = projectTickets(state, liveEvents)
  const snapshotRevision = state?.branch_revision
  useEffect(() => {
    if (snapshotRevision === undefined) return
    setEvents((previous) => {
      const remaining = previous.filter((event) => event.branch_id === branchId && event.branch_revision > snapshotRevision)
      return remaining.length === previous.length ? previous : remaining
    })
  }, [branchId, snapshotRevision])
  useEffect(() => {
    if (gap) console.warn("display.event.revision_gap", { branchId, snapshotRevision })
  }, [branchId, gap, snapshotRevision])

  const called = active.filter((ticket) => ticket.status === "CALLED")
  const serving = active.filter((ticket) => ticket.status === "SERVING").sort((a, b) =>
    Date.parse(b.started_at ?? "") - Date.parse(a.started_at ?? ""),
  )
  const orderedCalls = latestCall
    ? [...called].sort((a, b) => Number(b.id === latestCall.id) - Number(a.id === latestCall.id))
    : called
  const ready = Boolean(state || liveEvents.length)
  return (
    <main
      data-view={view}
      style={{
        "--qpass-ticket-scale": displayOptions.fontPercent / 100,
        "--qpass-counter-scale": displayOptions.counterFontPercent / 100,
      } as CSSProperties}
      className="qpass-tv-screen flex min-h-svh flex-col gap-3 px-4 py-4 landscape:md:h-dvh landscape:md:overflow-y-auto landscape:md:px-[clamp(24px,2vw,32px)] landscape:md:py-6"
    >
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
            <Button variant="outline" onClick={() => void query.refetch({ cancelRefetch: false })}>
              Try again
            </Button>
          )}
        </div>
      )}
      {view === "service" && announcing && !expired && (
        <section aria-label="Now announcing" className="flex shrink-0 flex-wrap items-center gap-x-4 rounded-lg border border-primary bg-primary px-4 py-2 text-primary-foreground">
          <h2 className="font-semibold">Now announcing</h2>
          <strong className="qpass-ticket-calling tabular-nums">{announcing.number}</strong>
          <span className="qpass-counter">{/^counter\b/i.test(announcing.counter) ? announcing.counter : "Counter " + announcing.counter}</span>
        </section>
      )}
      {ready ? view === "queue" ? (
        <WaitingRail tickets={waiting} total={totalWaiting} columns={displayOptions.columns} limit={displayOptions.waitingLimit} />
      ) : (
        <div className="qpass-tv-active grid min-h-0 min-w-0 flex-1 gap-3 landscape:md:grid-rows-[repeat(2,minmax(8rem,1fr))]">
          <ActiveStage
            tickets={orderedCalls}
            options={displayOptions}
            calling
            highlighted={announcing?.id}
            pageKey={orderedCalls[0]?.id === latestCall?.id ? latestCall?.eventId : orderedCalls[0]?.id}
          />
          <ActiveStage tickets={serving} options={displayOptions} pageKey={serving[0]?.id} />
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
            <a className="mt-3 underline" href={view === "queue" ? "/setup?view=queue" : "/setup"}>
              Open display setup
            </a>
          )}
        </section>
      )}
      {view === "service" && recent.length > 0 && (
        <section aria-label="Recent calls" className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 border-t border-border pt-2">
          <h2 className="font-semibold">Recent calls</h2>
          {recent.map((ticket) => (
            <span key={ticket.id} className="flex items-center gap-2 tabular-nums">
              <strong>{ticket.ticket_number}</strong>
              <span>{ticket.status === "COMPLETED" ? "Completed" : "Skipped"}</span>
            </span>
          ))}
        </section>
      )}
      <footer className="flex shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-border pt-1 text-xs text-muted-foreground">
        <p>{displayMessages.en.instruction}</p>
        <p lang="my" className="leading-relaxed">
          {displayMessages.my.instruction}
        </p>
        <div className="ml-auto flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
          <div
            className={`flex flex-wrap items-center gap-0.5 transition-opacity [&_button]:size-7 [&_button]:min-h-0 [&_button_svg]:size-3.5 duration-200 motion-reduce:transition-none ${controlsVisible ? "opacity-100" : "pointer-events-none opacity-0 focus-within:pointer-events-auto focus-within:opacity-100"}`}
          >
            <Button asChild variant="ghost" size="sm" className="h-7 min-h-0 px-2">
              <a href={view === "queue" ? "/" : "/queue"}>
                {view === "queue" ? "Calling and serving" : "Waiting queue"}
              </a>
            </Button>
            <Button
              variant="ghost"
              size="icon"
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
            <Button
              variant="ghost"
              size="icon"
              disabled={muted}
              aria-label="Test sound"
              title={muted ? "Enable sound to run a test" : "Test sound"}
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
            <Button
              variant="ghost"
              size="icon"
              aria-label="Never sleep"
              aria-pressed={displayOptions.neverSleep}
              title={displayOptions.neverSleep ? "Never sleep is on" : "Never sleep is off"}
              onClick={() => {
                const neverSleep = !displayOptions.neverSleep
                saveDisplayOptions({ ...displayOptions, neverSleep })
                setControlError(neverSleep && !navigator.wakeLock
                  ? "This browser cannot keep the screen awake on this connection."
                  : undefined)
              }}
            >
              {displayOptions.neverSleep ? <Monitor aria-hidden="true" /> : <MonitorOff aria-hidden="true" />}
            </Button>
            <Button
              variant="ghost"
              size="icon"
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
            <ThemeToggle />
          </div>
          <DisplaySettings options={displayOptions} save={saveDisplayOptions} view={view} />
          <div className="ml-auto flex shrink-0 items-center gap-1.5">
            <span
              role="status"
              aria-label={connected ? "Live updates connected" : "Live updates disconnected"}
              title={connected ? "Live updates connected" : "Live updates disconnected"}
              className={`size-2 shrink-0 rounded-full ${connected ? "bg-success" : "bg-destructive"}`}
            />
            {state && <DisplayClock timeZone={state.branch.timezone} />}
          </div>
          <span className="inline-flex shrink-0 items-center gap-2 whitespace-nowrap tabular-nums">
            <span aria-hidden="true" className="text-border">|</span>
            v{version}
          </span>
        </div>
        {controlError && <p role="alert" className="w-full">{controlError}</p>}
      </footer>
    </main>
  )
}

type DisplayState = Awaited<ReturnType<typeof displayState>>["data"]
type ActiveTicket = ReturnType<typeof projectTickets>["active"][number]
type WaitingTicket = DisplayState["waiting_tickets"][number]

function HeaderMarquee({ english, myanmar }: { english: string; myanmar: string }) {
  return (
    <span className="min-w-0 flex-1 overflow-hidden">
      <span className="qpass-marquee-track">
        <span className="qpass-marquee-copy">
          <span lang="my">{myanmar}</span>
          <span lang="en">{english}</span>
        </span>
        <span className="qpass-marquee-copy qpass-marquee-repeat" aria-hidden="true">
          <span lang="my">{myanmar}</span>
          <span lang="en">{english}</span>
        </span>
      </span>
    </span>
  )
}

function ActiveStage({
  tickets,
  options,
  calling = false,
  highlighted,
  pageKey,
}: {
  tickets: ActiveTicket[]
  options: DisplayOptions
  calling?: boolean
  highlighted?: string
  pageKey?: string
}) {
  const hasTickets = tickets.length > 0
  const spotlight = calling && tickets.length === 1
  const renderTicket = (ticket: ActiveTicket) => (
    <li
      key={ticket.id}
      className={
        ticket.id === highlighted
          ? "flex min-w-0 flex-wrap items-center justify-between gap-x-2 rounded-lg border border-primary bg-primary text-primary-foreground ring-2 ring-inset ring-primary-foreground/50 px-2 py-1"
          : calling
            ? "flex min-w-0 flex-wrap items-center justify-between gap-x-2 rounded-lg border border-primary bg-primary text-primary-foreground px-2 py-1"
            : "flex min-w-0 flex-wrap items-center justify-between gap-x-2 rounded-lg border-b border-border px-2 py-1"
      }
    >
      <strong
        className={
          spotlight
            ? "pl-3 qpass-ticket-spotlight leading-none tracking-tight tabular-nums max-w-full [overflow-wrap:anywhere]"
            : calling
            ? "qpass-ticket-calling leading-tight tabular-nums max-w-full [overflow-wrap:anywhere]"
            : "qpass-ticket-serving leading-tight tabular-nums max-w-full [overflow-wrap:anywhere]"
        }
      >
        {ticket.ticket_number}
      </strong>
      <span
        className={`min-w-0 max-w-full rounded-md px-2 text-center font-semibold leading-tight tabular-nums ${calling ? "bg-primary-foreground/15" : "bg-muted"} ${spotlight ? "qpass-counter-spotlight" : "qpass-counter"}`}
        title={ticket.counter_name ?? ticket.counter_code}
      >
        <span className="qpass-counter-label block font-medium">Counter</span>
        <span className="block [overflow-wrap:anywhere]">{ticket.counter_code || ticket.counter_name || "—"}</span>
      </span>
    </li>
  )
  return (
    <section data-stage={calling ? "calling" : "serving"} className="qpass-tv-stage flex min-h-0 min-w-0 flex-col overflow-x-clip rounded-xl border border-border bg-card p-3">
      <h2
        className={`flex min-w-0 items-center gap-3 rounded-md px-3 text-[clamp(1.25rem,1.7vw,2.75rem)] font-semibold tracking-tight ${calling ? "bg-warning/10 text-warning" : "bg-success/10 text-success"}`}
      >
        <HeaderMarquee
          myanmar={displayMessages.my[calling ? "calling" : "serving"]}
          english={displayMessages.en[calling ? "calling" : "serving"]}
        />
        <span
          className={
            calling
              ? "rounded-md bg-warning/15 px-2 text-warning"
              : "rounded-md bg-success/15 px-2 text-success"
          }
        >
          {tickets.length}
        </span>
      </h2>
      {tickets.length === 1 ? (
        <ul className="mt-2 grid min-h-0 flex-1 grid-cols-1 overflow-y-auto">{tickets.map(renderTicket)}</ul>
      ) : hasTickets ? (
        <QueueCarousel key={pageKey}
          items={tickets} itemKey={(ticket) => ticket.id} renderItem={renderTicket}
          interval={(calling ? options.callingSeconds : options.servingSeconds) * 1000}
          maxColumns={options.columns}
          heightScale={options.cardHeightPercent / 100} />
      ) : (
        <p className="mt-3 flex flex-wrap gap-x-3 gap-y-1 rounded-lg bg-muted/40 px-3 py-2 text-muted-foreground">
          <span lang="my">{displayMessages.my[calling ? "noCalling" : "noServing"]}</span>
          <span>{displayMessages.en[calling ? "noCalling" : "noServing"]}</span>
        </p>
      )}
    </section>
  )
}

function WaitingRail({ tickets, total, columns, limit }: { tickets: WaitingTicket[]; total: number; columns: number; limit: number }) {
  const visible = tickets.slice(0, limit)
  const longestTicket = Math.max(1, ...visible.map((ticket) => ticket.ticket_number.length))
  const ranges = new Map<string, string[]>()
  for (const { ticket_number } of tickets.slice(visible.length)) {
    const prefix = ticket_number.replace(/\d+$/, "")
    const numbers = ranges.get(prefix) ?? []
    numbers.push(ticket_number)
    ranges.set(prefix, numbers)
  }
  const spans = [...ranges.values()].slice(0, 3).map((numbers) => {
    const sorted = [...numbers].sort((a, b) => a.localeCompare(b, "en", { numeric: true }))
    return sorted.length === 1 ? sorted[0] : sorted[0] + "–" + sorted[sorted.length - 1]
  })
  return (
    <section className="qpass-tv-waiting flex min-h-0 min-w-0 flex-1 flex-col rounded-xl border border-border bg-card p-3">
      <h1 className="flex min-w-0 shrink-0 items-center gap-3 rounded-md bg-primary/10 px-3 text-[clamp(1.25rem,1.7vw,2.75rem)] font-semibold tracking-tight text-primary">
        <HeaderMarquee myanmar={displayMessages.my.upNext} english={displayMessages.en.upNext} />
        <span className="shrink-0 rounded-md bg-primary/15 px-2 tabular-nums">{total}</span>
      </h1>
      {visible.length > 0 && (
        <div className="min-h-0 overflow-y-auto">
          <ul className="qpass-waiting-grid mt-2 grid gap-x-3 gap-y-1 font-semibold tabular-nums" style={{ "--queue-columns": columns, "--qpass-ticket-length": longestTicket } as CSSProperties}>
            {visible.map((ticket) => (
              <li key={ticket.id ?? ticket.ticket_number} className="qpass-ticket-waiting border-b border-border px-1 py-1 text-center leading-tight [overflow-wrap:anywhere]">
                {ticket.ticket_number}
              </li>
            ))}
          </ul>
        </div>
      )}
      {total === 0 && (
        <p className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-muted-foreground">
          <span lang="my">{displayMessages.my.noWaiting}</span>
          <span>{displayMessages.en.noWaiting}</span>
        </p>
      )}
      {total > visible.length && (
        <div className="mt-auto shrink-0 pt-3">
          <p className="flex flex-wrap gap-x-3 border-t border-border pt-2 font-semibold">
            <span>{displayMessages.en.moreWaiting(total - visible.length)}</span>
            <span lang="my">{displayMessages.my.moreWaiting(total - visible.length)}</span>
          </p>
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
