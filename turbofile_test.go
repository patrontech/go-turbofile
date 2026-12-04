package turbofile

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func parse(t *testing.T, text string) *File {
	t.Helper()
	f, err := Parse(strings.NewReader(text))
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return f
}

func TestParse(t *testing.T) {
	f := parse(t, "# header\n\n@import shared\n\nproject=\"apprevampqa-2024\"\nresources='App/Resources'\nfirebase=true\n  key = \"spaced\"  \nempty=\n")
	want := []Line{
		{Kind: Comment, Comment: "# header"},
		{Kind: Blank},
		{Kind: Import, Variant: "shared"},
		{Kind: Blank},
		{Kind: Assignment, Key: "project", Value: "apprevampqa-2024"},
		{Kind: Assignment, Key: "resources", Value: "App/Resources"},
		{Kind: Assignment, Key: "firebase", Value: "true"},
		{Kind: Assignment, Key: "key", Value: "spaced"},
		{Kind: Assignment, Key: "empty", Value: ""},
	}
	if got := f.Lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("Lines() = %#v, want %#v", got, want)
	}
	if got := f.Import(); got != "shared" {
		t.Errorf("Import() = %q", got)
	}
	if got := f.Keys(); !reflect.DeepEqual(got, []string{"project", "resources", "firebase", "key", "empty"}) {
		t.Errorf("Keys() = %v", got)
	}
}

func TestParseCRLF(t *testing.T) {
	f := parse(t, "project=\"a\"\r\nenvironment=prod\r\n")
	if got := f.Values(); !reflect.DeepEqual(got, Values{"project": "a", "environment": "prod"}) {
		t.Errorf("Values() = %v", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		text, message string
		line          int
	}{
		{"project", "not a key=value assignment", 1},
		{"1project=a", "not a key=value assignment", 1},
		{"variant=staging", "can't choose its own variant", 1},
		{"a=1\nb=2\na=3", "a is already set on line 1", 3},
		{`a="x" # why`, "a comment must be on a line of its own", 1},
		{"a=x # why", "a comment must be on a line of its own", 1},
		{"a=$HOME", "quote the value", 1},
		{"a=two words", "quote the value", 1},
		{`a="$HOME"`, "can't contain", 1},
		{"a=\"`ls`\"", "can't contain", 1},
		{`a="back\slash"`, "can't contain", 1},
		{`a="say "hi""`, "can't contain", 1},
		{`a='$HOME'`, "can't contain", 1},
		{`a='say "hi"'`, "can't contain", 1},
		{`a="unterminated`, "quote the value", 1},
		{"@include shared", "the only one is @import", 1},
		{"@import", "@import takes one variant", 1},
		{"@import a b", "@import takes one variant", 1},
		{"@import Shared", "not a valid variant", 1},
		{"@import shared\n@import other", "only one @import", 2},
		{"a=1\n@import shared", "must come before every assignment", 2},
	}
	for _, test := range tests {
		_, err := Parse(strings.NewReader(test.text))
		var syntax *SyntaxError
		if !errors.As(err, &syntax) {
			t.Errorf("Parse(%q) = %v, want a *SyntaxError", test.text, err)
			continue
		}
		if syntax.Line != test.line || !strings.Contains(syntax.Message, test.message) {
			t.Errorf("Parse(%q) = line %d %q, want line %d containing %q", test.text, syntax.Line, syntax.Message,
				test.line, test.message)
		}
	}
}

func TestParseAllowsSingleQuoteInDoubleQuotes(t *testing.T) {
	f := parse(t, `a="it's"`)
	if got, _ := f.Get("a"); got != "it's" {
		t.Errorf(`Get("a") = %q`, got)
	}
}

func TestFormat(t *testing.T) {
	tests := []struct{ name, in, out string }{
		{"empty", "", ""},
		{"only blanks", "\n\n  \n", ""},
		{"quotes every value", "a=bare\nb='single'\nc=\"double\"\nd=\n", "a=\"bare\"\nb=\"single\"\nc=\"double\"\nd=\"\"\n"},
		{"trims whitespace", "  # note  \n  a = 1  \n", "# note\na=\"1\"\n"},
		{"collapses blank lines", "\n\na=1\n\n\n\nb=2\n\n\n", "a=\"1\"\n\nb=\"2\"\n"},
		{"adds a newline at the end", "a=1", "a=\"1\"\n"},
		{"adds a blank line after the import", "@import shared\na=1\n", "@import shared\n\na=\"1\"\n"},
		{"keeps one blank line after the import", "@import shared\n\n\n\na=1\n", "@import shared\n\na=\"1\"\n"},
		{"import alone", "@import shared\n\n", "@import shared\n"},
		{"comment after the import", "@import shared\n# a\na=1\n", "@import shared\n\n# a\na=\"1\"\n"},
		{"comments before the import", "# one\n\n\n# two\n@import shared\na=1\n", "# one\n\n# two\n@import shared\n\na=\"1\"\n"},
		{"tidies the import", "@import   shared  \n", "@import shared\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := parse(t, test.in).String()
			if got != test.out {
				t.Errorf("Format(%q) = %q, want %q", test.in, got, test.out)
			}
			// Formatting is idempotent, and reading what was written gives the same values.
			again := parse(t, got)
			if again.String() != got {
				t.Errorf("Format isn't idempotent: %q became %q", got, again.String())
			}
			if !reflect.DeepEqual(again.Values(), parse(t, test.in).Values()) {
				t.Errorf("values changed in the round trip")
			}
		})
	}
}

