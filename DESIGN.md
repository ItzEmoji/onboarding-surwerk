---
name: Surrwerk Tickets
description: Calm, dense ticket system in which orange marks what is open and green what is done
colors:
  ground: "#f3f4f6"
  surface: "#ffffff"
  text: "#1a1e26"
  text-soft: "#565d6b"
  line: "#dfe2e7"
  edge: "#7d8593"
  accent: "#ff7a1a"
  accent-hover: "#ff9445"
  on-accent: "#1f1206"
  accent-text: "#a84200"
  accent-line: "#d95a00"
  accent-tint: "#ffe6d5"
  on-accent-tint: "#7a3000"
  ground-dark: "#14161a"
  surface-dark: "#1c1f25"
  text-dark: "#e8eaee"
  accent-dark: "#ff8a33"
typography:
  headline:
    fontFamily: "Barlow, Segoe UI, sans-serif"
    fontSize: "1.625rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  title:
    fontFamily: "Barlow, Segoe UI, sans-serif"
    fontSize: "1.1875rem"
    fontWeight: 600
    lineHeight: 1.3
  body:
    fontFamily: "Barlow, Segoe UI, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.45
  label:
    fontFamily: "Barlow, Segoe UI, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 500
rounded:
  control: "5px"
  card: "8px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.control}"
    padding: "0.45rem 1.1rem"
    height: "2.75rem"
  button-primary-hover:
    backgroundColor: "{colors.accent-hover}"
  button:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.control}"
    height: "2.75rem"
  card:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.card}"
    padding: "1.25rem 1.5rem 1.5rem"
  nav-current:
    backgroundColor: "{colors.accent-tint}"
    textColor: "{colors.on-accent-tint}"
    rounded: "{rounded.control}"
---

# Design System: Surrwerk Tickets

## Overview

**Creative North Star: "High voltage"**

High-voltage cables in electric vehicles are orange, so that everyone sees at once which line is live. This design uses the same convention: neutral grey surfaces, and orange only for what is live, which is the current page, the main action and the steps that are open now. Green marks the way a process has already gone.

The interface is a tool that people use between other work. It is dense, calm and familiar: a top bar, a side navigation, lists that can be scanned, and one obvious action per page. Light and dark mode are equal; both are designed, neither is derived.

**Key Characteristics:**

- Neutral surfaces, one accent
- The process line as the recurring picture, from the small line in the list to the workflow graph
- Words and icons carry every state, colour supports them
- Compact rows, but controls of 44 px

## Colors

Cool neutrals with one orange. The values live in `internal/web/static/app.css` as custom properties named by purpose, each as `light-dark(light, dark)`.

### Primary

- **High-voltage orange** (`accent`): the fill of the main action and the logo. Its text is always dark (`on-accent`).
- **Line orange** (`accent-line`): the edge of open steps, dots and check boxes. Darker in light mode, to keep 3:1 against white.
- **Text orange** (`accent-text`): links. Reaches 4.5:1 on every surface.
- **Orange tint** (`accent-tint`): the current item in a navigation or a switch.

### Neutral

- **Ground** (`ground`): the page behind everything.
- **Surface** (`surface`): bars, cards, tables and fields.
- **Text** (`text`, `text-soft`): content, and labels or secondary information.
- **Line and edge** (`line`, `edge`): quiet separators, and borders of controls with at least 3:1.

### Status

Each status has a pair of background and text: open is the orange tint, `busy` violet, `good` green, `bad` red, `warn` yellow, `neutral` grey. `good-line` is the green for lines and edges.

### Named Rules

**The Live Line Rule.** Orange means live: current page, main action, open step. Green means done. Orange never decorates and never means a warning.

**The Two Signals Rule.** No state is shown by colour alone. A word or an icon always says the same.

## Typography

**Font:** Barlow (400, 500, 600, 700), stored locally, fallback Segoe UI. Its shapes come from road signs and vehicle plates. Digits have equal width, so that dates and numbers align.

### Hierarchy

- **Headline** (600, 1.625rem): the title of the page, once per page.
- **Title** (600, 1.1875rem): sections.
- **Body** (400, 1rem, 1.45): text, at most 70 characters per line. 500 for values, 600 for the link of a row.
- **Label** (500, 0.875rem): table heads, status, secondary lines. Sentence case, never capitals.

## Layout

- Top bar 3.5rem, side navigation 14.5rem, content fluid.
- Up to 64rem the navigation becomes a rail of 6.25rem with icon and label. Up to 44rem it moves to the bottom.
- From 112rem the base size grows to 112.5 % for projectors.
- Ticket and case pages: content on the left, details on the right (17 to 22rem).
- Administration: a second navigation with four groups. On narrow screens it folds into one row.

## Elevation & Depth

Flat. Depth comes from ground, surface and a 1px line. Only the user menu and the About window float, with `0 8px 24px`.
The window is a native `<dialog>`: it darkens the page behind it a little, fades in 180 ms (not at all with reduced motion) and returns the focus.

## Shapes

Controls 5px, cards 8px, status labels 4px. Circles belong to people and to steps of a process.

## Components

- **Buttons:** one primary per page. All others have a surface and an edge. Red is only for actions that cannot be undone.
- **Status label:** compact, coloured pair, always with the word.
- **"New":** outlined, to differ from status labels. It disappears once the person has opened the ticket in this browser.
- **Fields:** label above, help below, error with icon at the top of the form and a thick red edge at the field.
- **Read-only details:** no fields and no edges, with a lock and "read-only".
- **Workflow graph (signature):** the case page draws the process as boxes and lines. Green box and line for done, orange box for open, grey for planned, dashed for not needed, red for failed; each with icon and word. It can be dragged, scrolled and zoomed, and starts at the open steps. The green line travels to the open steps on the first visit, later only where something changed; pulses then flow towards the open steps until the person switches the animation off. The same steps exist as a list.
- **Process line:** the small version in the ticket list: green for before, orange ring for the ticket, grey for after.
- **Ticket page:** shows only what the person needs for this task. The process belongs to the case page.
- **Empty states:** dashed edge, a sentence on what happens next.
- **Focus:** 3px blue outline with 2px distance, the only blue line in the interface.

## Do's and Don'ts

### Do:

- **Do** use the custom properties; tests refuse colours and inline styles in templates.
- **Do** check every new pair in both modes: 4.5:1 for text, 3:1 for edges and icons.
- **Do** write due dates in words first ("in 3 days", "yesterday"), with the date below.
- **Do** keep print light, without navigation.

### Don't:

- **Don't** use orange for warnings or decoration.
- **Don't** add a second main action to a page.
- **Don't** use shadows for cards, or a coloured bar on one side of a box.
- **Don't** animate anything without a function. Hover takes 150 ms; only the workflow graph moves longer, because its motion shows the way of the process. Motion that does not end needs a switch. It plays by itself until the person switches "Animations" off in the account menu; other motion follows the system setting for reduced motion.
