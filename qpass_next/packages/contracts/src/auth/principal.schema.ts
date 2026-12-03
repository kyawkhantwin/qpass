import { z } from "zod"
import { idSchema } from "../common/primitives.schema"

export const staffRoleSchema = z.enum(["SUPER_ADMIN", "ADMIN", "OPERATOR"])

export const principalSchema = z.discriminatedUnion("actor_type", [
  z.object({
    actor_type: z.literal("USER"),
    id: idSchema,
    role: staffRoleSchema,
    branch_id: idSchema.optional(),
  }).refine((principal) => principal.role === "SUPER_ADMIN" || Boolean(principal.branch_id)),
  z.object({
    actor_type: z.literal("DEVICE"),
    id: z.string().min(1),
    device_type: z.enum(["KIOSK", "TV"]),
    branch_id: idSchema,
  }),
])

export type Principal = z.infer<typeof principalSchema>

export function canAccessApplication(principal: Principal, application: "admin" | "cashier" | "display") {
  if (application === "display") {
    return principal.actor_type === "DEVICE" && principal.device_type === "TV"
  }
  if (principal.actor_type !== "USER") return false
  return application === "admin" ? principal.role !== "OPERATOR" : principal.role === "OPERATOR"
}
