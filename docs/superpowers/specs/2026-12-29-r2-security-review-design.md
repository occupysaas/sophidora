# R2: Security review

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Before 0.1.0 we know that nobody reads what they may not, and that text, files and exports from outside
do no harm.

## How

1. Read every query on pages and what belongs to them, all write operations, sign-in, files, imports and
   the drawing of pages.
2. Test it without trusting that reading: ask every operation of the contract as someone who lost access.
3. Fix what is found, or accept it and say so.

## What must be fixed before 0.1.0

Whatever shows, changes or destroys something that a person has no right to, and whatever leaves an
administrator without a way to stop someone. All of that is fixed. The maintainer can still move
anything from the list of what is accepted.

The result is in [the review](../../reviews/2026-12-29-security.md).
