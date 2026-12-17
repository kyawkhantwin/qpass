export function AppVersion() {
  return <span className="whitespace-nowrap">v 1.5.0</span>
}

export function AppVersionFooter() {
  return (
    <footer className="px-4 py-2 text-right text-xs text-muted-foreground">
      <AppVersion />
    </footer>
  )
}
