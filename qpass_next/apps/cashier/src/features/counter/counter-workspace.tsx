"use client"

import { ServiceTimer } from "./service-timer"
import { SkippedTickets } from "./skipped-tickets"
import { useEffect, useRef, useState } from "react"
import { useForm } from "react-hook-form"
import { createRealtimeConnection } from "@qms/realtime/client"
import { setRealtimeStatus, useRealtimeStatus } from "@qms/realtime/status"
import { issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@qms/ui/components/dialog"
import { Input } from "@qms/ui/components/input"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { counterApi } from "@qms/api-client/endpoints/counter"
import { ApiError } from "@qms/api-client/core/error"
import { Button } from "@qms/ui/components/button"
import { Badge } from "@qms/ui/components/badge"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"
import { SignOutButton } from "@qms/ui/components/sign-out-button"
import { useSignOut } from "@qms/auth/client/use-sign-out"
import { toast } from "@qms/ui/components/sonner"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@qms/ui/components/select"

type Command = "open" | "close" | "pause" | "resume" | "next" | "recall" | "start" | "complete" | "skip"
const labels: Record<Command, string> = {
  open: "Open counter",
  close: "Close counter",
  pause: "Pause",
  resume: "Resume",
  next: "Call next",
  recall: "Recall",
  start: "Start service",
  complete: "Complete service",
  skip: "Skip ticket",
}

export function CounterWorkspace({ scope, csrf, endpoint }: { scope: string; csrf: string; endpoint: string }) {
  const client = useQueryClient()
  const lock = useRef(false)
  const [transferOpen, setTransferOpen] = useState(false)
  const [requeueBusy, setRequeueBusy] = useState(false)
  const [online, setOnline] = useState(true)
  const realtimeStatus = useRealtimeStatus((state) => state.status)
  const signOut = useSignOut(csrf)
  const transferForm = useForm({ defaultValues: { service: "", reason: "" } })
  const key = ["counter", scope]
  const counter = useQuery({
    queryKey: [...key, "assignment"],
    queryFn: ({ signal }) => counterApi.counter(signal),
    refetchInterval: 10_000,
  })
  const ticket = useQuery({
    queryKey: [...key, "current"],
    queryFn: ({ signal }) => counterApi.current(signal),
    enabled: counter.isSuccess,
    refetchInterval: 10_000,
  })
  const queue = useQuery({
    queryKey: [...key, "queue"],
    queryFn: ({ signal }) => counterApi.queue(signal),
    enabled: counter.isSuccess,
    refetchInterval: 10_000,
  })
  const services = useQuery({
    queryKey: [...key, "services"],
    queryFn: ({ signal }) => counterApi.services(signal),
    enabled: counter.isSuccess,
    staleTime: 30_000,
    refetchInterval: 30_000,
  })
  const current = ticket.data?.data.ticket
  const assignment = counter.data?.data
  const destinationServices = (services.data?.data ?? []).filter(
    (service) => service.is_active && service.id !== current?.service_id,
  )
  const error = counter.error ?? ticket.error ?? queue.error
  const commands: Command[] =
    current?.status === "CALLED"
      ? ["start", "recall", "skip"]
      : current?.status === "SERVING"
        ? ["complete"]
        : assignment?.status === "CLOSED"
          ? ["open"]
          : assignment?.status === "PAUSED"
            ? ["resume", "close"]
            : assignment?.status === "OPEN"
              ? ["next", "pause", "close"]
              : []
  const canExecute =
    online &&
    assignment?.is_active === true &&
    counter.isSuccess &&
    ticket.isSuccess &&
    queue.isSuccess &&
    !ticket.isFetching
  const expired = error instanceof ApiError && error.status === 401
  const unassigned =
    counter.error instanceof ApiError &&
    counter.error.status === 404 &&
    counter.error.code === "RESOURCE_NOT_FOUND"
  const branchId = assignment?.branch_id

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
      branchId,
      websocketUrl: endpoint,
      issueTicket: (signal) => issueRealtimeTicket(csrf, signal),
      onStatus: (status) => {
        setRealtimeStatus(status)
        if (status === "CONNECTED") reconcile()
      },
      onEvent: reconcile,
    })
    connection.start()
    return () => {
      clearTimeout(timer)
      connection.stop()
    }
  }, [branchId, client, csrf, endpoint, expired, scope])

  const transfer = useMutation({
    mutationFn: ({ id, service, reason }: { id: string; service: string; reason: string }) =>
      counterApi.transfer(id, service, reason, csrf),
    onSuccess: () => {
      toast.success("Ticket transferred")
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
        if (action === "skip") return `${current.ticket_number} moved to Skipped tickets.`
      } else {
        throw new Error("The active ticket changed.")
      }
      return "Action confirmed."
    },
    onSuccess: (message) => {
      if (message !== "No customers are waiting.") toast.success(message)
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
    <main className="mx-auto flex min-h-[calc(100svh-var(--qpass-footer-height))] max-w-screen-2xl flex-col gap-4 px-4 py-3 sm:px-6 md:h-[calc(100svh-var(--qpass-footer-height))] md:min-h-0 md:overflow-hidden">
      <header className="flex min-h-10 flex-wrap items-center justify-between gap-2 border-b border-border pb-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <h1 className="text-lg font-semibold">
            {assignment ? (assignment.name === assignment.code ? `Counter ${assignment.code}` : assignment.name) : "Counter workspace"}
          </h1>
          {assignment && (
            <>
              {assignment.name !== assignment.code && <span className="text-sm tabular-nums text-muted-foreground">{assignment.code}</span>}
              <Badge variant={assignment.status === "OPEN" ? "default" : "secondary"}>
                {assignment.status === "OPEN" ? "Open" : assignment.status === "PAUSED" ? "Paused" : "Closed"}
              </Badge>
            </>
          )}
        </div>
        <div className="flex items-center gap-2">
          <span
            role="status"
            aria-label={online && realtimeStatus === "CONNECTED" ? "Live updates connected" : online ? "Live updates reconnecting" : "Network offline"}
            title={online && realtimeStatus === "CONNECTED" ? "Live updates connected" : online ? "Live updates reconnecting" : "Network offline"}
            className={`size-2.5 rounded-full ${online && realtimeStatus === "CONNECTED" ? "bg-success" : "bg-destructive"}`}
          />
          <ThemeToggle />
          <SignOutButton onSignOut={signOut.signOut} pending={signOut.pending} error={signOut.error} />
        </div>
      </header>
      {unassigned ? (
        <section className="space-y-3 rounded-xl border border-border bg-card p-6 text-card-foreground">
          <h2 className="text-lg font-semibold">No counter assigned</h2>
          <p className="text-muted-foreground">
            Ask your branch administrator to assign your account to a counter. Then check again to load your
            workspace.
          </p>
          <Button variant="outline" loading={counter.isFetching} onClick={() => void counter.refetch()}>
            Check assignment
          </Button>
        </section>
      ) : (
        <>
          {!online && <p role="alert">Connection lost. Queue actions will resume after synchronization.</p>}
          {error && (
            <p role="alert">
              {error instanceof ApiError && error.status === 401 ? (
                <a href="/login">Your session expired. Sign in again.</a>
              ) : (
                "Queue data is unavailable. Any displayed ticket may be stale."
              )}
            </p>
          )}
          {counter.isPending && <p role="status">Loading counter assignment…</p>}
          <div className="grid min-h-0 flex-1 items-stretch gap-4 md:grid-cols-[minmax(0,1.8fr)_minmax(18rem,1fr)]">
            <section
              className="flex min-h-0 flex-col gap-4 rounded-xl border border-border bg-card p-4 text-card-foreground sm:p-5 md:sticky md:top-3 md:max-h-[calc(100svh-5rem)] md:self-start md:overflow-y-auto"
              aria-label="Current ticket"
            >
              {assignment?.status === "CLOSED" && !current ? (
                <div className="space-y-2">
                  <h2 className="text-xl font-semibold">Your counter is closed</h2>
                  <p className="text-muted-foreground">Open {assignment.name} to begin serving customers.</p>
                  <p className="text-sm text-muted-foreground">
                    {(assignment.services ?? [])
                      .filter((service) => service.is_active)
                      .map((service) => service.name)
                      .join(", ") || "No active services assigned"}
                  </p>
                </div>
              ) : (
                <>
                  <h2 className="text-lg font-medium">Current ticket</h2>
                  <p className="text-[clamp(4rem,8vw,6rem)] leading-none font-bold tracking-tight text-foreground tabular-nums">
                    {current?.ticket_number ?? "—"}
                  </p>
                  <p>
                    {current
                      ? [current.service_name, current.status].filter(Boolean).join(" · ")
                      : error || ticket.isPending
                        ? "Waiting for current ticket information."
                        : "No ticket assigned to this counter. Select Call next when you’re ready."}
                  </p>
                </>
              )}
              {current?.status === "SERVING" && current.started_at && (
                <ServiceTimer startedAt={current.started_at} />
              )}
              <div className="grid grid-cols-1 gap-2 sm:flex sm:flex-wrap">
                {commands.map((action) => (
                  <Button
                    key={action}
                    size="lg"
                    className="min-h-12 text-base"
                    variant={
                      action === "skip" || action === "close" || action === "pause" || action === "recall"
                        ? "outline"
                        : "default"
                    }
                    loading={mutation.isPending && mutation.variables === action}
                    disabled={!canExecute || mutation.isPending || transfer.isPending || transferOpen || requeueBusy}
                    onClick={() => {
                      if (lock.current || !canExecute || !commands.includes(action)) return
                      lock.current = true
                      mutation.mutate(action)
                    }}
                  >
                    {labels[action]}
                  </Button>
                ))}
              </div>
              {current && (current.status === "CALLED" || current.status === "SERVING") && (
                <div className="grid gap-2">
                  <Button
                    variant="outline"
                    disabled={!canExecute || mutation.isPending || transfer.isPending || requeueBusy || services.isLoading || !destinationServices.length}
                    onClick={() => {
                      transferForm.setValue("service", destinationServices[0]?.id ?? "", {
                        shouldValidate: true,
                      })
                      setTransferOpen(true)
                    }}
                  >
                    Transfer ticket
                  </Button>
                  {!services.isLoading && !services.isError && !destinationServices.length && (
                    <p className="text-sm text-muted-foreground">
                      Transfer is unavailable because there is no other active service at this branch.
                    </p>
                  )}
                  {services.isError && (
                    <p role="alert" className="text-sm text-destructive">
                      Could not load destination services. Refresh the workspace and try again.
                    </p>
                  )}
                </div>
              )}
              {transfer.isSuccess && <p role="status">Transfer confirmed.</p>}
              {mutation.isPending && <p role="status">Confirming with the queue service…</p>}
              {mutation.isError && <p role="alert">{mutation.error.message}</p>}
              {mutation.isSuccess && <p role="status">{mutation.data}</p>}
            </section>
            <section className="flex min-h-0 flex-col gap-3 rounded-xl border border-border bg-card p-4 text-card-foreground sm:p-5 md:overflow-y-auto">
              {assignment && <SkippedTickets scope={scope} csrf={csrf} lock={lock} onBusy={setRequeueBusy}
                enabled={canExecute && assignment.status === "OPEN" && !mutation.isPending && !transfer.isPending && !transferOpen} />}
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2
                  id="waiting-queue-heading"
                  className="flex items-center justify-between gap-3 text-lg font-medium"
                >
                  Waiting queue
                  {queue.data && (
                    <Badge variant="secondary" className="tabular-nums">
                      {queue.data.pagination.total}
                    </Badge>
                  )}
                </h2>
              </div>
              {queue.isLoading ? (
                <p role="status">Loading queue…</p>
              ) : (
                <>
                  {queue.data && (
                    <p className="text-sm text-muted-foreground">
                      Showing {queue.data.data.length} of {queue.data.pagination.total} waiting tickets.
                    </p>
                  )}
                  <ul
                    aria-labelledby="waiting-queue-heading"
                    tabIndex={queue.data?.data.length ? 0 : undefined}
                    className="max-h-[min(38dvh,20rem)] min-h-0 divide-y divide-border overflow-y-auto overscroll-contain rounded-sm pr-2 focus-visible:outline-2 focus-visible:outline-ring md:max-h-none md:flex-1"
                  >
                    {queue.data?.data.slice(0, 20).map((item) => (
                      <li key={item.id} className="flex justify-between gap-2 py-2">
                        <strong>{item.ticket_number}</strong>
                        <span>{item.service_name}</span>
                      </li>
                    ))}
                  </ul>
                </>
              )}
              {queue.isSuccess && !queue.data.data.length && <p>No customers are waiting.</p>}
            </section>
          </div>
          <Dialog
            open={transferOpen && Boolean(current)}
            onOpenChange={(open) => {
              if (!transfer.isPending) setTransferOpen(open)
            }}
          >
            <DialogContent>
              <DialogTitle className="text-xl font-semibold">
                Transfer ticket {current?.ticket_number}
              </DialogTitle>
              <DialogDescription className="mb-5 text-sm text-muted-foreground">
                Send the active ticket to an authorized service at this branch.
              </DialogDescription>
              <form
                className="grid gap-4"
                onSubmit={transferForm.handleSubmit(async ({ service, reason }) => {
                  if (!current || !canExecute || transfer.isPending) return
                  try {
                    await transfer.mutateAsync({
                      id: current.id,
                      service: service.trim(),
                      reason: reason.trim(),
                    })
                  } catch (error) {
                    transferForm.setError("root", {
                      message: error instanceof Error ? error.message : "Transfer failed.",
                    })
                  }
                })}
              >
                <label className="grid gap-1">
                  Destination service
                  <Select
                    value={transferForm.watch("service")}
                    onValueChange={(service) =>
                      transferForm.setValue("service", service, { shouldValidate: true })
                    }
                    disabled={!destinationServices.length || transfer.isPending}
                  >
                    <SelectTrigger aria-label="Destination service">
                      <SelectValue placeholder="Choose a service" />
                    </SelectTrigger>
                    <SelectContent>
                      {destinationServices.map((service) => (
                        <SelectItem key={service.id} value={service.id}>
                          {service.name} ({service.prefix})
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </label>
                <label className="grid gap-1">
                  Reason
                  <Input required maxLength={500} {...transferForm.register("reason")} />
                </label>
                {transferForm.formState.errors.root && (
                  <p role="alert">{transferForm.formState.errors.root.message}</p>
                )}
                <div className="flex flex-wrap justify-start gap-2 border-t border-border pt-3">
                  <Button
                    type="submit"
                    loading={transfer.isPending}
                    disabled={!canExecute || !destinationServices.length || !transferForm.watch("service")}
                  >
                    Confirm transfer
                  </Button>
                  <Button
                    variant="outline"
                    disabled={transfer.isPending}
                    onClick={() => setTransferOpen(false)}
                  >
                    Cancel
                  </Button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
        </>
      )}
    </main>
  )
}
