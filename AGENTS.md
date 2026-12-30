# Engineering Guidelines

## Before making changes

- Read the relevant implementation, its callers, and nearby tests. Check recent changes for similar work before introducing a new pattern.
- Identify the behavior that should change and the behavior that must stay compatible.
- Keep the diff focused. Preserve existing work and leave unrelated refactoring, formatting, and dependency upgrades out of the change.

## Code style and design

- Follow the surrounding code’s naming, structure, and formatting conventions. Use the existing formatter and linter.
- Choose names that describe intent. Use comments to explain constraints, trade-offs, or surprising behavior.
- Keep functions focused. Handle invalid input and errors early to keep the normal path easy to follow.
- Separate input parsing, business rules, and external I/O. Pass dependencies explicitly so core logic can be tested in isolation.
- Reuse existing helpers and libraries when they fit. Introduce an abstraction when it simplifies real use cases.
- Preserve public interfaces, serialized formats, and defaults unless the change requires a compatibility break. Update affected callers and document the migration.

## Configuration and secrets

- Resolve command-line arguments, environment variables, configuration files, and defaults at the application entry point or in a dedicated configuration layer.
- Pass validated, typed values to downstream components. Keep direct environment reads and configuration framework calls out of business logic.
- Define precedence in one place. Document how missing, empty, and invalid values differ. Reject invalid explicit values when a silent fallback could change the intended behavior.
- Keep secrets out of source control, examples, logs, error messages, command help, and test output. Use placeholders or temporary test credentials.

## Errors and resource management

- Add enough context to identify the failed operation. Preserve the underlying cause when safe and avoid logging the same failure at multiple layers.
- Release resources on success, failure, and cancellation. Make ownership clear when passing resources between components.
- Set appropriate timeouts for external calls. Bound retries and account for duplicate side effects before retrying writes.

## Testing and delivery

- Test observable behavior. Cover the normal path, relevant boundary cases, and failures. For bug fixes, add a regression test that reproduces the original issue.
- Isolate tests from live services and shared state. Restore any configuration or temporary resources a test changes.
- Run focused tests first, then broaden verification according to the impact of the change. Review the final diff for unintended edits and sensitive data.
- Update user-facing documentation and supported translations together when behavior changes. Keep examples consistent with the implementation.
- Follow the repository’s commit style. Describe the change and call out compatibility implications. Report what was verified and any checks that remain unrun.
