# Provenance & licensing

## Design origin

Pocket Autopilot Cyber is an independent, minimal reimplementation of the **design and
functionality** described in the public README of
[cskwork/scopeweaver](https://github.com/cskwork/scopeweaver) (AGPL-3.0). The following
concepts are drawn from that design:

- the two-graph model (per-project asset graph + per-task exploration graph linked by anchors);
- the agent roles `goals`, `planner` (sole intent generator), and a `worker` pool that
  claims one intent at a time;
- the event-driven control loop that wakes the planner on graph write-backs and ends on
  `prove_goal`;
- scope rules with **block-overrides-allow** and fuzzy domain matching;
- a destructive-command / out-of-scope interception gate backed by human approval.

**No ScopeWeaver source code was copied.** This project is written from scratch in Go
(backend) and Kotlin/Jetpack Compose (Android), with a different interface model (a native
mobile client talking to a hosted backend) and a reduced feature set.

## License

ScopeWeaver is AGPL-3.0. Because this project reimplements the *described design* rather
than its code, it is not a derivative work of that source. **Choose and add an explicit
LICENSE for this repository before any public or network distribution.** If you later
incorporate any AGPL-licensed code, the AGPL's network-use obligations would apply.

## Authorized-use statement

This software performs active security testing. Use it only against systems you own or are
explicitly authorized to test (engagements, CTFs, isolated labs). The engine enforces a
mandatory per-task scope and routes destructive or out-of-scope actions to human approval,
but these controls do not relieve the operator of the responsibility to have authorization.
