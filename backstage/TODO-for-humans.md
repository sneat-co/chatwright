# TODO for humans

## Blocking decisions

### Telegram Poker MVP

Reply in the current Codex task with the seven numbered yes/no answers below. A “no” can include the preferred alternative.

1. **Variants — confirm No-Limit Texas Hold’em plus four-card Pot-Limit Omaha High (not Omaha Hi-Lo): yes/no.** Recommended: **yes**. Texas Hold’em rules: https://www.pokerstars.com/poker/learn/lesson/texas-holdem-rules/ · PLO rules: https://www.pokerstars.com/poker/learn/lesson/plo-rules/
2. **Session model — confirm a single-table Sit & Go tournament for MVP, not a cash table: yes/no.** Recommended: **yes**.
3. **Economy — confirm free play for MVP, with no Sneat Coin debit or payout: yes/no.** Recommended: **yes**. If no, Poker will use one fixed Sneat Coin entry debit before the tournament and one idempotent payout after it; all in-table bets remain tournament chips, never wallet operations.
4. **Seats and opponents — confirm 2–6 human players and no robot/AI seats in MVP: yes/no.** Recommended: **yes**.
5. **Telegram surface — confirm Poker lives inside `@SneatBot` through `/poker` and `/games`, with no dedicated bot initially: yes/no.** Recommended: **yes**.
6. **Chat topology — confirm one editable private Telegram card per player, with groups used only to launch/share invites and no public shared table card in MVP: yes/no.** Recommended: **yes**.
7. **Shuffle assurance — confirm cryptographic server-side shuffling plus immutable per-hand audit records in MVP, with multi-party seed commit/reveal deferred: yes/no.** Recommended: **yes** for free play; reconsider if anything purchasable or redeemable is at stake.

Unless changed, implementation defaults will be a 100-big-blind starting stack, blind increases by completed-hand count rather than wall time, a 45-second action timer, timeout auto-check when legal otherwise fold, winner-take-all for 2–3 players, and 70/30 payouts for 4–6 players.

## Founder-run items

_None._

## Review when convenient

_None._

## Standing watch

_None._
