# Upgrading API syncer group membership handling

This change makes DingTalk, WeCom, and Google Workspace memberships authoritative
for the users they synchronize. Membership changes, including removal of all
memberships, participate in the sync hash and are persisted to `User.Groups`.
Lark has no membership implementation yet and is excluded from this automatic
handling. Existing explicit `TableColumns` mappings keep their existing behavior.

Group IDs are normalized to `organization/name`, trimmed, sorted, and
deduplicated. The same representation is used for hashing and persistence. A
`Groups` mapping in `TableColumns` does not add another groups hash component,
even when marked `IsHashed`; API memberships are included exactly once.

## First synchronization after deployment

The hash input changes for DingTalk, WeCom, and Google Workspace. Existing users
will generally have different stored hashes and be updated individually on the
first successful synchronization, even when their upstream fields have not
changed. For a directory with N matched existing users, budget for approximately
N user lookups followed by N row updates, in addition to directory retrieval and
group synchronization. Other operations, such as avatar handling, can add work.

`IsReadOnly` prevents writes back to the upstream directory. It does not prevent
these updates to the Casdoor database. After a successful migration, unchanged
upstream data should not cause the same bulk rewrite on subsequent runs.

Deployment readiness depends on the actual directory size, database capacity,
and measured synchronization time. No production-volume benchmark accompanies
this fix; acceptable first-run cost must be verified in the target environment.

## Rollout validation

1. Run against a representative test directory first. Record user count, total
   synchronization duration, and database load. Account for a possible full
   rewrite when choosing the initial synchronization window.
2. Keep periodic synchronization enabled on the designated worker only, using
   `CASDOOR_SYNCER_ENABLED` for the other instances. This switch controls periodic
   scheduling; manually requested synchronizations can still run.
3. Check moved users, removed memberships, and users whose memberships are
   unchanged. Confirm that existing Lark memberships survive a normal user update.
4. Run synchronization again without upstream changes. Confirm that it finishes
   successfully without repeating the first-run bulk update.

Regression tests in `object/syncer_groups_test.go` use an in-memory SQLite
database and do not require an external database or directory service. They are
also included when running tests with `-tags skipCi`.
