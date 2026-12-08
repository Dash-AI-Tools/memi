---
name: Memi
description: The household's home screen. A self-hosted shared memory for AI agents and the people they work for.
colors:
  ground: "#111111"
  tile: "#1d1d1f"
  tile-raised: "#2a2a2d"
  line: "#333337"
  field-line: "#55555c"
  ink: "#f5f5f2"
  muted: "#a6a6ad"
  on-hue: "#111111"
  memi-pink: "#ff4f9a"
  memi-pink-deep: "#ff2d86"
  money-lime: "#c7f24a"
  time-blue: "#3d5afe"
  debt-orange: "#ff8a1f"
  memory-lavender: "#e2d8ff"
  pink-text: "#ff7ab3"
  lime-text: "#c7f24a"
  blue-text: "#93a5ff"
  orange-text: "#ffa557"
  lavender-text: "#cdbfff"
  danger: "#ff6b5e"
  danger-fill: "#ff5545"
  focus: "#ffffff"
  code-bg: "#0a0a0b"
  code-ink: "#e9e9e4"
  ground-light: "#e9e9ec"
  tile-light: "#ffffff"
  tile-raised-light: "#f2f2f4"
  line-light: "#dcdce1"
  field-line-light: "#8e8e96"
  ink-light: "#111111"
  muted-light: "#55555c"
  pink-text-light: "#c4135f"
  lime-text-light: "#4a6400"
  blue-text-light: "#2f4be0"
  orange-text-light: "#a84a00"
  lavender-text-light: "#5a3fc0"
  danger-light: "#c42a1c"
  danger-fill-light: "#d93020"
typography:
  display:
    fontFamily: "Rubik, system-ui, -apple-system, Segoe UI, Roboto, sans-serif"
    fontSize: "clamp(3rem, 1.6rem + 4.6vw, 6rem)"
    fontWeight: 900
    lineHeight: 0.92
    letterSpacing: "-0.035em"
  numeral:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "clamp(3rem, 2rem + 3vw, 5.25rem)"
    fontWeight: 900
    lineHeight: 0.9
    letterSpacing: "-0.04em"
    fontFeature: "tnum"
  metric:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "clamp(2.3rem, 1.6rem + 2.2vw, 3.6rem)"
    fontWeight: 900
    lineHeight: 0.95
    letterSpacing: "-0.035em"
    fontFeature: "tnum"
  headline:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "clamp(2rem, 1.4rem + 2.2vw, 3rem)"
    fontWeight: 900
    lineHeight: 1.1
    letterSpacing: "-0.03em"
  section-headline:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "clamp(2.1rem, 1.4rem + 2.4vw, 3.6rem)"
    fontWeight: 900
    lineHeight: 0.95
    letterSpacing: "-0.03em"
  title:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "1.35rem"
    fontWeight: 800
    lineHeight: 1.1
    letterSpacing: "-0.02em"
  tile-title:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "1.45rem"
    fontWeight: 800
    lineHeight: 1.1
    letterSpacing: "-0.025em"
  body:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "16px"
    fontWeight: 400
    lineHeight: 1.55
  label:
    fontFamily: "Rubik, system-ui, sans-serif"
    fontSize: "0.92rem"
    fontWeight: 600
    lineHeight: 1.3
  mono:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, Liberation Mono, monospace"
    fontSize: "0.86rem"
    fontWeight: 400
    lineHeight: 1.6
rounded:
  pill: "999px"
  tile: "22px"
  menu: "18px"
  inner: "14px"
  icon: "13px"
  field: "12px"
  bar: "8px"
spacing:
  sp-1: "4px"
  sp-2: "8px"
  sp-3: "12px"
  sp-4: "16px"
  sp-5: "20px"
  sp-6: "28px"
  sp-7: "48px"
  sp-8: "96px"
  gap: "12px"
  container-pad: "20px"
  container-pad-sm: "14px"
  tile-pad: "20px"
  tile-pad-sm: "16px"
  container-max: "1200px"
  form-max: "760px"
