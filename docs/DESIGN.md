# GateWayX design rules ("paper and ink")

A calm, editorial developer tool. Warm paper, black ink, one vermilion accent. Resume UI work from this file,
`docs/UI_BRIEF.md` (open checklist) and `PROGRESS.md`.

## Tokens (`frontend/src/index.css`, exposed as Tailwind colors)
| Token (Tailwind) | Light | Dark | Use |
|---|---|---|---|
| `bg` | #F6F3EC | #171511 | page (paper / warm charcoal, never pure black) |
| `surface` / `surface-2` | #FFFDF8 / #EFEBE1 | #1F1C17 / #27231D | cards, inputs / hover, chips, skeletons |
| `border` / `border-strong` | #DDD7C9 / #968E7C | #34302A / #776F60 | rules and cards / input outlines (>= 3:1) |
| `fg` | #1B1A17 | #ECE7DA | ink text |
| `muted` (= `subtle`) | #6B665C | #A39D8E | secondary text |
| `accent` | #D6471F | #F06A3E | logo X, focus ring, active nav marker, small marks, chart series 1. Not for body text |
| `accent-text` | #B33A16 | #F27F58 | links and accent text (>= 4.5:1) |
| `primary` / `primary-fg` | ink / paper | paper / charcoal | primary button fill |
| `success` | #44702F | #8DB878 | moss (light value darkened from #4C7A3A for contrast) |
| `warning` | #835F07 | #E0B84A | ochre text (light darkened from #B98A12; raw ochre is `--chart-3`) |
| `danger` | #A3262A | #E06C6F | wine |
| `info` | #4F5B66 | #A6B1BB | slate |
| `*-soft` | tinted fills behind status text | | badges, banners |
| `--chart-1..4`, `--chart-grid` | accent, ink, ochre, wine; soft grid | | Recharts via `var(...)` |

Contrast (WCAG, computed): every text token on `bg`, `surface` and `surface-2` is >= 4.5:1 in both themes
(lowest: light `success` on `surface-2` 4.6, light `accent-text` on `surface-2` 5.0). Status text on its `*-soft`
fill is >= 4.8. Raw `accent` on paper is 3.96 to 4.3, so it is never used for text.

Radius: controls 6px (`rounded-md`), chips 4px (`rounded-sm`), modals 8px. `rounded-full` only for dots,
avatars and the switch. Shadows: none on cards; `shadow-md` for menus, `shadow-lg` for modals and the slide-over.

## Type
- Display: Fraunces variable (`font-display`): page titles, landing headlines, the wordmark. Weight 500 to 600.
- UI: IBM Plex Sans 400/500/600 (default `font-sans`), 14px base.
- Code: IBM Plex Mono 400/500 (`font-mono`) for keys, URLs, paths, IDs, code, table headers and section labels.
- `.num` gives tabular figures for stats. `.eyebrow` is the small mono uppercase label, like "01 / How it works".
- Fonts are self-hosted through fontsource, latin subset only. Fraunces gets a hand-written `@font-face` because the package ships no latin-only CSS.

## Components (`frontend/src/components/ui`, import from `./ui`)
Button (primary, secondary, ghost, danger; `loading`, `icon`, sizes md/sm/icon) and `buttonClass()` for links styled
as buttons · Field + Input + Select + Switch · Badge (tones) · Card, CardHeader · Table/Th/Td (scrolls inside itself) ·
Tabs (segmented, arrow keys) · TabBar + `tabLinkClass` (URL tabs with an accent underline) · Stat · Modal (focus trap,
Esc, bottom sheet under `sm`) · ConfirmDialog · SecretDialog (one-time secret) · Menu · Tooltip · Toast (`useToast`) ·
Skeleton · EmptyState · ErrorState · PageHeader (eyebrow plus Fraunces title) · CopyButton (shows "Copied") ·
CodeBlock (mono, copy, optional tabs such as curl and JavaScript) · `useTheme`.
Feature components (`frontend/src/components`): RouteForm (+ BreakerBadge, RouteStatus, PathChip), KeyManager (key list,
create, revoke, one-time key), LogList (+ StatusChip, MethodTag, StreamControls), RouteLogs, RouteOverview (lazy, recharts),
TestPanel, charts (TrafficChart, TrafficTotals), Onboarding (GettingStartedSteps, OnboardingCard). Logic lives in `src/lib`
(chart, logs, routeActions, onboarding, testRequest).
Logo: `components/Logo.tsx` (`variant="mark" | "full"`, `size`; ink parts use currentColor, the X uses `--accent`).
Brand files: `frontend/public/favicon.svg` (follows the OS theme), `docs/brand/logo.svg`, `docs/brand/logo-mark.svg`.

## Routing
`/` landing, `/login`, `/signup` (public; a logged-in visitor goes to `/app`). `/app` overview, `/app/getting-started`,
`/app/routes`, `/app/routes/:id/:tab` (tabs: overview, keys, logs, test), `/app/keys`, `/app/logs`. Everything else is a 404.
Dashboard pages are lazy-loaded, and recharts loads only with Overview. A 401 redirects to /login only under `/app`.

## Do
- Use 1px rules and borders to separate content, and generous, consistent spacing (sections `py-16 sm:py-24`, cards `p-4`).
- Number section labels in mono ("02 / What's inside"). Vary section layouts.
- Write plain, specific copy in a human voice. Say what the product does and does not do.
- Show status with text or an icon as well as color (a Badge with a label, an icon in an ErrorState).
- Use lucide icons at 1.5 stroke, small (16 to 20px), and only where they carry meaning.
- Keep transitions at 150 to 200ms. Reduced motion is handled globally in index.css.
- Give touch targets at least 40px (`min-h-10`, `size-10`), keep focus visible (accent outline), label every input.
- Show raw keys and upstream secrets once, in SecretDialog, and keep them in component state only.

## Don't
- Purple, indigo or blue brand colors. Gradients of any kind. Blur, glass, glows or orbs.
- The accent as a button fill, large background or body text color.
- Sparkle, star, wand, bot, brain, rocket or lightning icons as decoration. Emoji as icons. Icons in circles repeated in a grid.
- A centered hero with a floating mockup. Fake stats, testimonials, logos or stock art. Hype words ("seamless", "supercharge", ...).
- Shadows on cards. Radius above 6px on controls.
- External requests from the landing page (no CDN fonts, images or scripts).
- A second component system: extend `components/ui`.
