import { CircleAlert } from "lucide-react"
import type { ReactNode } from "react"

export function ErrorState({
  title = "Something went wrong",
  children,
  action,
}: {
  title?: string
  children: ReactNode
  action?: ReactNode
}) {
  return (
    <section role="alert" className="grid gap-3 rounded-xl border border-destructive/30 bg-destructive/5 p-5">
      <h2 className="flex items-center gap-2 font-semibold">
        <CircleAlert className="size-4 text-destructive" aria-hidden="true" />
        {title}
      </h2>
      <div className="text-sm text-muted-foreground">{children}</div>
      {action && <div>{action}</div>}
    </section>
  )
}
