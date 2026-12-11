# Product

<!-- impeccable:product-schema 1 -->

## Platform
web

## Users
Mixed groups who share costs. Friends split dinners, trips, and outings, usually on a phone while they're out. Housemates and couples track recurring shared bills, often on a laptop at home. Each member's job is to record what they paid, see who owes whom, and settle up without awkwardness.

## Product Purpose
PayUp tracks shared expenses inside a group and works out the balances. It exists to replace mental math and group-chat IOUs. Success means every member trusts the numbers and settles quickly.

## Operating Context
- Sign-in uses a magic link, and new members join a group through invite links.
- Members add expenses by hand or by scanning a receipt. Scanning produces a receipt draft that a member confirms before it is recorded.
- Groups have a currency, and expenses can carry extra charges and categories.
- Balances and settle-up are the core read. Public API docs are served at `/docs`.

## Capabilities and Constraints
- React SPA (Vite, Tailwind v4, shadcn/ui on Base UI) talking to a Go backend.
- Domain terms are defined in the repo's root CONTEXT.md and must be used as written there.
- Money amounts must always be exact and unambiguous. Playfulness never obscures a figure.

## Brand Commitments
- Name: **PayUp** (repo: go-pay-up-bro).
- Visual direction: the category standard, executed at Revolut / Wise craft level (chosen 2026-12-11). Conventions are embraced straight, with no ironic quirk.
- Voice: playful and casual, with "pay up, bro" energy: friendly nudges and cheeky empty states. Numbers, confirmations, and errors stay plain and precise.

## Accessibility & Inclusion
WCAG 2.2 AA: 44px touch targets on mobile, visible focus, respect for reduced motion, and status that never relies on color alone (owed/owes also carry a sign or label).
