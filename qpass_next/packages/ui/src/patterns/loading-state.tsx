import { LoaderCircle } from "lucide-react"

export function LoadingState({ label = "Loading" }: { label?: string }) {
  return (
    <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
      <LoaderCircle className="size-4" aria-hidden="true" />
      {label}
    </p>
  )
}
