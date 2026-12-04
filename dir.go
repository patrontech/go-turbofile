package turbofile

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Values are a resolved Turbofile's keys and their values.
type Values map[string]string

// Overridden returns a copy of the values in which every key that has a non-empty turbo_<key> takes that instead.
// It never adds keys. A nil getenv is [os.Getenv].
func (v Values) Overridden(getenv func(string) string) Values {
	if getenv == nil {
		getenv = os.Getenv
	}
	overridden := maps.Clone(v)
	if overridden == nil {
		overridden = Values{}
	}
	for key := range overridden {
		if value := getenv("turbo_" + key); value != "" {
			overridden[key] = value
		}
	}
	return overridden
}

// Name returns the file name of a variant: Turbofile@<variant>, or Turbofile for "".
func Name(variant string) string {
	if variant == "" {
		return "Turbofile"
	}
	return "Turbofile@" + variant
}

// ValidateVariant returns a [*VariantError] if variant isn't a valid variant name. "" is valid: it's the plain
// Turbofile.
func ValidateVariant(variant string) error {
	if variant != "" && !variantPattern.MatchString(variant) {
		return &VariantError{Variant: variant}
	}
	return nil
}

// Variants returns the variants that have a file in dir, in order. The plain Turbofile isn't one of them.
func Variants(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var variants []string
	for _, entry := range entries {
		if variant, found := strings.CutPrefix(entry.Name(), "Turbofile@"); found && variantPattern.MatchString(variant) {
			variants = append(variants, variant)
		}
	}
	return variants, nil
}

// Read reads the file of a variant in dir, or the plain Turbofile for "". A missing file is an error that matches
// [fs.ErrNotExist].
func Read(dir, variant string) (*File, error) {
	if err := ValidateVariant(variant); err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(dir, Name(variant)))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	f, err := Parse(file)
	if syntax, ok := err.(*SyntaxError); ok {
		syntax.File = Name(variant)
	}
	return f, err
}

// Write writes f as the file of a variant in dir, or the plain Turbofile for "", in the form [File.Format] gives.
func Write(dir, variant string, f *File) error {
	if err := ValidateVariant(variant); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, Name(variant)), f.Format(), 0o644)
}

// Resolve reads the file of a variant in dir, or the plain Turbofile for "", follows its imports, and returns the
// final values. An imported file's values come first, and the importing file's own override them.
//
// A variant without its file is an error that matches [fs.ErrNotExist], and so is an imported variant without one.
// For the plain Turbofile, a directory with no Turbofile at all gives no values, but one that has only variants' files
// is a [*NoVariantError]. Imports that come back round are a [*CycleError].
func Resolve(dir, variant string) (Values, error) {
	if variant == "" {
		_, err := os.Stat(filepath.Join(dir, Name("")))
		if errors.Is(err, fs.ErrNotExist) {
			variants, err := Variants(dir)
			if err != nil {
				return nil, err
			}
			if len(variants) > 0 {
				return nil, &NoVariantError{Variants: variants}
			}
			return Values{}, nil
		}
	}
	return resolve(dir, variant, nil)
}

// ResolveWithOverrides is [Resolve] followed by [Values.Overridden]: a non-empty turbo_<key> beats the file's key. A
// nil getenv is [os.Getenv].
func ResolveWithOverrides(dir, variant string, getenv func(string) string) (Values, error) {
	values, err := Resolve(dir, variant)
	if err != nil {
		return nil, err
	}
	return values.Overridden(getenv), nil
}

// chain is the variants that have imported this one, in order.
func resolve(dir, variant string, chain []string) (Values, error) {
	if i := slices.Index(chain, variant); i >= 0 {
		return nil, &CycleError{Chain: append(slices.Clone(chain[i:]), variant)}
	}
	f, err := Read(dir, variant)
	if err != nil {
		return nil, err
	}
	values := Values{}
	if imported := f.Import(); imported != "" {
		values, err = resolve(dir, imported, append(slices.Clone(chain), variant))
		var cycle *CycleError
		if err != nil && !errors.As(err, &cycle) {
			err = fmt.Errorf("%s imports %s: %w", Name(variant), imported, err)
		}
		if err != nil {
			return nil, err
		}
	}
	maps.Copy(values, f.Values())
	return values, nil
}
