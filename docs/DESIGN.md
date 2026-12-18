# GateWayX design rules

A calm, editorial developer tool. Neutral greys, one green accent, 60-30-10. Resume UI work from this file,
`docs/UI_BRIEF.md` (open checklist) and `PROGRESS.md`.

## Color (`frontend/src/index.css`, exposed as Tailwind colors)
60-30-10: `bg` is the 60% base (page, large areas); `surface` is the 30% secondary (cards, sidebar, header,
modals, table rows); `accent` is the 10% (primary buttons, active nav marker, links, focus rings, chart series 1,
the X in the wordmark). Dark mode is never pure black.

| Token (Tailwind) | Light | Dark | Use |
|---|---|---|---|
| `bg` | #F5F6F7 | #121416 | 60% base |
| `surface` / `surface-2` | #FFFFFF / #EEF0F2 | #1B1E22 / #24282D | 30% secondary / hover, chips, skeletons |
| `border` / `border-strong` | #E1E4E8 / #7E8690 | #2C3137 / #6B737D | decorative rules and card edges / input outlines and essential UI borders (>= 3:1) |
| `fg` | #16191D | #E8EAED | body text |
| `muted` (= `subtle`) | #5B636E | #9BA3AE | secondary text, axis labels |
| `accent` / `accent-hover` | #2E7D52 / #276B46 | #4CB07A / #5CC18A | 10% accent: fills, marks, rings, chart series 1 |
| `accent-text` | #226640 | #6CC896 | links and accent text |
| `accent-fg` | #FFFFFF | #0E1A13 | text on accent |
| `primary` / `primary-hover` / `primary-fg` | = accent / accent-hover / accent-fg | same | primary button (accent-filled); secondary stays outlined |
| `success` | #24706B | #6FBFB8 | teal, kept apart from the accent green |
| `warning` | #8A5A00 | #D9A845 | amber |
| `danger` / `danger-fg` | #B0302F / #FFFFFF | #E57373 / #121416 | red |
| `info` | #4A5868 | #A3B0BF | slate |
| `*-soft` | tinted fills | | badges, banners (status text sits on them) |
| `scrim` | ink 45% | near-black 60% | modal and drawer backdrop |
| `--chart-1..4`, `--chart-grid` | accent, slate, amber, red; soft grid | | Recharts via `var(...)`, tooltips use `surface`/`border`/`fg` |

Status is always shown with a label or icon, never color alone, so success and the accent can't be confused.

Contrast (WCAG, computed): every text token on `bg`, `surface` and `surface-2` is >= 4.5:1 in both themes
(lowest: light `muted` on `surface-2` 5.3). Status text on its `*-soft` fill, `accent-fg` on `accent` and
`accent-hover` (light 5.0 / 6.4, dark 6.6 / 8.0) and `danger-fg` on `danger` all pass 4.5:1. `border-strong`,
`accent` and chart series are >= 3:1 on all three backgrounds. `border` (1.2 to 1.4:1) is decorative only and
is never the sole boundary of an input.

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
- The accent as a large background or body text color (it fills primary buttons only).
- Sparkle, star, wand, bot, brain, rocket or lightning icons as decoration. Emoji as icons. Icons in circles repeated in a grid.
- A centered hero with a floating mockup. Fake stats, testimonials, logos or stock art. Hype words ("seamless", "supercharge", ...).
- Shadows on cards. Radius above 6px on controls.
- External requests from the landing page (no CDN fonts, images or scripts).
- A second component system: extend `components/ui`.
