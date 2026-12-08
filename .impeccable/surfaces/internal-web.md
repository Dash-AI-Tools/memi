---
version: 1
slug: "internal-web"
primary_target: "internal/web"
related_targets: []
---

# Surface brief: internal/web (Memi web: landing, auth, signed-in app)

## Scope and mode
- Landing (`/`): Persuade. Visitor: the installer (technical self-hoster) deciding whether Memi is worth running; secondary: a household member who was sent the link.
- Auth (`/login`, `/signup`, `/invite/*`): Operate, short tasks.
- Signed-in app (`/app/...`: feed, entry, entry form, dashboards, types, settings, tokens, account): Operate. User: the household member and the installer, checking the month on a phone or laptop in the evening.
- Redesign requested 2026-12-07: everything in one pass; nothing visual kept (logo, colors and copy may change; product facts and behavior stay). Problems to beat: generic AI-default look, not memorable, app feels flat and hard to scan.

## Direction contract
THESIS: Memi is the household's home screen: the month answered in big, saturated widget tiles, each a live number or list an agent keeps current. It refuses the category default of a white dev-tool page with a screenshot, and the warm-cream notebook it replaces.
OWN-WORLD: Near-black ground (light variant: cool pale gray), graphite neutral tiles, and five owned widget hues with fixed meanings: pink (Memi itself, primary action), lime (money), blue (time: events, reminders, upcoming), orange (debts, who owes whom), lavender (memory, notes, counts). Tiles are 22px continuous-corner slabs, flat, no shadows; Rubik 400–900 with huge tabular numerals; pills for controls. Recognizable with content removed: black ground, a mosaic of saturated rounded slabs of different sizes.
STORY: The installer sees a real household's month (Ana and Luis, synthetic, labeled) answered at a glance, understands agents write it and every entry is signed, believes it runs on their own server, and either creates an account or copies the self-host command. The household member sees the same tiles in the app and reads the month without training.
FIRST VIEWPORT: Landing at 1440×900: slim top bar (logo, How it works, Self-host, Sign in, Create your memory pill). Below, a home-screen mosaic filling the viewport: the large pink tile (left, two rows tall) carries the headline in Rubik 900 and the primary Create your memory button; around it four live tiles: lime Spent this month, blue Coming up (next reminder), orange Who owes whom, lavender Remembered (entries and agents), each with a big number and a signed source line ("Ana via Claude"). A small "Example household" label marks the data as synthetic.
FORM: Home Screen Widgets, position 1 on the third-round ordered list (Impeccable's pick; user chose it over the rolled Line Diagram). seed:eb28006b1f5b82d7. Signature interaction: widget refresh, numbers count up once from the visible final layout on first paint (off under reduced motion). Motion grammar: short spring-free ease-out, tiles never move after load.
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

## Constraints
- Server-rendered Go html/template, works without JS, strict CSP (self-hosted Rubik only, no CDN, no inline scripts).
- English now, Spanish required: no text in images, room for longer strings.
- Demonstration data on the landing is synthetic and labeled; no invented users, testimonials or numbers about Memi itself.
- Entry type icons are user data (emoji) and stay; UI icons are drawn SVG.

## Open decisions
- Per-type hue for custom types: default types map to the owned hues by meaning; custom types hash onto the five hues.
