"use client"

import { ServiceTimer } from "./service-timer"
import { useEffect, useRef, useState } from "react"
import { useForm } from "react-hook-form"
import { createRealtimeConnection } from "@qms/realtime/client"
import { issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@qms/ui/components/sheet"
import { Input } from "@qms/ui/components/input"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { counterApi } from "@qms/api-client/endpoints/counter"
import { ApiError } from "@qms/api-client/core/error"
import { Button } from "@qms/ui/components/button"
import { SignOutButton } from "@qms/ui/components/sign-out-button"

type Command = "open" | "close" | "pause" | "resume" | "next" | "recall" | "start" | "complete" | "skip"
const labels: Record<Command, string> = {
  open: "Open counter", close: "Close counter", pause: "Pause", resume: "Resume",
  next: "Call next", recall: "Recall", start: "Start service", complete: "Complete service", skip: "Skip ticket",
}

export function CounterWorkspace({ scope, csrf }: { scope: string; csrf: string }) {
  const client = useQueryClient()
  const lock = useRef(false)
  const [transferOpen, setTransferOpen] = useState(false)
  const [online, setOnline] = useState(true)
  const transferForm = useForm({ defaultValues: { service: "", reason: "" } })
  const key = ["counter", scope]
  const counter = useQuery({ queryKey: [...key, "assignment"], queryFn: ({ signal }) => counterApi.counter(signal), refetchInterval: 10_000 })
  const ticket = useQuery({ queryKey: [...key, "current"], queryFn: ({ signal }) => counterApi.current(signal), enabled: counter.isSuccess, refetchInterval: 10_000 })
  const queue = useQuery({ queryKey: [...key, "queue"], queryFn: ({ signal }) => counterApi.queue(signal), enabled: counter.isSuccess, refetchInterval: 10_000 })
  const current = ticket.data?.data.ticket
  const assignment = counter.data?.data
  const error = counter.error ?? ticket.error ?? queue.error
  const commands: Command[] = current?.status === "CALLED" ? ["start", "recall", "skip"] :
    current?.status === "SERVING" ? ["complete"] :
    assignment?.status === "CLOSED" ? ["open"] :
    assignment?.status === "PAUSED" ? ["resume", "close"] :
    assignment?.status === "OPEN" ? ["next", "pause", "close"] : []
  const canExecute = online && assignment?.is_active === true && counter.isSuccess && ticket.isSuccess && queue.isSuccess && !ticket.isFetching
  const expired = error instanceof ApiError && error.status === 401
  const branchId = assignment?.branch_id
  const endpoint = process.env.NEXT_PUBLIC_WS_URL

  useEffect(() => {
    let active = true
    const markOffline = () => setOnline(false)
    const reconcileOnline = () => {
      void client.invalidateQueries({ queryKey: ["counter", scope] }).then(() => {
        if (active && navigator.onLine) setOnline(true)
      })
    }
    if (!navigator.onLine) markOffline()
    window.addEventListener("offline", markOffline)
    window.addEventListener("online", reconcileOnline)
    return () => {
      active = false
      window.removeEventListener("offline", markOffline)
      window.removeEventListener("online", reconcileOnline)
    }
  }, [client, scope])

  useEffect(() => {
    if (!endpoint || !branchId || expired) return
    let timer: ReturnType<typeof setTimeout> | undefined
    function reconcile() {
      if (timer) return
      timer = setTimeout(() => {
        timer = undefined
        void client.invalidateQueries({ queryKey: ["counter", scope] })
      }, 200)
    }
    const connection = createRealtimeConnection({
      branchId, websocketUrl: endpoint,
      issueTicket: (signal) => issueRealtimeTicket(csrf, signal),
      onStatus: (status) => { if (status === "CONNECTED") reconcile() },
      onEvent: reconcile,
    })
    connection.start()
    return () => {
      clearTimeout(timer)
      connection.stop()
    }
  }, [branchId, client, csrf, endpoint, expired, scope])

  const transfer = useMutation({
    mutationFn: ({ id, service, reason }: { id: string; service: string; reason: string }) => counterApi.transfer(id, service, reason, csrf),
    onSuccess: () => {
      setTransferOpen(false)
      transferForm.reset()
    },
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })

  const mutation = useMutation({
    mutationFn: async (action: Command) => {
      if (action === "next") {
        const result = await counterApi.callNext(csrf)
        return result.data.result === "QUEUE_EMPTY" ? "No customers are waiting." : "Ticket called."
      }
      if (action === "open" || action === "close" || action === "pause" || action === "resume") {
        await counterApi.command(action, csrf)
      } else if (current) {
        await counterApi.ticketAction(current.id, action, csrf)
      } else {
        throw new Error("The active ticket changed.")
      }
      return "Action confirmed."
    },
    onSettled: async () => {
      try {
        await client.invalidateQueries({ queryKey: key })
      } finally {
        lock.current = false
      }
    },
  })

  return (
    <main className="mx-auto max-w-6xl space-y-8 px-6 py-10">
      <header className="flex items-start justify-between gap-4">
        <div><h1 className="text-3xl font-semibold">{assignment?.name ?? "Counter workspace"}</h1><p className="text-muted-foreground">{assignment?.status}</p></div>
        <SignOutButton csrf={csrf} />
      </header>
      {!online && <p role="alert">Connection lost. Queue actions will resume after synchronization.</p>}
      {error && <p role="alert">{error instanceof ApiError && error.status === 401 ? <a href="/login">Your session expired. Sign in again.</a> : "Queue data is unavailable. Any displayed ticket may be stale."}</p>}
      {counter.isPending && <p role="status">Loading counter assignment…</p>}
      <div className="grid gap-6 md:grid-cols-[2fr_1fr]">
        <section className="space-y-5 rounded-xl border border-border p-6" aria-label="Current ticket">
          <h2 className="text-lg font-medium">Current ticket</h2>
          <p className="text-6xl font-bold tabular-nums">{current?.ticket_number ?? "—"}</p>
          <p>{current ? [current.service_name, current.status].filter(Boolean).join(" · ") : "No active ticket"}</p>
          {current?.status === "SERVING" && current.started_at && <ServiceTimer startedAt={current.started_at} />}
          <div className="flex flex-wrap gap-2">{commands.map((action) => (
            <Button key={action} disabled={!canExecute || mutation.isPending || transfer.isPending || transferOpen} onClick={() => {
              if (lock.current || !canExecute || !commands.includes(action)) return
              lock.current = true
              mutation.mutate(action)
            }}>{labels[action]}</Button>
          ))}</div>
          {current && (current.status === "CALLED" || current.status === "SERVING") && <Button variant="outline" disabled={!canExecute || mutation.isPending || transfer.isPending} onClick={() => setTransferOpen(true)}>Transfer ticket</Button>}
          {transfer.isSuccess && <p role="status">Transfer confirmed.</p>}
          {mutation.isPending && <p role="status">Confirming with the queue service…</p>}
          {mutation.isError && <p role="alert">{mutation.error.message}</p>}
          {mutation.isSuccess && <p role="status">{mutation.data}</p>}
        </section>
        <section className="space-y-4 rounded-xl border border-border p-6">
          <h2 className="text-lg font-medium">Waiting queue <span className="tabular-nums">{queue.data?.pagination.total}</span></h2>
          {queue.isLoading ? <p role="status">Loading queue…</p> : <ul className="divide-y divide-border">{queue.data?.data.map((item) => <li key={item.id} className="flex justify-between gap-2 py-2"><strong>{item.ticket_number}</strong><span>{item.service_name}</span></li>)}</ul>}
          {queue.isSuccess && !queue.data.data.length && <p>No customers are waiting.</p>}
        </section>
      </div>
      <Sheet open={transferOpen && Boolean(current)} onOpenChange={(open) => {
        if (!transfer.isPending) setTransferOpen(open)
      }}>
        <SheetContent>
          <SheetTitle className="text-xl font-semibold">Transfer ticket {current?.ticket_number}</SheetTitle>
          <SheetDescription className="mb-5 text-sm text-muted-foreground">Send the active ticket to an authorized service at this branch.</SheetDescription>
          <form className="grid gap-4" onSubmit={transferForm.handleSubmit(async ({ service, reason }) => {
            if (!current || !canExecute || lock.current) return
            lock.current = true
            try {
              await transfer.mutateAsync({ id: current.id, service: service.trim(), reason: reason.trim() })
            } catch (error) {
              transferForm.setError("root", { message: error instanceof Error ? error.message : "Transfer failed." })
            } finally {
              lock.current = false
            }
          })}>
            <label className="grid gap-1">Destination service ID<Input required {...transferForm.register("service")} /></label>
            <label className="grid gap-1">Reason<Input required maxLength={500} {...transferForm.register("reason")} /></label>
            {transferForm.formState.errors.root && <p role="alert">{transferForm.formState.errors.root.message}</p>}
            <Button type="submit" disabled={transferForm.formState.isSubmitting || !canExecute}>Confirm transfer</Button>
          </form>
        </SheetContent>
      </Sheet>
    </main>
  )
}
