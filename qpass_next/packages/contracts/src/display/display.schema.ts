import { z } from "zod"
import { branchSchema } from "../branch/branch.schema"
import { countSchema, dateSchema, idSchema, timestampSchema } from "../common/primitives.schema"
import { ticketSchema } from "../queue/ticket.schema"

const serviceWaitingCountSchema = z.object({
  service_id: idSchema,
  service_name: z.string(),
  service_name_mm: z.string().optional(),
  prefix: z.string(),
  waiting_count: countSchema,
})

export const displayStateSchema = z.object({
  branch: branchSchema,
  branch_revision: z.number().int().nonnegative().optional(),
  business_date: dateSchema,
  active_calls: z.array(ticketSchema),
  recent_calls: z.array(ticketSchema),
  waiting_counts: z.array(serviceWaitingCountSchema).nullable().transform((items) => items ?? []),
  total_waiting: countSchema,
  waiting_tickets: z.array(z.object({
    id: idSchema.optional(),
    ticket_number: z.string(),
    service_name: z.string(),
    priority: z.number().int().optional(),
    queued_at: timestampSchema.optional(),
  })).nullish().transform((rows) => rows ?? []),
  generated_at: timestampSchema,
})
export type DisplayState = z.infer<typeof displayStateSchema>
