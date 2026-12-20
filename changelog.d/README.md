# Changelog fragments

Add one kebab-case `.md` file here for each pull request or task with a user-visible change, instead of editing `CHANGELOG.md` directly.

## Format

Use only Keep a Changelog `###` headings (`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`) and single-line `- ` bullets:

```markdown
### Fixed

- Keep Home scrolled after closing Settings. (#12 by @alice)
```

## Rules

- Write one short sentence per bullet (≤120 characters excluding references), starting with a verb.
- State only the user-visible outcome; omit refactors, tests, tooling, CI, docs, internals and root causes.
- Prefix breaking changes with `Breaking:` under `### Changed` or `### Removed`.
- End bullets with issue/PR numbers and author credits when available, such as `(#12 by @alice)`.
- Group related changes for one capability into a single fragment.
- At release time, rewrite `CHANGELOG.md` from all fragments here under `## [<version>] - <date>` and delete the consumed files.