func TestGetSetDelete(t *testing.T) {
	f := parse(t, "# header\nproject=a\n# about the environment\nenvironment=preprod\n")
	if value, ok := f.Get("project"); !ok || value != "a" {
		t.Errorf(`Get("project") = %q, %v`, value, ok)
	}
	if _, ok := f.Get("missing"); ok {
		t.Error(`Get("missing") found something`)
	}
	if err := f.Set("environment", "prod"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("library_version", "1.68.+"); err != nil {
		t.Fatal(err)
	}
	if !f.Delete("project") || f.Delete("project") {
		t.Error("Delete didn't report correctly")
	}
	want := "# header\n# about the environment\nenvironment=\"prod\"\nlibrary_version=\"1.68.+\"\n"
	if got := f.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSetErrors(t *testing.T) {
	var f File
	for _, test := range []struct{ key, value string }{
		{"1a", "x"}, {"a-b", "x"}, {"", "x"}, {"variant", "x"},
		{"a", "$HOME"}, {"a", `"`}, {"a", "`"}, {"a", `\`}, {"a", "two\nlines"}, {"a", "cr\r"},
	} {
		if err := f.Set(test.key, test.value); err == nil {
			t.Errorf("Set(%q, %q) succeeded", test.key, test.value)
		}
	}
	if len(f.Lines()) != 0 {
		t.Errorf("a failed Set changed the file: %v", f.Lines())
	}
}

func TestZeroFile(t *testing.T) {
	var f File
	if err := f.Set("project", "x"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("value", "it's spaced out"); err != nil {
		t.Fatal(err)
	}
	if got := f.String(); got != "project=\"x\"\nvalue=\"it's spaced out\"\n" {
		t.Errorf("got %q", got)
	}
	if again := parse(t, f.String()); !reflect.DeepEqual(again.Values(), f.Values()) {
		t.Errorf("round trip gave %v", again.Values())
	}
}

func TestSetImport(t *testing.T) {
	f := parse(t, "# header\na=1\n")
	if err := f.SetImport("Bad"); err == nil {
		t.Error("SetImport accepted an invalid variant")
	}
	if err := f.SetImport("shared"); err != nil {
		t.Fatal(err)
	}
	if got := f.String(); got != "@import shared\n\n# header\na=\"1\"\n" {
		t.Errorf("after adding: %q", got)
	}
	if err := f.SetImport("base"); err != nil {
		t.Fatal(err)
	}
	if got := f.Import(); got != "base" {
		t.Errorf("after replacing: Import() = %q", got)
	}
	if err := f.SetImport(""); err != nil {
		t.Fatal(err)
	}
	if got := f.String(); got != "# header\na=\"1\"\n" {
		t.Errorf("after removing: %q", got)
	}
}

func TestLinesIsACopy(t *testing.T) {
	f := parse(t, "a=1\n")
	f.Lines()[0].Value = "changed"
	if got, _ := f.Get("a"); got != "1" {
		t.Errorf("changing Lines() changed the file: %q", got)
	}
}
