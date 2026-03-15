# Launcher

## Rules

- Do not use deprecated Docker SDK methods. Always check for newer alternatives (e.g. use `ImageInspect` not `ImageInspectWithRaw`).
- Database schema changes must be done via Goose migrations in `store/migrations/`. Never modify the schema inline. Create a new sequential migration file (e.g. `00004_description.sql`) with `-- +goose Up` and `-- +goose Down` blocks.
