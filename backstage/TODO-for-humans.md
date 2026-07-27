# TODO for humans

## Blocking decisions

### Telegram Poker MVP

The core scope is decided: No-Limit Texas Hold’em and four-card Pot-Limit Omaha High; single-table tournaments; tournament chips on every table; optional Sneat Coin entry; random robots; `/poker` inside `@SneatBot` and `/games`; private player cards; an optional live group table; cryptographic shuffling; and immutable per-hand audit records.

Reply in the current Codex task with the three numbered yes/no answers below. A “no” can include the preferred alternative.

1. **Coin payout — confirm zero-rake Sneat Coin tournaments: every human pays the same fixed entry, 2–3 player tables pay 100% to first place, and 4–6 player tables pay 70%/30% to first/second, with all human entries paid back out: yes/no.** Recommended: **yes**.
2. **Robot eligibility — confirm random robots are allowed only on free-play tables, while Sneat Coin tables require human players only: yes/no.** Recommended: **yes**. A house-backed robot winning human entry coins would otherwise require an explicit treasury and house-payout policy.
3. **Group topology — confirm the group table is optional: a table may start in a direct chat or a group; a bound group message mirrors public board/pot/stacks/actions and carries the join link; every human must open the bot’s private chat to see hole cards and act: yes/no.** Recommended: **yes**.

Unless changed, implementation defaults will be free-play and Sneat Coin entry choices in the lobby; Sneat Coin presets of 50/100/250/500; a 100-big-blind starting stack; blind increases by completed-hand count rather than wall time; a 45-second action timer; and timeout auto-check when legal otherwise fold.

## Founder-run items

_None._

## Review when convenient

_None._

## Standing watch

_None._
