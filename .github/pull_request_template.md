<!-- Türkçe: https://github.com/s222-5/atlas-panel/blob/main/.github/pull_request_template.tr.md -->

## Problem and change

Describe the user-visible problem, why it matters and what this change does. Link the relevant issue, if any.

## Verification

List the exact checks you ran and their results. Separate passing checks, failures and checks not run. Explain environmental limits and identify existing failures.

For UI changes, include a screenshot or recording when useful. For Linux-specific behavior, identify the disposable test environment. Documentation-only changes may use targeted source and link review.

## Risks and compatibility

Describe any effect on permissions, filesystem behavior, stored data, audit/undo, public APIs or dependencies. Note remaining limitations and any recovery steps needed. Write “none identified” only after reviewing the diff.

## Contributor review

- [ ] I read `AGENTS.md` and the relevant source, tests and callers.
- [ ] I kept this change focused and reviewed the full diff, including AI-assisted changes.
- [ ] I documented what was and was not verified.
- [ ] I removed secrets and private server details from code, logs and attachments.
