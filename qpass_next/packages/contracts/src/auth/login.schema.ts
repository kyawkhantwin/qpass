import { z } from "zod"
import { apiSuccessSchema } from "../common/api.schema"
import { principalSchema } from "./principal.schema"

export const loginSchema = z.strictObject({
  username: z.string().trim().min(1).max(128),
  password: z.string().min(1).refine((value) => new TextEncoder().encode(value).length <= 512, "Credential is too long."),
})

export const deviceLoginSchema = z.strictObject({
  device_id: z.string().trim().min(1).max(128),
  secret: z.string().min(1).refine((value) => new TextEncoder().encode(value).length <= 512, "Credential is too long."),
})

export const backendLoginResponseSchema = apiSuccessSchema(z.object({
  access_token: z.string().min(1),
  refresh_token: z.string().regex(/^[A-Za-z0-9_-]{43}$/).optional(),
  refresh_expires_in: z.number().int().positive().optional(),
  token_type: z.literal("Bearer"),
  principal: principalSchema,
}))

export const displaySetupSchema = z.strictObject({ code: z.string().min(24).max(256) })
export const createDisplayPairingSchema = z.strictObject({
  branch_id: z.uuid(),
  name: z.string().trim().min(1).max(100),
})
export const displayPairingSchema = z.object({ code: z.string().regex(/^[a-f0-9]{48}$/) })

export const changePasswordSchema = z.strictObject({
  current_password: z.string().min(1).refine((value) => new TextEncoder().encode(value).length <= 512, "Current password is too long."),
  new_password: z.string().min(12).max(128),
})

export const passwordFormSchema = changePasswordSchema.extend({ confirmation: z.string() })
  .refine(({ new_password, confirmation }) => new_password === confirmation, { path: ["confirmation"], message: "Passwords do not match." })
