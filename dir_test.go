package turbofile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// directory makes a temporary directory holding the given files.
func directory(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestName(t *testing.T) {
	if Name("") != "Turbofile" || Name("staging") != "Turbofile@staging" {
		t.Error("wrong names")
	}
}

func TestValidateVariant(t *testing.T) {
	for _, valid := range []string{"", "staging", "a", "pre-prod2"} {
		if err := ValidateVariant(valid); err != nil {
			t.Errorf("ValidateVariant(%q) = %v", valid, err)
		}
	}
	for _, invalid := range []string{"Staging", "2a", "-a", "a_b", "a/b", "a b"} {
		var variantErr *VariantError
		if err := ValidateVariant(invalid); !errors.As(err, &variantErr) {
			t.Errorf("ValidateVariant(%q) = %v", invalid, err)
		}
	}
}

func TestVariants(t *testing.T) {
	dir := directory(t, map[string]string{
		"Turbofile": "", "Turbofile@staging": "", "Turbofile@a": "", "Turbofile@Bad": "", "Turbofile@": "", "other": "",
	})
	got, err := Variants(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"a", "staging"}) {
		t.Errorf("Variants() = %v", got)
	}
}

func TestReadAndWrite(t *testing.T) {
	dir := directory(t, map[string]string{"Turbofile": "# note\nlibrary_version=develop\nfirebase=true\n"})
	f, err := Read(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Set("library_version", "1.70.0"); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, "", f); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "Turbofile"))
	if string(got) != "# note\nlibrary_version=\"1.70.0\"\nfirebase=\"true\"\n" {
		t.Errorf("wrote %q", got)
	}
	if err := Write(dir, "new", f); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir, "new"); err != nil {
		t.Error(err)
	}
}

func TestReadErrors(t *testing.T) {
	dir := directory(t, map[string]string{"Turbofile@broken": "a=1\nnope\n"})
	if _, err := Read(dir, ""); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	var variantErr *VariantError
	if _, err := Read(dir, "../etc"); !errors.As(err, &variantErr) {
		t.Errorf("bad variant: %v", err)
	}
	if err := Write(dir, "../etc", &File{}); !errors.As(err, &variantErr) {
		t.Errorf("Write with a bad variant: %v", err)
	}
	var syntax *SyntaxError
	_, err := Read(dir, "broken")
	if !errors.As(err, &syntax) || syntax.File != "Turbofile@broken" || syntax.Line != 2 {
		t.Errorf("syntax error: %v", err)
	}
	if !strings.HasPrefix(err.Error(), "Turbofile@broken, line 2: ") {
		t.Errorf("message: %q", err)
	}
}

func TestResolve(t *testing.T) {
	dir := directory(t, map[string]string{
		"Turbofile":         "@import shared\nproject=\"main-2026\"\n",
		"Turbofile@shared":  "@import base\nproject=\"shared-2026\"\nresources=\"App/Resources\"\n",
		"Turbofile@base":    "resources=\"base\"\nfirebase=true\n",
		"Turbofile@staging": "@import shared\nenvironment=preprod\n",
	})
	tests := []struct {
		variant string
		want    Values
	}{
		{"", Values{"project": "main-2026", "resources": "App/Resources", "firebase": "true"}},
		{"staging", Values{"project": "shared-2026", "resources": "App/Resources", "firebase": "true", "environment": "preprod"}},
		{"base", Values{"resources": "base", "firebase": "true"}},
	}
	for _, test := range tests {
		got, err := Resolve(dir, test.variant)
		if err != nil {
			t.Errorf("Resolve(%q): %v", test.variant, err)
		} else if !reflect.DeepEqual(got, test.want) {
			t.Errorf("Resolve(%q) = %v, want %v", test.variant, got, test.want)
		}
	}
}

func TestResolveVariantReplacesPlain(t *testing.T) {
	dir := directory(t, map[string]string{"Turbofile": "project=main\n", "Turbofile@staging": "environment=preprod\n"})
	got, err := Resolve(dir, "staging")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Values{"environment": "preprod"}) {
		t.Errorf("Resolve() = %v", got)
	}
}