components:
  button-primary:
    backgroundColor: "{colors.memi-pink}"
    textColor: "{colors.on-hue}"
    rounded: "{rounded.pill}"
    padding: "0.5rem 1.15rem"
    height: "2.75rem"
  button-primary-hover:
    backgroundColor: "{colors.memi-pink-deep}"
    textColor: "{colors.on-hue}"
  button-secondary:
    backgroundColor: "{colors.tile-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.pill}"
    padding: "0.5rem 1.15rem"
    height: "2.75rem"
  button-ink:
    backgroundColor: "{colors.on-hue}"
    textColor: "#ffffff"
    rounded: "{rounded.pill}"
    padding: "0.7rem 1.6rem"
    height: "3.4rem"
  button-danger:
    backgroundColor: "transparent"
    textColor: "{colors.danger}"
    rounded: "{rounded.pill}"
    padding: "0.5rem 1.15rem"
  button-danger-hover:
    backgroundColor: "{colors.danger-fill}"
    textColor: "#ffffff"
  input:
    backgroundColor: "{colors.ground}"
    textColor: "{colors.ink}"
    rounded: "{rounded.field}"
    padding: "0.6rem 0.85rem"
    height: "2.9rem"
  tile:
    backgroundColor: "{colors.tile}"
    textColor: "{colors.ink}"
    rounded: "{rounded.tile}"
    padding: "{spacing.tile-pad}"
  tile-pink:
    backgroundColor: "{colors.memi-pink}"
    textColor: "{colors.on-hue}"
    rounded: "{rounded.tile}"
  tile-lime:
    backgroundColor: "{colors.money-lime}"
    textColor: "{colors.on-hue}"
    rounded: "{rounded.tile}"
  tile-blue:
    backgroundColor: "{colors.time-blue}"
    textColor: "#ffffff"
    rounded: "{rounded.tile}"
  tile-orange:
    backgroundColor: "{colors.debt-orange}"
    textColor: "{colors.on-hue}"
    rounded: "{rounded.tile}"
  tile-lavender:
    backgroundColor: "{colors.memory-lavender}"
    textColor: "{colors.on-hue}"
    rounded: "{rounded.tile}"
  chip:
    backgroundColor: "{colors.tile-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.pill}"
    padding: "0.35rem 0.8rem"
  badge:
    backgroundColor: "{colors.tile-raised}"
    textColor: "{colors.ink}"
    rounded: "{rounded.pill}"
    padding: "0.12rem 0.6rem"
  tabs-track:
    backgroundColor: "{colors.tile}"
    rounded: "{rounded.pill}"
    padding: "4px"
  tab-active:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.ground}"
    rounded: "{rounded.pill}"
    padding: "0.5rem 1.05rem"
  entry-icon:
    backgroundColor: "{colors.tile-raised}"
    rounded: "{rounded.icon}"
    size: "2.75rem"
  menu-panel:
    backgroundColor: "{colors.tile}"
    textColor: "{colors.ink}"
    rounded: "{rounded.menu}"
    padding: "0.45rem"
---

# Design System: Memi

## Overview

**Creative North Star: "The Home Screen"**

Memi is the household's home screen. The month is answered in big, saturated widget tiles, each a live number or list that an agent keeps current. The ground is near-black, the neutral tiles are graphite, and five owned hues each carry one fixed meaning, so a colour on screen always says what kind of thing it is before a word is read. Strip the content away and the system is still recognizable: a black ground holding a mosaic of rounded, saturated slabs of different sizes.

Density is calm, not sparse. Tiles sit on a 12px gutter and carry one idea each: a name, a huge tabular number, one sentence, and a signed source line ("Ana via Claude"). The signed-in app uses the same material: graphite cards, hue head slabs on dashboard views, hue chips on feed rows. Controls are pills; containers are 22px slabs; everything is flat. The system is dark-first, with a cool pale-gray light variant that keeps the same hues and swaps only neutrals and hue-as-text tones.

It rejects the white dev-tool page with a product screenshot, and the warm-cream notebook it replaced.

**Key Characteristics:**
- Near-black ground (light variant: cool pale gray), graphite tiles, five hues with fixed meanings.
- 22px rounded slabs and pill controls; flat at rest, one shadow reserved for menus.
- Rubik from 400 to 900; numerals heavy, tabular and large.
- The full-colour tile marks the current or primary thing; everything else is graphite.
- Authored SVG line icons or CSS-drawn chevrons; entry-type emoji are user data.

## Colors

A neutral near-black world with five loud, owned hues, each spoken only when it means something.

### Primary
- **Memi Pink** (memi-pink): Memi itself. The primary action pill, the "you are here" tile (current onboarding step, the landing hero, the first-memory win), the collection-switcher dot, text selection, focus rings on fields, and the auth slab. Hover deepens to **Pink Deep** (memi-pink-deep). As text on graphite it becomes pink-text (links, tags, the error-page code).

