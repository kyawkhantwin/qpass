import { strict as assert } from "node:assert"
import { test } from "node:test"
import { mergeTicketEvent, projectTickets } from "../src/features/display/live-tickets.ts"
import { createSnapshotRefresh } from "../src/features/display/snapshot-refresh.ts"

const day = "2026-12-18"
const event = (revision, id, status, previous_status) => ({
  branch_revision: revision,
  occurred_at: day + "T09:00:" + String(revision).padStart(2, "0") + "Z",
  data: { ticket_id: id, ticket_number: id, status, previous_status, business_date: day, counter_code: "12" },
})

test("calls are visible before HTTP and survive an older snapshot", () => {
  const first = event(2, "T-0039", "CALLED", "WAITING")
  const second = event(3, "T-0040", "CALLED", "WAITING")
  const events = mergeTicketEvent(mergeTicketEvent([], first, 0), second, 0)
  assert.deepEqual(projectTickets(undefined, events).active.map((ticket) => ticket.id), ["T-0040", "T-0039"])

  const old = { branch_revision: 1, business_date: day, active_calls: [], waiting_tickets: [], total_waiting: 2 }
  assert.deepEqual(projectTickets(old, events).active.map((ticket) => ticket.id), ["T-0040", "T-0039"])
  assert.equal(projectTickets(old, events).totalWaiting, 0)
})

test("out-of-order status updates never resurrect a completed ticket and notify a revision gap", () => {
  const snapshot = { branch_revision: 1, business_date: day, active_calls: [], waiting_tickets: [], total_waiting: 1 }
  const complete = event(4, "T-0039", "COMPLETED", "SERVING")
  const serve = event(3, "T-0039", "SERVING", "CALLED")
  const call = event(2, "T-0039", "CALLED", "WAITING")
  let events = mergeTicketEvent([], complete, 1)
  assert.equal(projectTickets(snapshot, events).gap, true)
  events = mergeTicketEvent(events, call, 1)
  events = mergeTicketEvent(events, serve, 1)
  assert.equal(mergeTicketEvent(events, serve, 1), events)
  assert.deepEqual(projectTickets(snapshot, events).active, [])
  assert.equal(projectTickets(snapshot, events).gap, false)
  assert.equal(mergeTicketEvent([], call, 4).length, 0)
})

test("a reconnect snapshot covers old events while newer calls remain live", () => {
  const snapshot = {
    branch_revision: 8, business_date: day, waiting_tickets: [], total_waiting: 0,
    active_calls: [{ id: "T-0039", status: "SERVING", ticket_number: "T-0039" }],
  }
  const events = [event(6, "T-0039", "CALLED"), event(9, "T-0040", "CALLED")]
  const projected = projectTickets(snapshot, events)
  assert.equal(projected.gap, false)
  assert.deepEqual(projected.active.map(({ id, status }) => [id, status]).sort(), [
    ["T-0039", "SERVING"], ["T-0040", "CALLED"],
  ])
})

test("waiting projection handles create, call, recall, transfer, skip, requeue and cancellation", () => {
  const snapshot = { branch_revision: 0, business_date: day, active_calls: [], waiting_tickets: [], total_waiting: 0 }
  const events = [
    event(1, "T-0039", "WAITING"),
    event(2, "T-0039", "CALLED", "WAITING"),
    event(3, "T-0039", "CALLED", "CALLED"),
    event(4, "T-0039", "WAITING", "CALLED"),
    event(5, "T-0039", "CALLED", "WAITING"),
    event(6, "T-0039", "SKIPPED", "CALLED"),
    event(7, "T-0039", "WAITING", "SKIPPED"),
    event(8, "T-0039", "CANCELLED", "WAITING"),
  ]
  const totals = events.map((_, index) => projectTickets(snapshot, events.slice(0, index + 1)).totalWaiting)
  assert.deepEqual(totals, [1, 0, 0, 1, 0, 0, 1, 0])
  assert.deepEqual(projectTickets(snapshot, events).waiting, [])
})

test("snapshot bursts coalesce and a failed request still gets its pending follow-up", async () => {
  let calls = 0
  let rejectFirst
  let markStarted
  let markFollowedUp
  const started = new Promise((resolve) => { markStarted = resolve })
  const followedUp = new Promise((resolve) => { markFollowedUp = resolve })
  const refresh = createSnapshotRefresh(() => {
    calls++
    if (calls === 1) {
      markStarted()
      return new Promise((_, reject) => { rejectFirst = reject })
    }
    markFollowedUp()
    return Promise.resolve()
  }, 0)
  try {
    refresh.request()
    await started
    refresh.request()
    refresh.request()
    assert.equal(calls, 1)
    rejectFirst(new Error("snapshot timed out"))
    await followedUp
    assert.equal(calls, 2)
  } finally {
    refresh.dispose()
  }
})

test("continuous new calls and service starts do not starve older pages", async () => {
  const { carouselPage } = await import("../src/features/display/carousel-page.ts")
  for (const capacity of [1, 2, 8, 20]) {
    const original = Array.from({ length: 100 }, (_, index) => String(index))
    const ids = [...original]
    const shown = new Set()
    let pending
    for (let frame = 0; frame < 101; frame++) {
      ids.unshift("new-" + frame)
      const page = carouselPage(ids, capacity, pending)
      assert.ok(page.current.length <= capacity)
      assert.equal(new Set(page.current).size, page.current.length)
      for (const id of page.current) shown.add(id)
      pending = page.remaining
    }
    assert.ok(original.every((id) => shown.has(id)))
  }
})

test("a 500-ticket active snapshot survives reconciliation and every ticket can render", async () => {
  const { carouselPage } = await import("../src/features/display/carousel-page.ts")
  const active = Array.from({ length: 500 }, (_, index) => ({
    id: "ticket-" + index,
    ticket_number: "T-" + index,
    status: index < 250 ? "CALLED" : "SERVING",
    called_at: "2026-12-19T00:00:00Z",
  }))
  const projected = projectTickets({ active_calls: active, waiting_tickets: [], branch_revision: 100 }, []).active
  assert.deepEqual(new Set(projected.map(({ id }) => id)), new Set(active.map(({ id }) => id)))
  for (const status of ["CALLED", "SERVING"]) {
    const ids = projected.filter((ticket) => ticket.status === status).map(({ id }) => id)
    assert.equal(ids.length, 250)
    const shown = new Set()
    let pending
    for (let page = 0; page < ids.length; page++) {
      const result = carouselPage(ids, 10, pending)
      result.current.forEach((id) => shown.add(id))
      pending = result.remaining
    }
    assert.deepEqual(shown, new Set(ids))
  }
})
