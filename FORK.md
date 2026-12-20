# What this fork changes

This is [dave-go](https://github.com/thomas-vilte/dave-go) at upstream's main
commit `ce6a73c` (18 December 2026: v0.6.0 plus upstream's fixes for the send
key once a new group's epoch activates, and per-event MLS log lines moved to
Debug), built against [mls-go](https://github.com/thomas-vilte/mls-go)
v1.8.0 as upstream is. dave-go is Apache 2.0 (`LICENSE`); the `Fork:` notes
are the notices of change it asks for. `UPSTREAM` records the versions.
The module path is unchanged (`github.com/thomas-vilte/dave-go`), so a
program switches with a `replace` line:

```
replace github.com/thomas-vilte/dave-go => github.com/vperked/dave-go <version>
```

Every change is listed here. Files added by the fork start with `fork_`;
changed spots in upstream files say `Fork:`. The rest is byte for byte
upstream. In git, the fork is the `master` branch, which has upstream's
history in it; upstream updates are `git merge upstream/main`.
`sh forkcheck/check.sh` checks the markers and runs the tests.

## Joining a call that's already encrypted

Upstream issue: [#67](https://github.com/thomas-vilte/dave-go/issues/67).

DAVE names every channel's MLS group after the channel (its ID as 8 bytes,
big-endian). When the session gets the external sender package (op 25), it
makes a group of its own under that ID, in case it's the first member. When
the call already has members, Discord then sends a Welcome (op 30) to the
call's group, which has the same ID. Since mls-go v1.7.0, joining a group
whose ID the client already holds fails with `mls.ErrGroupExists`, as RFC
9420 §12.4.3 asks. Upstream then fails the Welcome, sends
invalid_commit_welcome (op 31), goes degraded, resets and waits for
Discord's second Welcome, about 75 ms later. A bot sees an error in its log
every time it joins such a channel.

The fork joins the first Welcome:

- **`session/mls.go`** (`joinPendingWelcomeLocked`, marked `Fork:`): when the
  join fails with `mls.ErrGroupExists`, the session drops its own group and
  joins again, once.
- **`session/fork_welcome.go`** (`dropOwnGroupLocked`): drops the session's
  group (its `groupID`, else the channel's ID) with mls-go's `LeaveGroup`,
  which forgets the group's state and leaf keys and returns a self-remove
  proposal that's thrown away (the group was never the call's). mls-go has
  no call that only forgets a group. The pending key packages, which the
  Welcome is encrypted to, and the client's signature key stay, and the
  active epoch keeps working: its keys were derived when it was built. If
  nothing can be dropped, the Welcome fails as upstream's does.
- **`session/state.go`** (`Stats.OwnGroupsReplaced`, marked `Fork:`): counts
  the Welcomes joined this way, out of `WelcomesJoined`.

This covers both paths in the issue: the session's own group untouched
since op 25, and the one it has committed proposals in (after the
rollback to its pre-commit state, which keeps the group).

Tests (`session/fork_welcome_test.go`) build the peer's group with the
channel's ID, as Discord does (upstream's helper uses `"12345678"`, which
never collides), and check that the session joins at the first try: no
failed Welcome, no op 31, no recovery, never degraded, in the peer's epoch,
with the same epoch authenticator as the peer. Both fail on upstream with
the error above.

Drop this change once upstream joins such a Welcome itself (for example
through an mls-go call that discards a group, as the issue suggests).
