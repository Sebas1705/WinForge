# Launcher window layout settings

Status: draft, waiting for the owner's approval. Date: 2026-12-10. Extends `2026-12-10-app-hub-design.md`.

## Intent

The launcher window has one fixed shape. The person should be able to fit it to their screen and taste.

## Approaches

1. **Chosen:** a few independent settings. Covers the usual wishes with little to build and test.
2. Selectable layouts (top groups, side groups, everything at once). More views to keep working. Not now.
3. A drag-and-drop board. Needs an editor and its own storage. Not now.

## Settings

In a "Window" section of the Launcher page, saved with the launcher settings and applied the next time the window opens.

| Setting | Choices | Default |
| --- | --- | --- |
| Window size | Small 640x480, Medium 900x600, Large 1280x660 | Small (today's) |
| Icon size | Small 32, Medium 40, Large 48 | Small (today's) |
| Columns | Automatic, or 3 to 10 | Automatic |
| Show app names | on, off | on |
| Show bottom bar | on, off | on |

- A window larger than the monitor's work area is reduced to fit.
- With names off, each icon keeps its name as tooltip and accessible name.
- With the bottom bar off, refresh still happens on each opening; importing and "to catalog" remain on the Launcher page.
- A fixed column count that does not fit the width scrolls nothing sideways: as many columns as fit are shown.
- Icons are extracted at 48 px so that large ones are sharp; the icon cache is rebuilt once.
- Unknown or damaged values fall back to the default.

## Non-goals

Moving or resizing groups, free window resizing, per-group settings, themes.

## Verification

Frontend tests for each setting in both languages, Go tests for loading old and invalid settings and for the size clamp.
By hand: each size on screens with different scaling.
