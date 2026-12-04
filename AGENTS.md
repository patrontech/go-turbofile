# go-turbofile

The Turbofile parser, writer and resolver used by Turbopump (`patrontech/go-turbopump`) and Turboship. The README
documents the format and the API; keep it in step with the code.

## Principles

- **Simplicity first.** The format is deliberately small: whole-line comments only, one `@import` at most, imports
  from the same directory only, no expansion of any kind. Don't extend it without a ticket asking for it.
- **No logging and no consumer-specific wording.** Return errors, typed where a caller might branch on them, and let
  Turbopump or Turboship word and log them.
- **Everything parsed can be written.** A value that couldn't be written double-quoted is rejected when it's parsed
  or `Set`. Formatting is idempotent, and reading what was written gives the same file, apart from whitespace and
  quoting.
- No dependencies outside the standard library.

## Layout

- `turbofile.go`: the format: `File`, `Line`, `Parse`, `Format`, and editing.
- `dir.go`: files in a directory: `Name`, `Variants`, `Read`, `Write`, `Resolve`, `Values`.
- `errors.go`: the error types.

## Building and testing

```sh
gofmt -l .
go vet ./...
go test ./...
```
