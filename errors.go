package turbofile

import (
	"fmt"
	"strings"
)

// A SyntaxError is a line of a Turbofile that can't be parsed.
type SyntaxError struct {
	// The file's name, when known: Turbofile or Turbofile@<variant>.
	File string
	// The line's number, from 1.
	Line    int
	Message string
}

func (e *SyntaxError) Error() string {
	if e.File == "" {
		return fmt.Sprintf("line %d: %s", e.Line, e.Message)
	}
	return fmt.Sprintf("%s, line %d: %s", e.File, e.Line, e.Message)
}

// A VariantError is a variant name that isn't lowercase letters, digits and hyphens, starting with a letter.
type VariantError struct {
	Variant string
}

func (e *VariantError) Error() string {
	return fmt.Sprintf("%q is not a valid variant; a variant is lowercase letters, digits and hyphens", e.Variant)
}

// A CycleError is a chain of imports that comes back to a variant already in it.
type CycleError struct {
	// The variants in the order they import each other, ending with the one repeated. The plain Turbofile is "".
	Chain []string
}

func (e *CycleError) Error() string {
	names := make([]string, len(e.Chain))
	for i, variant := range e.Chain {
		names[i] = Name(variant)
	}
	return "the imports go round in a circle: " + strings.Join(names, " → ")
}

// A NoVariantError is resolving the plain Turbofile in a directory that has only variants' files, so a variant must
// be chosen.
type NoVariantError struct {
	// The variants that have a file, in order.
	Variants []string
}

func (e *NoVariantError) Error() string {
	names := make([]string, len(e.Variants))
	for i, variant := range e.Variants {
		names[i] = Name(variant)
	}
	return fmt.Sprintf("there's no Turbofile, only %s; choose a variant", strings.Join(names, ", "))
}
