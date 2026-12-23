# Repository guidance

## Match existing implementation patterns

- Before adding or changing a feature, inspect a nearby package that implements the same kind of API, including its handler, repository, service, and tests.
- Follow that package's file layout, naming, validation, error handling, and test conventions unless the change has a clear reason to differ.
- Add tests alongside the implementation when comparable packages have them, and review the final diff against those examples before finishing.
