"use client"

import type { ComponentProps } from "react"
import { ResponsiveContainer, Tooltip } from "recharts"
import { cn } from "../lib/utils"

export { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts"

export function ChartContainer({ className, children, ...props }: ComponentProps<"div">) {
  return (
    <div data-slot="chart" role="img" className={cn("h-64 w-full", className)} {...props}>
      <ResponsiveContainer width="100%" height="100%">
        {children}
      </ResponsiveContainer>
    </div>
  )
}

export function ChartTooltip(props: ComponentProps<typeof Tooltip>) {
  return <Tooltip cursor={{ fill: "var(--accent)", opacity: 0.4 }} {...props} />
}
