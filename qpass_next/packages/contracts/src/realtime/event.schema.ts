import { z } from "zod"
import { dateSchema, idSchema, timestampSchema } from "../common/primitives.schema"
import { ticketStatusSchema } from "../queue/ticket.schema"

export const queueNotificationSchema = z.object({
  version: z.literal(1),
  event_id: idSchema,
  branch_revision: z.number().int().positive().optional(),
  branch_id: idSchema,
  occurred_at: timestampSchema,
  type: z.enum([
    "queue.ticket.created",
    "queue.ticket.called",
    "queue.ticket.recalled",
    "queue.ticket.started",
    "queue.ticket.completed",
    "queue.ticket.skipped",
    "queue.ticket.requeued",
    "queue.ticket.transferred",
    "queue.ticket.cancelled",
  ]),
  data: z.object({
    ticket_id: idSchema,
    business_date: dateSchema.optional(),
    previous_status: ticketStatusSchema.optional(),
    queued_at: timestampSchema.optional(),
    priority: z.number().int().optional(),
    ticket_number: z.string().min(1),
    status: ticketStatusSchema,
    service_id: idSchema,
    service_name: z.string().optional(),
    service_name_mm: z.string().optional(),
    counter_id: idSchema.optional(),
    counter_code: z.string().optional(),
    counter_name: z.string().optional(),
    from_service_id: idSchema.optional(),
    to_service_id: idSchema.optional(),
  }),
})

export type QueueNotification = z.infer<typeof queueNotificationSchema>
