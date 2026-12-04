# go-turbofile

A Go module for reading, writing and resolving Turbofiles, the settings files of Leap Event Technology's KIBI and
KIBA apps. Turbopump and Turboship use it.

```go
import "github.com/patrontech/go-turbofile"
```

## Turbofiles

A Turbofile is a list of lines. Each line is one of these:

- blank;
- a `#` comment, which takes the whole line;
- a `key=value` assignment;
- `@import <variant>`.

```sh
# Settings every variant shares come from Turbofile@shared.
@import shared

project="apprevampqa-2024"
environment="preprod"
```

- A directory can hold a plain `Turbofile` and any number of variants, `Turbofile@<variant>`. A variant's name is
  lowercase letters, digits and hyphens, and starts with a letter.
- The plain `Turbofile` is the variant with no name. That's why it can't be imported.
- A variant replaces the plain `Turbofile`; it doesn't add to it. To share settings, put them in a variant such as
  `Turbofile@shared` and `@import shared` it.
- A file can have one `@import` at most, before any assignment. It names a variant in the same directory and nothing
  else. Imports can chain, and a cycle is an error.
- Values can be bare (letters, digits and `_./:@%+,-` only), `"double-quoted"` or `'single-quoted'`. A quoted value
  can't contain `"`, `$`, `` ` `` or `\`. A key can be set only once in a file, and can't be `variant`.

## Reading, editing and writing

`Read` and `Parse` give a `File`, which keeps every line in order, comments included:

```go
f, err := turbofile.Read(dir, "")              // the plain Turbofile; Read(dir, "staging") for Turbofile@staging
version, ok := f.Get("library_version")
err = f.Set("library_version", "1.70.0")       // in place, or a new line at the end
f.Delete("firebase")
err = turbofile.Write(dir, "", f)
```

Writing keeps everything but whitespace, which it normalizes:

- every value is double-quoted;
- there's no space around `=`;
- runs of blank lines become one;
- exactly one blank line follows the `@import`;
- the file ends with a newline.

`File.Format` gives the same bytes `Write` writes.

## Resolving

Resolving follows the imports and gives only the final key/value pairs. An imported file's values come first, and the
importing file's own override them.

```go
values, err := turbofile.Resolve(dir, "staging")                         // the files alone
values, err := turbofile.ResolveWithOverrides(dir, "staging", os.Getenv) // a non-empty turbo_<key> beats <key>
```

Overrides only replace keys the files set; they never add any.

## Errors

The module doesn't log. Its errors are for the caller to word:

| Error | Cause |
| --- | --- |
| `*SyntaxError` | A bad line, with its line number, and its file name when it came from `Read` or `Resolve`. |
| `*VariantError` | A bad variant name. |
| `*CycleError` | Imports that go round in a circle. |
| `*NoVariantError` | Resolving the plain `Turbofile` in a directory that has only variants. |
| An error matching `fs.ErrNotExist` | A missing variant, or a missing imported variant. |

Resolving the plain `Turbofile` in a directory with no Turbofile at all gives empty values, not an error.

## Development

```sh
go test ./...
go vet ./...
```
