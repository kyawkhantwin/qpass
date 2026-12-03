import { z } from "zod"
import { idSchema, timestampSchema } from "../common/primitives.schema"

export const ticketEventSchema = z.object({
  id: idSchema, branch_id: idSchema, ticket_id: idSchema,
  event_type: z.string().min(1), created_at: timestampSchema,
})
export const cancelTicketSchema = z.strictObject({ reason: z.string().trim().min(1).max(500) })
