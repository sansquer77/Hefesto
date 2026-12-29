# Hefesto visual identity

## Brand assets

- Product name: **Hefesto**.
- Primary emblem: `web/public/hefesto-logo.gif`, used in the dashboard and authentication pages.
- PNG fallback: `web/public/logo.png`, converted from the supplied Hefesto logo artwork.
- SVG compatibility asset: `web/public/logo.svg`.
- Browser/app icons: `web/src/app/icon.png` and `web/src/app/favicon.ico`.

Use the supplied mark without recoloring, applying CSS filters, cropping, or stretching it. Preserve its 16:9 aspect ratio in the interface. The artwork's black background and orange emblem are part of the asset, not new interface theme tokens.

## Interface styling

Use the semantic CSS variables and existing components in `web/src/app/globals.css`. Keep the current themes, typography, spacing, and component shapes; the logo replacement does not authorize changing those defaults. Any future change to the default theme, logo, or default font must update this document in the same change.
