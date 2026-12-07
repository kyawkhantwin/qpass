"use client"

import { useEffect, useState, type RefObject } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { counterApi } from "@qms/api-client/endpoints/counter"
import { Badge } from "@qms/ui/components/badge"
import { Button } from "@qms/ui/components/button"
import { Input } from "@qms/ui/components/input"
import { toast } from "@qms/ui/components/sonner"

export function SkippedTickets({ scope, csrf, enabled, lock, onBusy }: {
  scope: string
  csrf: string
  enabled: boolean
  lock: RefObject<boolean>
  onBusy: (busy: boolean) => void
}) {
  const client = useQueryClient()
  const [input, setInput] = useState("")
  const [number, setNumber] = useState("")
  const [page, setPage] = useState(1)
  useEffect(() => {
    const timer = setTimeout(() => {
      setNumber(input.trim())
      setPage(1)
    }, 250)
    return () => clearTimeout(timer)
  }, [input])

  const recent = useQuery({
    queryKey: ["counter", scope, "skipped", 1, ""],
    queryFn: ({ signal }) => counterApi.skipped(1, "", signal),
    refetchInterval: 10_000,
  })
  const filtered = useQuery({
    queryKey: ["counter", scope, "skipped", page, number],
    queryFn: ({ signal }) => counterApi.skipped(page, number, signal),
    enabled: page > 1 || !!number,
    refetchInterval: 10_000,
  })
  const shown = page > 1 || number ? filtered : recent
  const requeue = useMutation({
    mutationFn: (id: string) => counterApi.ticketAction(id, "requeue", csrf),
    onSuccess: ({ data }) => {
      toast.success(`${data.ticket_number} restored to the queue with its original waiting time.`)
      setInput("")
      setNumber("")
      setPage(1)
    },
    onSettled: async () => {
      try {
        await client.invalidateQueries({ queryKey: ["counter", scope] })
      } finally {
        lock.current = false
        onBusy(false)
      }
    },
  })
  const count = recent.data?.pagination.total
  const totalPages = shown.data?.pagination.total_pages ?? 0
  const searching = input.trim() !== number
  const tickets = searching ? [] : shown.data?.data ?? []

  return (
    <section aria-labelledby="skipped-tickets-heading"
      className={`shrink-0 space-y-1.5 rounded-lg border px-2.5 py-2 ${count ? "border-warning/40 bg-warning/10" : "border-border bg-muted/30"}`}>
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
        <h2 id="skipped-tickets-heading" className="flex items-center gap-1.5 whitespace-nowrap text-sm font-semibold">
          Skipped tickets
          {count !== undefined && <Badge variant={count ? "skipped" : "secondary"} className="tabular-nums" aria-live="polite">{count}</Badge>}
        </h2>
        <Input aria-label="Search skipped tickets" placeholder="Ticket number" value={input} maxLength={20}
          className="h-8 min-w-24 flex-1 sm:max-w-40"
          disabled={requeue.isPending}
          onChange={(event) => { setInput(event.target.value); requeue.reset() }} />
      </div>
      {(searching || shown.isPending) && <p className="text-sm text-muted-foreground" role="status">Checking skipped tickets…</p>}
      {!searching && shown.isError && <p className="text-sm" role="alert">Skipped tickets could not be loaded. <button className="underline" onClick={() => void shown.refetch()}>Try again</button></p>}
      {!searching && shown.isSuccess && !tickets.length && (number || page > 1) && <p className="text-xs text-muted-foreground">
        {number ? "No matching skipped ticket." : "No skipped tickets on this page."}
      </p>}
      {requeue.isError && <p className="text-sm text-destructive" role="alert">{requeue.error.message}</p>}
      {tickets.length > 0 && (
        <ul aria-label="Skipped tickets available to requeue" className="max-h-[min(24dvh,14rem)] divide-y divide-border overflow-y-auto overscroll-contain">
          {tickets.map((ticket) => (
            <li key={ticket.id} className="flex items-center justify-between gap-2 py-1">
              <div className="flex min-w-0 flex-wrap items-baseline gap-x-2">
                <strong className="text-sm tabular-nums">{ticket.ticket_number}</strong>
                {ticket.service_name && <span className="text-xs text-muted-foreground">{ticket.service_name}</span>}
              </div>
              <Button variant="outline" size="sm" className="min-h-7 shrink-0" aria-label={`Requeue ${ticket.ticket_number}`}
                disabled={!enabled || requeue.isPending}
                loading={requeue.isPending && requeue.variables === ticket.id}
                onClick={() => {
                  if (!enabled || lock.current) return
                  lock.current = true
                  onBusy(true)
                  requeue.mutate(ticket.id)
                }}>Requeue</Button>
            </li>
          ))}
        </ul>
      )}
      {!searching && Math.max(totalPages, page) > 1 && (
        <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
          <Button variant="outline" size="sm" disabled={page <= 1 || requeue.isPending} onClick={() => setPage(page - 1)}>Previous</Button>
          <span>Page {page} of {Math.max(totalPages, page)}</span>
          <Button variant="outline" size="sm" disabled={page >= totalPages || requeue.isPending} onClick={() => setPage(page + 1)}>Next</Button>
        </div>
      )}
    </section>
  )
}