### Secondary (the meaning hues)
- **Money Lime** (money-lime): expenses, totals, anything counted in currency. Also the success flash.
- **Time Blue** (time-blue): events, reminders, tasks, upcoming. The only hue that takes white text.
- **Debt Orange** (debt-orange): debts, who owes whom, warnings.
- **Memory Lavender** (memory-lavender): notes, remembered counts, the "say it once" step, informational notices.

Each hue has a text tone (pink-text, lime-text, blue-text, orange-text, lavender-text) for use as type on graphite; in the light variant those tones darken to keep contrast on white tiles. Fills never change between modes.

### Neutral
- **Ground** (ground / ground-light): page background, empty-state wells, table wells, field background in dark mode.
- **Graphite Tile** (tile / tile-light): every card, the tabs track, menu panels, closed menu pills.
- **Raised Graphite** (tile-raised / tile-raised-light): secondary buttons, chips, badges, hover fills inside tiles.
- **Line** (line) and **Field Line** (field-line): hairline row dividers and 1.5px field borders.
- **Ink** (ink) and **Muted** (muted): primary and secondary text. **On Hue** (on-hue) is the near-black text on every hue fill except blue.
- **Danger** (danger / danger-fill): outlined destructive buttons and error alerts. Not a sixth hue; it never fills a tile.
- **Code** (code-bg, code-ink): snippet wells, darker than the ground in both modes.

### Named Rules
**The Fixed Meaning Rule.** Pink is Memi and the primary action, lime is money, blue is time, orange is debts, lavender is memory and notes. Built-in types map by meaning (expense lime, debt orange, event/reminder/task blue, goal pink, note lavender); a dashboard view takes a hue only when every type it filters shares one. Never pick a hue for decoration.

**The One Loud Tile Rule.** The full-colour tile marks the current or primary thing: the onboarding step you are on, the landing hero, the first memory saved. Completed steps return to graphite with a hue-text numeral; later steps are outlined only.

**The Hue Ink Rule.** Text on a hue fill is on-hue near-black, except on Time Blue, which takes white. On a pink slab the primary button inverts to an ink pill.

## Typography

**Display Font:** Rubik, self-hosted variable 300–900 (with system-ui, -apple-system, Segoe UI, Roboto, sans-serif)
**Body Font:** Rubik
**Label/Mono Font:** ui-monospace stack for code, tokens and snippets

**Character:** One rounded grotesque doing everything, from 400 body copy to 900 numerals. The weight range does the hierarchy work; the soft terminals echo the tile corners.

### Hierarchy
- **Display** (900, clamp 3–6rem, 0.92): the landing hero headline only, max 11ch.
- **Numeral** (900, clamp 3–5.25rem, 0.9, tabular): the big number on a widget tile, the onboarding step numbers, the error code. A unit suffix sits at half size, 700.
- **Metric** (900, clamp 2.3–3.6rem, 0.95, tabular): dashboard metric views and list/table view counts.
- **Headline** (900, clamp 2–3rem, 1.1): page h1 in the app; auth h1 runs larger on its slab.
- **Section Headline** (900, clamp 2.1–3.6rem, 0.95): landing section heads and the closing call.
- **Title** (800, 1.35rem) and **Tile Title** (800, 1.45rem): card h2 and tile h3.
- **Body** (400, 16px, 1.55; 15.5px under 480px): running text, prose capped at 70ch.
- **Label** (600, 0.92rem): field labels, widget names, step captions, byline rows.

### Named Rules
**The Tracking Floor Rule.** Display and headline text tracks no tighter than -0.035em and carries positive word-spacing (+0.06em to +0.08em). Only numerals go to -0.04em.

**The Heavy Numbers Rule.** Every count, amount and total is weight 800–900 with tabular figures. Amounts in feed rows sit right-aligned at 800.

## Layout

Spacing follows one 4px-based scale: 4, 8, 12, 16, 20, 28, 48 and 96px (`--sp-1` to `--sp-8`). Every margin, padding and gap uses a step; tight groups take 4–12px, groups inside a tile 16–20px, sections 28px in the app and 96px on the landing. Tiles sit on a single 12px gap and carry 20px of padding (16px on phones).

A container of 1200px max with 20px side padding (14px under 480px). Pages use the full container. The feed puts entries in the main column with search and filters in a sticky 22rem side column (folded into a pill above the list under 960px). Settings and API tokens split into two columns (the form beside the lists), stacking under 960px. Only single-form and single-record pages (entry, entry form, type and dashboard editors, account, new collection, type picker) cap their content at 720px, keeping the shell's left edge. Page headers put actions on the title's first line, not the subtitle's. The landing first viewport is a 4-column, 2-row mosaic filling the viewport (min 34rem, max 46rem): the hero spans 2×2 and four hue tiles fill the rest. Below it, sections use a 6-column bento with 2-, 3-, 4- and full-span tiles at a 15rem minimum height. Dashboards are a 2-column grid of view tiles with full-width and half-width views. The onboarding guide is three equal step tiles over a working panel.

