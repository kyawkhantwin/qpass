import { z } from "zod"
import { idSchema } from "../common/primitives.schema"
import { staffRoleSchema } from "../auth/principal.schema"

const name = z.string().trim().min(1).max(100)
const branch = { branch_id: idSchema.optional() }
const password = z.string().min(12).max(128)
export const createServiceSchema = z.strictObject({
  ...branch,
  name,
  name_mm: z.string().trim().max(100).optional(),
  prefix: z.string().trim().regex(/^[A-Z]{1,5}$/),
  display_order: z.number().int().min(0).max(10_000),
})
export const updateServiceSchema = createServiceSchema.partial().extend({ is_active: z.boolean().optional() })
export const createCounterSchema = z.strictObject({ ...branch, code: z.string().trim().min(1).max(20), name })
export const updateCounterSchema = createCounterSchema.partial().extend({ is_active: z.boolean().optional() })
export const counterServicesSchema = z.strictObject({
  ...branch,
  service_ids: z.array(idSchema).max(100).refine((ids) => new Set(ids).size === ids.length, "Choose each service once."),
})
export const counterOperatorSchema = z.strictObject({ ...branch, user_id: idSchema.nullable() })
export const createUserSchema = z.strictObject({
  branch_id: idSchema.nullable().optional(),
  username: z.string().trim().min(3).max(64),
  display_name: name,
  password,
  role: staffRoleSchema,
})
export const updateUserSchema = createUserSchema.omit({ username: true }).partial().extend({ is_active: z.boolean().optional() })
