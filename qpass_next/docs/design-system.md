# Design system

All apps import the same `@qms/ui/globals.css` and use primitives exported from `@qms/ui`. Tailwind CSS v4 scans the shared UI and each app's `src` directory. Color values live in CSS variables so light and dark themes stay consistent.

## Visual language

- Use the neutral slate background, deep blue primary action and restrained borders defined by the shared tokens.
- Use `card`, `muted`, `secondary`, `accent`, `destructive`, `success` and `warning` semantic tokens instead of literal colors in app screens.
- The admin and cashier apps follow the operating system theme by default and offer a user-controlled light or dark theme. The public TV display stays in dark mode for screen readability.
- Geist is used for Latin text and Noto Sans Myanmar is loaded for Myanmar Unicode content. Numeric content uses tabular figures.
- Controls keep a minimum 40px target, visible keyboard focus and an explicit disabled state.

## Queue status

Every status includes its text label. The intended treatments are neutral for `WAITING`, blue for `CALLED`, amber for `SERVING`, green for `COMPLETED`, muted orange for `SKIPPED`, and red for `CANCELLED`. Use the shared semantic palette when adding status badges; do not make color the only indication.

## Component ownership

`packages/ui/src/components` contains reusable primitives, and `packages/ui/src/data-table` contains reusable table presentation. Keep queue rules, API calls and role decisions in the app feature modules. Add a shared primitive only when its behavior is genuinely presentational and reusable.