Breakpoints: at 960px the mosaic goes to 2 columns (hero full-width) and the bento to 2; at 720px dashboards, steps, field rows and key-value grids go to one column and the public nav hides; at 560px the bento goes to one column and feed amounts drop under the title; at 480px body type, container padding, tile padding and tile radius (20px) tighten, the app bar hides the wordmark so the logo, switcher and account fit one row, the collection tabs stretch across the width, and large buttons go full width; at 430px the landing example tiles turn sideways (number left, story right). Under 720px every control and tab is at least 44px tall.

Tiles never move after load. Motion is short ease-out (0.16s, cubic-bezier(.2,.8,.2,1)) on colour changes, a 0.97 press scale on buttons, a small pop-in on menus, and one widget refresh: numbers marked for it count up once from 0 to the value already in the HTML (1.1s, exponential ease-out). The waiting state on the onboarding guide pulses a dot. All of it is off under reduced motion, and nothing depends on JavaScript to show its final state.

## Elevation & Depth

Flat. Depth comes from tone, not shadow: the ground sits below graphite tiles, raised graphite sits on tiles, and wells (empty states, tables, code, secrets, onboarding clients) drop back to the ground or darker. Outlines are inset 1.5px rings, used for "later" steps, flat cards and danger buttons.

### Shadow Vocabulary
- **Pop** (`box-shadow: 0 10px 30px rgb(0 0 0 / 45%), 0 2px 6px rgb(0 0 0 / 35%)`; light: `0 10px 30px rgb(20 20 30 / 16%), 0 2px 6px rgb(20 20 30 / 10%)`): dropdown menu panels only.

### Named Rules
**The One Shadow Rule.** Tiles, cards, buttons and chips never cast shadows. The pop shadow exists only on floating menus.

## Shapes

Continuous rounded slabs everywhere. Tiles and step cards are 22px (20px on phones); menu panels 18px; inner wells, notices and snippets 14px; entry-type icon squares 13px (16px at hero size); fields 12px; bar tracks 8px. Every control (buttons, chips, badges, tabs, menu summaries, client options) is a full pill. Chat bubbles are 18px with one 6px tail corner. Dashboard list and table views carry their hue as a head slab: the top of the tile filled, square at the bottom edge, holding the title and a big count. Chevrons are CSS-drawn (two borders rotated 45°).

## Components

### Buttons
Confident pills that change colour, never lift.
- **Shape:** full pill (999px), min-height 2.75rem; small 2.25rem; large 3.4rem.
- **Primary:** Memi Pink with on-hue text at 700; hover Pink Deep.
- **Secondary:** raised graphite with ink text at 600; hover mixes 20% ink in.
- **Ink:** near-black with white text; the primary action when the button sits on a pink slab (landing hero, auth card, first-memory tile).
- **Line:** transparent with a 2px inset ring in currentColor; the secondary action on hue tiles.
- **Danger:** transparent with a 1.5px danger ring; hover fills danger with white text.
- **Ghost / Link:** transparent pill; link is pink-text underlined.
- **Focus / Press:** 3px solid focus outline offset 2px; press scales to 0.97.

### Chips and Badges
- **Style:** pills on raised graphite with ink text, or on a hue fill with hue ink when the chip names a type. Badges are smaller (0.78rem, 600).
- **State:** a pink badge marks an active filter ("on") or the owner role.

### Cards / Containers
- **Corner Style:** 22px tile radius.
- **Background:** graphite tile, or a hue fill when the tile is the primary or current thing.
- **Shadow Strategy:** none (see Elevation & Depth).
- **Border:** none; flat cards use a 1.5px inset line ring.
- **Internal Padding:** 20px (16px on phones) for every app tile and step; landing tiles clamp 16–28px. A tile's last child carries no bottom margin.

### Inputs / Fields
- **Style:** ground-coloured field with a 1.5px field-line border and 12px radius, min-height 2.9rem. Selects draw their chevron with gradients.
- **Focus:** 3px Memi Pink outline and pink border.
- **Error / Disabled:** 2px danger border with a bold danger message below; disabled controls drop to 45% opacity. On the pink auth slab, fields go white with near-black borders and errors sit in a white tag.

