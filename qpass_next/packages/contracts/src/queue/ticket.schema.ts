import { z } from "zod"
import { countSchema, dateSchema, idSchema, timestampSchema } from "../common/primitives.schema"

export const ticketStatusSchema = z.enum([
  "WAITING", "CALLED", "SERVING", "COMPLETED", "SKIPPED", "CANCELLED",
])

export const ticketSchema = z.object({
  id: idSchema,
  branch_id: idSchema,
  original_service_id: idSchema,
  service_id: idSchema,
  service_name: z.string().optional(),
  service_name_mm: z.string().optional(),
  service_prefix: z.string().optional(),
  counter_id: idSchema.optional(),
  counter_code: z.string().optional(),
  counter_name: z.string().optional(),
  served_by: idSchema.optional(),
  ticket_number: z.string().min(1),
  sequence_number: z.number().int().positive(),
  sequence_batch: z.number().int().positive().optional(),
  business_date: dateSchema,
  status: ticketStatusSchema,
  priority: countSchema,
  queued_at: timestampSchema,
  called_at: timestampSchema.optional(),
  started_at: timestampSchema.optional(),
  completed_at: timestampSchema.optional(),
  created_at: timestampSchema,
  updated_at: timestampSchema,
})

export const currentTicketSchema = z.object({ ticket: ticketSchema.nullable() })
export const callNextResultSchema = z.discriminatedUnion("result", [
  z.object({ result: z.literal("QUEUE_EMPTY"), ticket: z.null() }),
  z.object({ result: z.literal("CALLED"), ticket: ticketSchema }),
])

export type Ticket = z.infer<typeof ticketSchema>
export type TicketStatus = z.infer<typeof ticketStatusSchema>
