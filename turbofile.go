// Package turbofile reads, writes and resolves Turbofiles, the settings files of Leap Event Technology's KIBI and KIBA
// apps.
//
// A Turbofile is a list of lines, each blank, a # comment, a key=value assignment, or an @import:
//
//	# Shared by every variant.
//	@import shared
//
//	project="apprevampqa-2024"
//	environment="preprod"
//
// A directory can hold a plain Turbofile and any number of variants, Turbofile@<variant>. The plain Turbofile is the
// variant with no name, which is why it can't be imported. A variant replaces the plain Turbofile rather than adding to
// it; settings are shared through @import, which names another variant in the same directory.
//
// Reading ([Parse], [Read]) gives a [File], which keeps the lines in order, comments included, and can be edited and
// written back ([File.Format], [Write]). Resolving ([Resolve], [ResolveWithOverrides]) follows the imports and gives
// only the final [Values].
package turbofile

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

var (
	keyPattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	variantPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	// The characters an unquoted value may have: nothing a shell would split, expand or glob.
	barePattern = regexp.MustCompile(`^[A-Za-z0-9_./:@%+,-]*$`)
)

// The characters no value may have, so that every value can be written double-quoted.
const forbidden = "\"$`\\\r\n"

// A Kind is what a [Line] is.
type Kind int

const (
	Blank Kind = iota
	Comment
	Import
	Assignment
)

// A Line is one line of a [File].
type Line struct {
	Kind Kind
	// The whole comment, starting with #, for a Comment.
	Comment string
	// The imported variant, for an Import.
	Variant string
	// The key and its value, without quotes, for an Assignment.
	Key, Value string
}

// A File is a parsed Turbofile: its lines in order, comments and blank lines included. Its zero value is an empty
// Turbofile, ready to use.
type File struct {
	lines []Line
}

// Parse reads a Turbofile.
//
// A line is blank, a # comment, key=value, or @import <variant>. Comments take a whole line. A value is bare (letters,
// digits and _./:@%+,- only), "double-quoted" or 'single-quoted', and a quoted value can't contain ", $, ` or \. A key
// can be set only once, and can't be "variant". There can be one @import at most, and it comes before every
// assignment.
//
// An error in the file is a [*SyntaxError].
func Parse(r io.Reader) (*File, error) {
	f := &File{}
	assigned := map[string]int{}
	scanner := bufio.NewScanner(r)
	number := 1
	for ; scanner.Scan(); number++ {
		fail := func(format string, args ...any) error {
			return &SyntaxError{Line: number, Message: fmt.Sprintf(format, args...)}
		}
		text := strings.TrimSpace(scanner.Text())
		switch {
		case text == "":
			f.lines = append(f.lines, Line{Kind: Blank})
		case strings.HasPrefix(text, "#"):
			f.lines = append(f.lines, Line{Kind: Comment, Comment: text})
		case strings.HasPrefix(text, "@"):
			fields := strings.Fields(text)
			switch {
			case fields[0] != "@import":
				return nil, fail("%s is not a directive; the only one is @import", fields[0])
			case len(fields) != 2:
				return nil, fail("@import takes one variant")
			case !variantPattern.MatchString(fields[1]):
				return nil, fail("%s is not a valid variant", fields[1])
			case f.Import() != "":
				return nil, fail("a Turbofile can have only one @import")
			case len(assigned) > 0:
				return nil, fail("@import must come before every assignment")
			}
			f.lines = append(f.lines, Line{Kind: Import, Variant: fields[1]})
		default:
			key, raw, found := strings.Cut(text, "=")
			key, raw = strings.TrimSpace(key), strings.TrimSpace(raw)
			if !found || !keyPattern.MatchString(key) {
				return nil, fail("not a key=value assignment: %s", text)
			}
			if key == "variant" {
				return nil, fail("a Turbofile can't choose its own variant")
			}
			if first, ok := assigned[key]; ok {
				return nil, fail("%s is already set on line %d", key, first)
			}
			value, err := parseValue(raw)
			if err != nil {
				return nil, fail("%s", err)
			}
			assigned[key] = number
			f.lines = append(f.lines, Line{Kind: Assignment, Key: key, Value: value})
		}
	}
	if err := scanner.Err(); err != nil {
		// Most likely a line too long for the scanner. Say where, so Read can name the file.
		return nil, &SyntaxError{Line: number, Message: err.Error()}
	}
	return f, nil
}

