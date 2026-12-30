# Judge rules

Use this inventory to locate a `yomihon check` finding by its `rule_id`.
`SourceRule` is the literal `source_rule` authority in the finding; the source
link names the Go file that constructs it.

## Judge rule inventory

| RuleID | SourceRule | Finding source file |
|---|---|---|
| `collision.alias` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `collision.name` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `course.disk_mismatch` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `course.disk_unlisted` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `course.entry_multi_target` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.entry_noncanonical` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.entry_outside_branch` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.local_orphan` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.nesting_too_deep` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_conflict` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_duplicate` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_invalid` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_misplaced` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_missing` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_nested_primary` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `course.role_on_entry` | `yomihon` | [`internal/judge/pathrules.go`](../internal/judge/pathrules.go) |
| `callout.title_markup` | `yomihon` | [`internal/judge/callout.go`](../internal/judge/callout.go) |
| `embed.block_missing` | `yomihon` | [`internal/judge/fragment.go`](../internal/judge/fragment.go) |
| `embed.section_missing` | `yomihon` | [`internal/judge/fragment.go`](../internal/judge/fragment.go) |
| `link.block_missing` | `yomihon` | [`internal/judge/fragment.go`](../internal/judge/fragment.go) |
| `link.broken` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `link.broken.image` | `yomihon` | [`internal/judge/image.go`](../internal/judge/image.go) |
| `link.broken.path` | `yomihon` | [`internal/judge/diskref.go`](../internal/judge/diskref.go) |
| `link.section_missing` | `yomihon` | [`internal/judge/fragment.go`](../internal/judge/fragment.go) |
| `link.title_not_alias` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `link.unused.definition` | `yomihon` | [`internal/judge/definition.go`](../internal/judge/definition.go) |
| `provenance.alias_resolved` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `provenance.unresolved` | `yomihon` | [`internal/judge/graphrules.go`](../internal/judge/graphrules.go) |
| `scan.skipped` | `yomihon` | [`internal/judge/skipped.go`](../internal/judge/skipped.go) |
| `scan.unreadable` | `yomihon` | [`internal/judge/unreadable.go`](../internal/judge/unreadable.go) |
| `schema.draft` | `yomihon` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.enum` | `vault-schema.toml` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.frontmatter` | `vault-schema.toml` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.language` | `vault-schema.toml` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.navigation_unavailable` | `vault-schema.toml` | [`internal/judge/navigation.go`](../internal/judge/navigation.go) |
| `schema.provenance` | `vault-schema.toml#rules` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.reference_nested_sequence` | `yomihon` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.required` | `vault-schema.toml` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.slug` | `vault-schema.toml#types` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.type_dependent` | `vault-schema.toml` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.unknown_key` | `vault-schema.toml` | [`internal/judge/schema.go`](../internal/judge/schema.go) |
| `schema.unmatched_knowledge_dir` | `vault-schema.toml#folders` | [`internal/judge/schema.go`](../internal/judge/schema.go) |

`provenance.unresolved` reads `based_on` and `related`; a note
that writes `related` is also `schema.unknown_key`, because the field is not
on the closed list.
`provenance.alias_resolved` reports a reader's thought whose `based_on` reaches
a note only through an alias.

`schema.reference_nested_sequence` reports once for each of those two fields
when an item in its list is itself a YAML list. YAML reads
`based_on: [[Note]]` as nested lists; write `based_on: ["[[Note]]"]` or
`based_on: ["Note"]` to quote the reference.

The course rules that
[`internal/judge/pathrules.go`](../internal/judge/pathrules.go) reports are
decided in
[`internal/sequence/sequence.go`](../internal/sequence/sequence.go), which
names their ids.

## Maintaining the inventory

When a rule, authority, or source file changes, reconcile this table with the
finding's construction path, the registry in
[`internal/judge/rules.go`](../internal/judge/rules.go), and the
[`JSONL goldens`](../internal/judge/testdata/golden).
Keep one row per distinct `(RuleID, SourceRule)` pair.
A new rule needs a fixture under `internal/judge/testdata/` that emits it
before its row can be added.

Nothing checks this table mechanically. A reviewer follows each finding's
construction path to confirm that the linked file owns it.
