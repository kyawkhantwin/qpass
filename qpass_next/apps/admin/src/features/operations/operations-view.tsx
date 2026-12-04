"use client"

import { useEffect, useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { parseAsInteger, parseAsString, useQueryStates } from "nuqs"
import { useForm } from "react-hook-form"
import type { ColumnDef } from "@tanstack/react-table"
import { adminApi } from "@qms/api-client/endpoints/admin"
import { issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { createRealtimeConnection } from "@qms/realtime/client"
import { setRealtimeStatus, useRealtimeStatus } from "@qms/realtime/status"
import { ticketStatusSchema, type Ticket } from "@qms/contracts/queue/ticket.schema"
import { cancelTicketSchema } from "@qms/contracts/queue/queue-event.schema"
import { reportRangeSchema } from "@qms/contracts/report/report.schema"
import { Badge } from "@qms/ui/components/badge"
import { Button } from "@qms/ui/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@qms/ui/components/card"
import { Input } from "@qms/ui/components/input"
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@qms/ui/components/sheet"
import { DataTable } from "@qms/ui/data-table/data-table"
import { ConnectionIndicator } from "@qms/ui/patterns/connection-indicator"
import { ConfirmDialog } from "@qms/ui/patterns/confirm-dialog"
import { toast } from "@qms/ui/components/sonner"
import {
  Bar,
  BarChart,
  CartesianGrid,
  ChartContainer,
  ChartTooltip,
  XAxis,
  YAxis,
} from "@qms/ui/components/chart"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@qms/ui/components/select"
import { BranchScopeView, type BranchScope } from "@/features/branch-scope/branch-scope"

type Mode = "overview" | "queue" | "reports"
type QueueStatusVariant = "waiting" | "called" | "serving" | "completed" | "skipped" | "cancelled"

function statusVariant(status: Ticket["status"]): QueueStatusVariant {
  return status.toLowerCase() as QueueStatusVariant
}

export function OperationsView({ mode, scope }: { mode: Mode; scope: BranchScope }) {
  return (
    <BranchScopeView scope={scope}>
      {(branchId) => <Operations mode={mode} scope={scope} branchId={branchId} />}
    </BranchScopeView>
  )
}

function Operations({ mode, scope, branchId }: { mode: Mode; scope: BranchScope; branchId: string }) {
  const client = useQueryClient()
  const realtimeStatus = useRealtimeStatus((state) => state.status)
  const endpoint = process.env.NEXT_PUBLIC_WS_URL
  const { actor, csrf } = scope
  useEffect(() => {
    if (!endpoint || mode === "reports") return
    let timer: ReturnType<typeof setTimeout> | undefined
    function reconcile() {
      if (timer) return
      timer = setTimeout(() => {
        timer = undefined
        void client.invalidateQueries({ queryKey: ["operations", actor, branchId, mode] })
      }, 200)
    }
    const connection = createRealtimeConnection({
      branchId,
      websocketUrl: endpoint,
      issueTicket: (signal) => issueRealtimeTicket(csrf, signal, branchId),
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
  }, [actor, branchId, client, csrf, endpoint, mode])

  return (
    <>
      {mode !== "reports" && (
        <ConnectionIndicator
          label={
            realtimeStatus === "CONNECTED"
              ? "Live updates connected"
              : realtimeStatus === "AUTH_REQUIRED"
                ? "Sign in required"
                : realtimeStatus === "IDLE"
                  ? "Live updates unavailable"
                  : "Reconnecting to live updates"
          }
          tone={
            realtimeStatus === "CONNECTED"
              ? "positive"
              : realtimeStatus === "AUTH_REQUIRED"
                ? "negative"
                : "warning"
          }
        />
      )}
      {mode === "overview" ? (
        <Dashboard scope={scope} branchId={branchId} />
      ) : mode === "reports" ? (
        <Reports scope={scope} branchId={branchId} />
      ) : (
        <Queue scope={scope} branchId={branchId} />
      )}
    </>
  )
}

function Dashboard({ scope, branchId }: { scope: BranchScope; branchId: string }) {
  const query = useQuery({
    queryKey: ["operations", scope.actor, branchId, "overview"],
    queryFn: ({ signal }) => adminApi.dashboard(branchId, signal),
    refetchInterval: 30_000,
  })
  const counterActivity = useQuery({
    queryKey: ["operations", scope.actor, branchId, "counter-activity"],
    queryFn: ({ signal }) => adminApi.counters.list(branchId, 1, signal),
    refetchInterval: 30_000,
  })
  if (query.isPending) return <p role="status">Loading queue statistics…</p>
  if (query.isError)
    return (
      <p role="alert">
        {query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button>
      </p>
    )
  const { tickets, services, business_date } = query.data.data
  const counterRows = counterActivity.data?.data ?? []
  return (
    <>
      <p className="text-muted-foreground">Business date {business_date}</p>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {[
          ["Total tickets", tickets.total],
          ["Waiting", tickets.waiting],
          ["Active tickets", tickets.called + tickets.serving],
          ["Completed", tickets.completed],
        ].map(([label, value]) => (
          <Card key={label}>
            <CardHeader>
              <CardTitle className="text-sm font-medium text-muted-foreground">{label}</CardTitle>
            </CardHeader>
            <CardContent className="text-3xl font-semibold tabular-nums">{value}</CardContent>
          </Card>
        ))}
      </div>
      <p className="text-sm text-muted-foreground">
        {query.data.data.counters.open} open counters · {query.data.data.counters.paused} paused ·{" "}
        {tickets.skipped} skipped · {tickets.cancelled} cancelled · {query.data.data.unresolved_previous_days}{" "}
        unresolved from earlier days
      </p>
      <Card>
        <CardHeader>
          <CardTitle>Service activity</CardTitle>
        </CardHeader>
        <CardContent>
          {services.length ? (
            <ul className="divide-y divide-border">
              {services.map((service) => (
                <li key={service.service_id} className="flex flex-wrap justify-between gap-2 py-2">
                  <strong>{service.name}</strong>
                  <span>
                    {service.waiting_count} waiting · {service.serving_count} serving ·{" "}
                    {service.completed_count} completed
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p>No service activity.</p>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Counter activity</CardTitle>
        </CardHeader>
        <CardContent>
          {counterActivity.isPending ? (
            <p role="status">Loading counters…</p>
          ) : counterActivity.isError ? (
            <p role="alert">
              Counter activity is unavailable.{" "}
              <Button onClick={() => void counterActivity.refetch()}>Retry</Button>
            </p>
          ) : counterRows.length ? (
            <ul className="divide-y divide-border">
              {counterRows.map((counter) => (
                <li key={counter.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                  <div>
                    <p className="font-medium">{counter.name}</p>
                    <p className="text-sm text-muted-foreground">
                      {counter.code} · {counter.services?.filter((service) => service.is_active).length ?? 0}{" "}
                      active services
                    </p>
                  </div>
                  <Badge variant={counter.status === "OPEN" ? "default" : "secondary"}>
                    {counter.status}
                  </Badge>
                </li>
              ))}
            </ul>
          ) : (
            <p>No counters are configured for this branch.</p>
          )}
        </CardContent>
      </Card>
    </>
  )
}

function Queue({ scope, branchId }: { scope: BranchScope; branchId: string }) {
  const [filters, change] = useQueryStates({
    page: parseAsInteger.withDefault(1),
    status: parseAsString.withDefault(""),
    date: parseAsString.withDefault(""),
  })
  const [selected, select] = useState<Ticket>()
  const page = Math.min(1_000_000, Math.max(1, filters.page))
  const parsed = ticketStatusSchema.safeParse(filters.status)
  const status = parsed.success ? parsed.data : undefined
  const business_date = /^\d{4}-\d{2}-\d{2}$/.test(filters.date) ? filters.date : undefined
  const key = ["operations", scope.actor, branchId, "queue"]
  const query = useQuery({
    queryKey: [...key, page, status, business_date],
    queryFn: ({ signal }) => adminApi.tickets(branchId, { page, status, business_date }, signal),
    refetchInterval: 30_000,
  })
  const columns: ColumnDef<Ticket>[] = [
    { accessorKey: "ticket_number", header: "Ticket" },
    {
      accessorKey: "status",
      header: "Status",
      cell: ({ row }) => <Badge variant={statusVariant(row.original.status)}>{row.original.status}</Badge>,
    },
    { accessorKey: "service_name", header: "Service" },
    { accessorKey: "business_date", header: "Business date" },
    {
      id: "details",
      header: "Details",
      cell: ({ row }) => (
        <Button variant="outline" onClick={() => select(row.original)}>
          View ticket
        </Button>
      ),
    },
  ]
  return (
    <>
      <div className="flex flex-wrap gap-3">
        <label className="grid gap-1 text-sm font-medium">
          Status
          <Select
            value={status ?? "all"}
            onValueChange={(value) => {
              select(undefined)
              void change({ status: value === "all" ? "" : value, page: 1 })
            }}
          >
            <SelectTrigger className="min-w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All statuses</SelectItem>
              {ticketStatusSchema.options.map((value) => (
                <SelectItem key={value} value={value}>
                  {value}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </label>
        <label className="grid gap-1">
          Business date
          <Input
            type="date"
            value={business_date ?? ""}
            onChange={(event) => {
              select(undefined)
              void change({ date: event.target.value, page: 1 })
            }}
          />
        </label>
      </div>
      {query.isError ? (
        <p role="alert">
          {query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button>
        </p>
      ) : (
        <DataTable
          data={query.data?.data ?? []}
          columns={columns}
          page={page}
          pageSize={20}
          total={query.data?.pagination.total ?? 0}
          onPageChange={(value) => void change({ page: value })}
          loading={query.isPending}
        />
      )}
      {selected && (
        <TicketDetail
          key={selected.id}
          scope={scope}
          branchId={branchId}
          ticket={query.data?.data.find((ticket) => ticket.id === selected.id) ?? selected}
          close={() => select(undefined)}
        />
      )}
    </>
  )
}

function TicketDetail({
  scope,
  branchId,
  ticket,
  close,
}: {
  scope: BranchScope
  branchId: string
  ticket: Ticket
  close: () => void
}) {
  const client = useQueryClient()
  const [page, changePage] = useState(1)
  const [cancelReason, setCancelReason] = useState<string>()
  const key = ["operations", scope.actor, branchId, "queue"]
  const events = useQuery({
    queryKey: [...key, "events", ticket.id, page],
    queryFn: ({ signal }) => adminApi.events(branchId, ticket.id, page, signal),
  })
  const form = useForm({ defaultValues: { reason: "" } })
  const cancel = useMutation({
    mutationFn: (reason: string) => adminApi.cancel(branchId, ticket.id, reason, scope.csrf),
    onSuccess: async () => {
      toast.success("Ticket cancelled")
      await client.invalidateQueries({ queryKey: ["operations", scope.actor, branchId] })
      close()
    },
  })
  const canCancel = ["WAITING", "CALLED", "SKIPPED"].includes(ticket.status)
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !cancel.isPending) close()
      }}
    >
      <SheetContent className="space-y-4">
        <SheetTitle className="text-2xl font-semibold">Ticket {ticket.ticket_number}</SheetTitle>
        <SheetDescription className="text-sm text-muted-foreground">
          {ticket.service_name ?? "Queue ticket"} · {ticket.business_date}
        </SheetDescription>
        <Badge variant={statusVariant(ticket.status)}>{ticket.status}</Badge>
        <h3 className="font-medium">History</h3>
        {events.isPending && <p role="status">Loading history…</p>}
        {events.isError && <p role="alert">{events.error.message}</p>}
        {events.isSuccess && (
          <>
            <ol className="space-y-1">
              {events.data.data.map((event) => (
                <li key={event.id}>
                  {event.event_type} · <time dateTime={event.created_at}>{event.created_at}</time>
                </li>
              ))}
            </ol>
            {!events.data.data.length && <p>No events recorded.</p>}
            <div className="flex gap-2">
              <Button variant="outline" disabled={page <= 1} onClick={() => changePage(page - 1)}>
                Previous events
              </Button>
              <Button
                variant="outline"
                disabled={page >= events.data.pagination.total_pages}
                onClick={() => changePage(page + 1)}
              >
                More events
              </Button>
            </div>
          </>
        )}
        {canCancel && (
          <form
            className="grid max-w-md gap-2"
            onSubmit={form.handleSubmit(async (values) => {
              const parsed = cancelTicketSchema.safeParse(values)
              if (!parsed.success) {
                form.setError("reason", { message: "Enter a cancellation reason." })
                return
              }
              setCancelReason(parsed.data.reason)
            })}
          >
            <label className="grid gap-1">
              Cancellation reason
              <Input required maxLength={500} {...form.register("reason")} />
            </label>
            {form.formState.errors.reason && <p role="alert">{form.formState.errors.reason.message}</p>}
            {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
            <Button type="submit" loading={form.formState.isSubmitting}>
              Cancel ticket
            </Button>
          </form>
        )}
        <ConfirmDialog
          open={Boolean(cancelReason)}
          onOpenChange={(open) => {
            if (!open && !cancel.isPending) setCancelReason(undefined)
          }}
          title={`Cancel ticket ${ticket.ticket_number}?`}
          description="The cancellation will be recorded in the ticket history and cannot be undone."
          confirmLabel="Cancel ticket"
          destructive
          busy={cancel.isPending}
          onConfirm={() => {
            if (cancelReason) cancel.mutate(cancelReason)
          }}
        >
          {cancel.isError && <p role="alert" className="text-sm text-destructive">{cancel.error.message}</p>}
        </ConfirmDialog>
        <Button variant="outline" onClick={close}>
          Close details
        </Button>
      </SheetContent>
    </Sheet>
  )
}

const reportViews = [
  ["summary", "Summary"],
  ["service", "By Service"],
  ["counter", "By Counter"],
  ["hours", "Peak Hours"],
] as const

function Reports({ scope, branchId }: { scope: BranchScope; branchId: string }) {
  const [view, setView] = useState<(typeof reportViews)[number][0]>("summary")
  const [filters, change] = useQueryStates({
    from: parseAsString.withDefault(""),
    to: parseAsString.withDefault(""),
  })
  const range = reportRangeSchema.safeParse(filters)
  const query = useQuery({
    queryKey: ["operations", scope.actor, branchId, "reports", filters.from, filters.to],
    queryFn: ({ signal }) => adminApi.summary(branchId, filters.from, filters.to, signal),
    enabled: range.success,
  })
  const data = query.data?.data
  return (
    <>
      <div className="flex flex-wrap gap-4">
        <label className="grid gap-1">
          From
          <Input
            type="date"
            value={filters.from}
            onChange={(event) => void change({ from: event.target.value })}
          />
        </label>
        <label className="grid gap-1">
          To
          <Input
            type="date"
            value={filters.to}
            onChange={(event) => void change({ to: event.target.value })}
          />
        </label>
      </div>
      {!range.success && <p>Enter a valid reporting date range.</p>}
      {query.isLoading && <p role="status">Loading report…</p>}
      {query.isError && (
        <p role="alert">
          {query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button>
        </p>
      )}
      {data && (
        <>
          <p className="text-sm text-muted-foreground">
            {data.from_date} to {data.to_date} · {data.timezone}
          </p>
          <div
            role="group"
            aria-label="Report view"
            className="flex flex-wrap gap-1 rounded-lg border border-border p-1"
          >
            {reportViews.map(([value, label]) => (
              <Button
                key={value}
                size="sm"
                variant={view === value ? "default" : "ghost"}
                aria-pressed={view === value}
                onClick={() => setView(value)}
              >
                {label}
              </Button>
            ))}
          </div>
          <Card className={view !== "summary" ? "hidden" : undefined}>
            <CardHeader>
              <CardTitle>Summary</CardTitle>
            </CardHeader>
            <CardContent>
              <p>
                {data.tickets.total} tickets · {data.tickets.completed} completed
              </p>
              <p>
                Average wait {Math.round(data.avg_wait_seconds)}s · Average service{" "}
                {Math.round(data.avg_service_seconds)}s
              </p>
            </CardContent>
          </Card>
          <Card className={view !== "service" ? "hidden" : undefined}>
            <CardHeader>
              <CardTitle>By service</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="space-y-2">
                {data.services.map((item) => (
                  <li key={item.service_id}>
                    {item.service_name} · {item.total_tickets} tickets · {Math.round(item.avg_wait_seconds)}s
                    average wait
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
          <Card className={view !== "counter" ? "hidden" : undefined}>
            <CardHeader>
              <CardTitle>By counter</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="space-y-2">
                {data.counters.map((item) => (
                  <li key={item.counter_id}>
                    {item.counter_name} · {item.completed_count} completed ·{" "}
                    {Math.round(item.avg_service_seconds)}s average service
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
          {view === "hours" && (
            <Card>
              <CardHeader>
                <CardTitle>Peak hours</CardTitle>
              </CardHeader>
              <CardContent>
                {data.peak_hours.length ? (
                  <ChartContainer className="h-72" aria-label="Ticket volume by hour of day">
                    <BarChart data={data.peak_hours} margin={{ top: 8, right: 8, bottom: 0, left: -20 }}>
                      <CartesianGrid vertical={false} stroke="var(--border)" />
                      <XAxis
                        dataKey="hour"
                        tickFormatter={(hour: number) => `${String(hour).padStart(2, "0")}:00`}
                        tickLine={false}
                        axisLine={false}
                      />
                      <YAxis allowDecimals={false} tickLine={false} axisLine={false} />
                      <ChartTooltip />
                      <Bar
                        dataKey="ticket_count"
                        name="Tickets"
                        fill="var(--primary)"
                        radius={[5, 5, 0, 0]}
                        maxBarSize={42}
                      />
                    </BarChart>
                  </ChartContainer>
                ) : (
                  <p className="rounded-lg bg-muted p-6 text-sm text-muted-foreground">
                    No hourly breakdown is available for this date range.
                  </p>
                )}
              </CardContent>
            </Card>
          )}
        </>
      )}
    </>
  )
}
