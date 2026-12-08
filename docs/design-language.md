# Paradise design language

## Direction

Accepted as the working visual direction for v0.5; implementation still requires visual and accessibility review.

Paradise is a calm, capable environment for developers. The Eden-inspired garden gate frames leaves, a sunrise and an open path: growth, care and a place to begin. Use the canonical vector mark for the product; the generated concept is a visual reference, not an additional logo. No figures, religious iconography or Apple marks. Keep clear space of at least one sun diameter; do not stretch, recolor arbitrarily, add shadows, or place over busy backgrounds. Use the dark variant on dark surfaces. For 16px, check the simplified silhouette and use a monochrome mark if necessary.

## Principles

- Content first. One primary action per view; reveal advanced settings only when needed. Prefer recognizable controls and short action verbs.
- Calm by default. Use alignment, spacing and restrained hierarchy instead of boxes, heavy gradients, decoration or explanatory paragraphs. Status uses words and visual cues, never color alone.
- Keep context. Predictable navigation, project switcher, stable selected agent, meaningful breadcrumbs for deep views, preserved filters and keyboard focus.
- Design for everyone. Keyboard navigation, semantic HTML, visible focus, reduced motion, zoom/reflow, screen-reader announcements for asynchronous changes, accessible names, WCAG 2.2 AA contrast. Use labels, not placeholder-only forms. Verify manually as well as with automated tools.
- Use system typography; do not bundle proprietary Apple fonts. Use a monospace family only for code, IDs and precise tabular numbers. Keep motion brief and functional; respect reduced motion. Avoid mimicking proprietary interfaces.

## Foundations

`design/tokens.json` is canonical and `design/tokens.css` exposes the same roles for web use. Colors communicate meaning, not framework branding. Use evergreen for action, neutral surfaces for content, muted text for secondary information, distinct status roles and amber sparingly. Do not use decorative border colors as the sole control boundary. The checked text and control color pairs meet their specified contrast targets; full UI accessibility remains a release requirement.

## Core layout

Desktop: compact project navigation, main content area, optional details panel only when useful. Smaller screens: accessible collapsed navigation and stacked content. Use tables for comparable agent/release/run records, cards only when they communicate a coherent object, drawers for supplementary details, dialogs for consequential confirmation. A trace viewer shows timing and status at a glance, with raw payloads disclosed explicitly and subject to access policy.

## Reference journeys

1. Create a project or select an existing project, choose a framework template, configure only required settings, review deployment and see honest progress.
2. Agent detail: readiness, active revision, recent runs and primary actions; separate tabs for releases, run history, evaluations and settings.
3. Run detail: clear status and elapsed time, trace hierarchy, metrics and relevant errors; expose raw logs only on request.
4. Evaluate: select dataset and candidate, compare baseline scores and show evidence, not only a badge. Clearly distinguish incomplete, failed and passed evaluations.
5. Operator: present scope and consequence before changes to roles, policies, secrets, retention or deletion.

## Review

Verify light/dark, responsive layouts, keyboard and assistive technology, reduced motion, focus, status distinctions, and empty/loading/error/partial states. Human visual and task-flow review is required before #58 and portal issues are accepted. UI components must consume semantic tokens. The foundation is intentionally not a proprietary UI clone.

References: [Apple Design Principles](https://developer.apple.com/design/human-interface-guidelines/design-principles/), [Layout](https://developer.apple.com/design/human-interface-guidelines/layout), [Typography](https://developer.apple.com/design/human-interface-guidelines/typography), [Writing](https://developer.apple.com/design/human-interface-guidelines/writing), [WCAG 2.2](https://www.w3.org/TR/WCAG22/).

Open [the brand review sheet](../design/brand/review.html) from a checkout in a
browser. Inspect the 16, 24 and 48 px marks on both themes. Use the radio group
with a keyboard, switch the OS appearance with System selected, and repeat
with reduced motion. The `quality` browser suite uses this same sheet.
