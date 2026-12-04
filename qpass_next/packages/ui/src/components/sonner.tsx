"use client"

import { Toaster as Sonner, type ToasterProps } from "sonner"

export { toast } from "sonner"

export function Toaster(props: ToasterProps) {
  return <Sonner data-slot="toaster" position="top-right" richColors closeButton theme="system" {...props} />
}