func parseValue(raw string) (string, error) {
	quoted := func(quote byte) bool {
		return len(raw) >= 2 && raw[0] == quote && raw[len(raw)-1] == quote
	}
	switch {
	case quoted('"'), quoted('\''):
		value := raw[1 : len(raw)-1]
		if strings.ContainsAny(value, forbidden) || strings.IndexByte(value, raw[0]) >= 0 {
			return "", fmt.Errorf("%s: a quoted value can't contain \", $, ` or \\", raw)
		}
		return value, nil
	case barePattern.MatchString(raw):
		return raw, nil
	case strings.Contains(raw, "#"):
		return "", fmt.Errorf("%s: a comment must be on a line of its own", raw)
	}
	return "", fmt.Errorf("%s: quote the value; unquoted, only letters, digits and _./:@%%+,- are allowed", raw)
}

// Format returns the Turbofile as it's written: every value double-quoted, no space around =, no blank line at the
// start or end or two in a row, exactly one blank line after the @import, and a newline at the end.
func (f *File) Format() []byte {
	var b strings.Builder
	blank := false // a blank line is pending
	for _, line := range f.lines {
		if line.Kind == Blank {
			blank = b.Len() > 0
			continue
		}
		if blank {
			b.WriteByte('\n')
			blank = false
		}
		switch line.Kind {
		case Comment:
			b.WriteString(line.Comment)
		case Import:
			b.WriteString("@import " + line.Variant)
			blank = true
		case Assignment:
			b.WriteString(line.Key + `="` + line.Value + `"`)
		}
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// String is [File.Format] as a string.
func (f *File) String() string {
	return string(f.Format())
}

// Lines returns a copy of the file's lines, in order.
func (f *File) Lines() []Line {
	return slices.Clone(f.lines)
}

// Keys returns the keys the file sets, in order. Imported keys aren't included.
func (f *File) Keys() []string {
	var keys []string
	for _, line := range f.lines {
		if line.Kind == Assignment {
			keys = append(keys, line.Key)
		}
	}
	return keys
}

// Values returns the keys the file sets and their values. Imported keys aren't included; [Resolve] includes them.
func (f *File) Values() Values {
	values := Values{}
	for _, line := range f.lines {
		if line.Kind == Assignment {
			values[line.Key] = line.Value
		}
	}
	return values
}

func (f *File) index(kind Kind, match func(Line) bool) int {
	return slices.IndexFunc(f.lines, func(line Line) bool { return line.Kind == kind && match(line) })
}

func (f *File) assignment(key string) int {
	return f.index(Assignment, func(line Line) bool { return line.Key == key })
}

// Get returns the value the file sets for key, and whether it sets one. Imported keys aren't seen.
func (f *File) Get(key string) (string, bool) {
	if i := f.assignment(key); i >= 0 {
		return f.lines[i].Value, true
	}
	return "", false
}

// Set sets key to value: in place if the file already sets key, or in a new line at the end if not. The key must be
// valid and not "variant", and the value can't contain ", $, `, \ or a line break.
func (f *File) Set(key, value string) error {
	if !keyPattern.MatchString(key) {
		return fmt.Errorf("%q is not a valid key", key)
	}
	if key == "variant" {
		return fmt.Errorf("a Turbofile can't choose its own variant")
	}
	if strings.ContainsAny(value, forbidden) {
		return fmt.Errorf("%s=%q: a value can't contain \", $, `, \\ or a line break", key, value)
	}
	if i := f.assignment(key); i >= 0 {
		f.lines[i].Value = value
	} else {
		f.lines = append(f.lines, Line{Kind: Assignment, Key: key, Value: value})
	}
	return nil
}

// Delete removes key's line, and reports whether there was one.
func (f *File) Delete(key string) bool {
	i := f.assignment(key)
	if i >= 0 {
		f.lines = slices.Delete(f.lines, i, i+1)
	}
	return i >= 0
}

// Import returns the variant the file imports, or "" if none.
func (f *File) Import() string {
	if i := f.index(Import, func(Line) bool { return true }); i >= 0 {
		return f.lines[i].Variant
	}
	return ""
}

// SetImport makes the file import variant, replacing its @import or adding one at the top. An empty variant removes
// the @import.
func (f *File) SetImport(variant string) error {
	i := f.index(Import, func(Line) bool { return true })
	switch {
	case variant == "":
		if i >= 0 {
			f.lines = slices.Delete(f.lines, i, i+1)
		}
	case !variantPattern.MatchString(variant):
		return fmt.Errorf("%q is not a valid variant", variant)
	case i >= 0:
		f.lines[i].Variant = variant
	default:
		f.lines = slices.Insert(f.lines, 0, Line{Kind: Import, Variant: variant})
	}
	return nil
}