### Navigation
- **App shell:** a sticky, blurred, translucent-ground top bar (one row, 68px) with the logo, a collection switcher pill (pink dot, CSS chevron) and an account menu pill. Under it, and scrolling away with the page, collection sections are a segmented control: a graphite pill track whose active tab inverts to ink with ground text. Pages outside a collection show a "Back to" crumb to the personal collection.
- **Crumbs and pager:** muted 600 links with a border-drawn chevron; no arrow characters.
- **Destructive actions:** Delete lives in a "More" menu next to Edit, never as an equal button beside it.
- **Public header:** logo, muted pill links that fill graphite on hover, Sign in ghost pill and Create your memory primary pill. Links hide under 960px so the bar stays one row.
- **Search and filter:** on the feed at desktop, an open side tile (2-column grid, search full width, From/To side by side). Elsewhere and on narrow screens, a graphite pill that opens into a tile with a 4-column grid where search spans two (2 columns under 720px).
- **Menus:** graphite panel, 18px radius, the pop shadow, 12px-radius rows that fill raised graphite on hover.

### Widget Tile (signature)
The landing mosaic unit: a hue fill, a widget name at 600 with an authored SVG line icon (24 viewBox, stroke 2.2, round caps and joins), a numeral that counts up once, one sentence, and a signed source line with a round initial avatar. Synthetic data is labeled as an example household.

### Dashboard View
A graphite tile in the 2-column dashboard grid. Only metric views fill with the view's hue: the number is the answer, so it is the loud tile. List, table and breakdown views stay graphite with a small hue square before the title; lists and tables set their count in the hue's text colour (muted and smaller at zero). Breakdowns draw thick rounded bars (1.6rem) in the view's hue on a ground track. Empty views size a 16% hue-tinted well to their text, say it fills in when someone saves an entry or tells an agent (with an example sentence), and link "Add one" for editors.

In the editor each view folds to one line (title, kind, width); only the fields its kind uses are shown, entry types are a grid of pills, and a failed save lists the views to fix with links that open them.

### Feed Row
A hairline-divided row: a 2.75rem rounded square in the type's hue (neutral graphite for custom types) holding the type's emoji, a 700 title, a meta line with the type badge and date, pink-text hashtags, a muted "by Ana via Claude" byline, and money right-aligned at 800 tabular. Under 560px the amount drops below, aligned to the title.

### Notes and Assignees
An entry page carries a Notes tile between details and attachments: hairline-divided notes, each with a bold "Ana via Claude" byline, a muted time and a ghost Delete for its author or an owner, then plain text; an "Add a note" form closes the tile. Assignees show as raised pills in the details list (agents with a small robot line icon and "Ana's agent" in muted text). In the entry form, "Assigned to" is a wrap of pill checkboxes (people, then agents) that invert to ink when checked. Feed rows add "assigned to Luis, Cursor · 3 notes" to the byline.

### Onboarding Guide
Three step tiles. The current step fills with its hue and carries aria-current; done steps stay graphite with a hue-text drawn check; later steps are outlined. Below, a working panel with client pills (checked inverts to ink), collapsible client instructions, copyable snippets and prompts, and a pulsing waiting line that moves on by itself (polls every 4s for about 15 minutes; a Check again link without JavaScript).

## Do's and Don'ts

### Do:
- **Do** assign hues by meaning only: pink Memi and primary action, lime money, blue time, orange debts, lavender memory and notes.
- **Do** mark the current or primary thing with the one full-colour tile and leave the rest graphite.
- **Do** use 22px slabs for containers and full pills for every control.
- **Do** set counts and amounts in Rubik 800–900 with tabular figures, right-aligned in rows.
- **Do** keep display tracking at -0.035em or looser with positive word-spacing; -0.04em on numerals only.
- **Do** draw UI icons as inline SVG line icons (stroke about 2.2, round caps and joins) or CSS chevrons.
- **Do** give every empty state a concrete sentence the user can tell an agent, and a way to connect one.
- **Do** keep final values in the HTML so motion is decoration, and turn all of it off under reduced motion.

### Don't:
- **Don't** add shadows to tiles, cards, buttons or chips; the pop shadow is for menus only.
- **Don't** use a hue for decoration, or put two meanings on one hue.
- **Don't** put eyebrow or kicker labels above headings.
- **Don't** use unicode glyphs or icon fonts for UI icons; emoji appear only as user-chosen entry-type icons.
- **Don't** use white text on any hue except Time Blue.
- **Don't** load fonts from a CDN; Rubik is self-hosted under the strict CSP.
