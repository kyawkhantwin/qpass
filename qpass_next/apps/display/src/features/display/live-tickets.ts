import type { displayState } from "@qms/api-client/endpoints/display"
import type { createRealtimeConnection } from "@qms/realtime/client"

type DisplayState = Awaited<ReturnType<typeof displayState>>["data"]
type QueueNotification = Parameters<Parameters<typeof createRealtimeConnection>[0]["onEvent"]>[0]

type ActiveTicket = Pick<DisplayState["active_calls"][number],
  "id" | "ticket_number" | "status" | "counter_code" | "counter_name" | "called_at" | "started_at">
type WaitingTicket = DisplayState["waiting_tickets"][number]
export type TicketEvent = QueueNotification & { branch_revision: number }

export function mergeTicketEvent(events: TicketEvent[], event: TicketEvent, snapshotRevision: number) {
  if (event.branch_revision <= snapshotRevision || events.some((item) => item.branch_revision === event.branch_revision)) {
    return events
  }
  return [...events.filter((item) => item.branch_revision > snapshotRevision), event]
    .sort((a, b) => a.branch_revision - b.branch_revision)
}

export function projectTickets(snapshot: DisplayState | undefined, events: TicketEvent[]) {
  const active = new Map<string, ActiveTicket>(snapshot?.active_calls.map((ticket) => [ticket.id, ticket]))
  const recent = new Map<string, ActiveTicket>()
  for (const ticket of snapshot?.recent_calls ?? []) {
    if (ticket.business_date !== snapshot?.business_date || active.has(ticket.id)) continue
    if (ticket.status === "COMPLETED" || ticket.status === "SKIPPED") recent.set(ticket.id, ticket)
  }
  const waiting = new Map<string, WaitingTicket>(
    snapshot?.waiting_tickets.map((ticket) => [ticket.id ?? ticket.ticket_number, ticket]),
  )
  let totalWaiting = snapshot?.total_waiting ?? 0
  let revision = snapshot?.branch_revision ?? 0
  let gap = false

  for (const event of events) {
    if (event.branch_revision <= revision) continue
    gap ||= event.branch_revision !== revision + 1
    revision = event.branch_revision
    const ticket = event.data
    if (snapshot && ticket.business_date && ticket.business_date < snapshot.business_date) continue
    const previous = active.get(ticket.ticket_id)
    active.delete(ticket.ticket_id)
    recent.delete(ticket.ticket_id)
    if (ticket.status === "COMPLETED" || ticket.status === "SKIPPED") {
      recent.set(ticket.ticket_id, {
        id: ticket.ticket_id,
        status: ticket.status,
        ticket_number: ticket.ticket_number,
        counter_code: ticket.counter_code ?? previous?.counter_code,
        counter_name: ticket.counter_name ?? previous?.counter_name,
        called_at: previous?.called_at ?? event.occurred_at,
      })
    }
    if (ticket.status === "CALLED" || ticket.status === "SERVING") {
      active.set(ticket.ticket_id, {
        id: ticket.ticket_id,
        status: ticket.status,
        ticket_number: ticket.ticket_number,
        counter_code: ticket.counter_code,
        counter_name: ticket.counter_name,
        called_at: ticket.status === "CALLED" ? event.occurred_at : previous?.called_at ?? event.occurred_at,
        started_at: ticket.status === "SERVING" ? event.occurred_at : undefined,
      })
    }

    waiting.delete(ticket.ticket_id)
    waiting.delete(ticket.ticket_number) // Compatibility with snapshots without waiting ticket IDs.
    totalWaiting += Number(ticket.status === "WAITING") - Number(ticket.previous_status === "WAITING")
    if (ticket.status === "WAITING") {
      waiting.set(ticket.ticket_id, {
        id: ticket.ticket_id,
        ticket_number: ticket.ticket_number,
        service_name: ticket.service_name ?? "",
        priority: ticket.priority,
        queued_at: ticket.queued_at,
      })
    }
  }

  return {
    recent: [...recent.values()].sort((a, b) => Date.parse(b.called_at ?? "") - Date.parse(a.called_at ?? "")).slice(0, 4),
    active: [...active.values()].sort((a, b) => Date.parse(b.called_at ?? "") - Date.parse(a.called_at ?? "")),
    waiting: [...waiting.values()].sort((a, b) =>
      (b.priority ?? 0) - (a.priority ?? 0) ||
      Date.parse(a.queued_at ?? "") - Date.parse(b.queued_at ?? "") ||
      (a.id ?? "").localeCompare(b.id ?? ""),
    ),
    totalWaiting: Math.max(totalWaiting, waiting.size),
    gap,
  }
}