func TestResolveMissing(t *testing.T) {
	got, err := Resolve(t.TempDir(), "")
	if err != nil || len(got) != 0 || got == nil {
		t.Errorf("no Turbofile at all: %v, %v", got, err)
	}

	dir := directory(t, map[string]string{"Turbofile@staging": "", "Turbofile@prod": ""})
	var noVariant *NoVariantError
	_, err = Resolve(dir, "")
	if !errors.As(err, &noVariant) || !reflect.DeepEqual(noVariant.Variants, []string{"prod", "staging"}) {
		t.Errorf("only variants: %v", err)
	}
	if _, err := Resolve(dir, "qa"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing variant: %v", err)
	}

	dir = directory(t, map[string]string{"Turbofile": "@import shared\n"})
	_, err = Resolve(dir, "")
	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), "Turbofile imports shared: ") {
		t.Errorf("missing import: %v", err)
	}

	dir = directory(t, map[string]string{"Turbofile": "@import shared\n", "Turbofile@shared": "bad line\n"})
	var syntax *SyntaxError
	if _, err := Resolve(dir, ""); !errors.As(err, &syntax) || syntax.File != "Turbofile@shared" {
		t.Errorf("broken import: %v", err)
	}
}

func TestResolveCycle(t *testing.T) {
	dir := directory(t, map[string]string{
		"Turbofile":   "@import a\n",
		"Turbofile@a": "@import b\n",
		"Turbofile@b": "@import a\n",
		"Turbofile@c": "@import c\n",
	})
	var cycle *CycleError
	_, err := Resolve(dir, "")
	if !errors.As(err, &cycle) || !reflect.DeepEqual(cycle.Chain, []string{"a", "b", "a"}) {
		t.Errorf("cycle: %v", err)
	}
	if err.Error() != "the imports go round in a circle: Turbofile@a → Turbofile@b → Turbofile@a" {
		t.Errorf("message: %q", err)
	}
	if _, err := Resolve(dir, "c"); !errors.As(err, &cycle) || !reflect.DeepEqual(cycle.Chain, []string{"c", "c"}) {
		t.Errorf("self-import: %v", err)
	}
}

func TestResolveWithOverrides(t *testing.T) {
	dir := directory(t, map[string]string{"Turbofile": "project=main\nenvironment=preprod\nfirebase=true\n"})
	env := map[string]string{"turbo_project": "other", "turbo_environment": "", "turbo_extra": "x", "project": "no"}
	got, err := ResolveWithOverrides(dir, "", func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Values{"project": "other", "environment": "preprod", "firebase": "true"}) {
		t.Errorf("ResolveWithOverrides() = %v", got)
	}

	t.Setenv("turbo_firebase", "false")
	got, err = ResolveWithOverrides(dir, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got["firebase"] != "false" {
		t.Errorf("a nil getenv didn't read the environment: %v", got)
	}

	if _, err := ResolveWithOverrides(dir, "missing", nil); err == nil {
		t.Error("a missing variant resolved")
	}
}

func TestOverriddenCopies(t *testing.T) {
	values := Values{"a": "1"}
	overridden := values.Overridden(func(string) string { return "2" })
	if values["a"] != "1" || overridden["a"] != "2" {
		t.Errorf("values %v, overridden %v", values, overridden)
	}
	if got := Values(nil).Overridden(nil); got == nil {
		t.Error("nil values gave nil")
	}
}

func TestReadLineTooLong(t *testing.T) {
	dir := directory(t, map[string]string{"Turbofile": "a=1\nb=\"" + strings.Repeat("x", 70_000) + "\"\n"})
	var syntax *SyntaxError
	_, err := Read(dir, "")
	if !errors.As(err, &syntax) || syntax.File != "Turbofile" || syntax.Line != 2 {
		t.Errorf("Read() = %v, want a *SyntaxError for Turbofile, line 2", err)
	}
}
