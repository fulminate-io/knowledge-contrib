// SPDX-License-Identifier: Apache-2.0

//go:build policing

package collect_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// TestNoDecoderInThisModuleDeclaresAValueField is the STRUCTURAL half of the
// omission, and it is a source census rather than a behavioral assertion.
//
// WHY THE BEHAVIORAL ROWS ARE NOT ENOUGH, measured rather than assumed: adding a
// `Value` field to the variable decoder leaves every scan above GREEN, because
// the stored content is a separate sanitized struct and the metadata is an
// allowlist. So the value would exist as a decoded Go string in this process,
// one careless `marshalDetail(variable)` away from the graph, and nothing would
// have said so. The omission is the defense, and this is what observes it.
//
// IT COVERS THE WHOLE MODULE rather than the one struct, because the next
// decoder to be written is the one this rule is for. It parses each file and
// flags every struct field whose JSON name folds to "value": encoding/json
// matches a key to a field case-insensitively, so an untagged `Value` field or
// one tagged `json:"Value"` decodes the provider's value as surely as
// `json:"value"` does.
func TestNoDecoderInThisModuleDeclaresAValueField(t *testing.T) {
	files := moduleSourceFiles(t)
	if len(files) == 0 {
		t.Fatal("the census found no source files; it is not reading the module")
	}

	// THE KNOWN POSITIVES, through the same matcher in the same run: a tagged
	// field, an untagged one and a differently cased tag all fire, while a field
	// the decoder skips with json:"-" and a function parameter named value do not.
	for _, planted := range []struct {
		name   string
		source string
		want   bool
	}{
		{name: "tagged", source: "package x\ntype x struct {\n\tV string `json:\"value\"`\n}\n", want: true},
		{name: "untagged", source: "package x\ntype x struct {\n\tValue string\n}\n", want: true},
		{name: "tag-cased", source: "package x\ntype x struct {\n\tV string `json:\"Value,omitempty\"`\n}\n", want: true},
		{name: "skipped", source: "package x\ntype x struct {\n\tValue string `json:\"-\"`\n}\n", want: false},
		{name: "parameter", source: "package x\nfunc put(value string) {}\n", want: false},
	} {
		got, err := declaresAValueField(planted.source)
		if err != nil {
			t.Errorf("parsing the planted %s source: %v", planted.name, err)
			continue
		}
		if got != planted.want {
			t.Errorf("the matcher reports %v for the planted %s source %q, want %v; its verdict on the module "+
				"would mean nothing", got, planted.name, planted.source, planted.want)
		}
	}
	if t.Failed() {
		return
	}

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("reading %s: %v", path, err)
			continue
		}
		declares, err := declaresAValueField(string(raw))
		if err != nil {
			t.Errorf("parsing %s: %v", path, err)
			continue
		}
		if declares {
			t.Errorf("%s declares a field carrying the provider's `value`. A variable's value is "+
				"write-only to this collector and must not exist as a decoded string anywhere in "+
				"it: the decoder's OMISSION is what keeps a credential out of a searchable, "+
				"replicated, embedded graph", filepath.Base(path))
		}
	}
}

// declaresAValueField reports whether a source text declares a struct field
// whose JSON name, its json tag's name or else its own name, folds to "value".
// A field tagged json:"-" is never decoded and does not count.
func declaresAValueField(source string) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", source, 0)
	if err != nil {
		return false, err
	}
	found := false
	var tagErr error
	ast.Inspect(file, func(n ast.Node) bool {
		if structType, ok := n.(*ast.StructType); ok {
			for _, field := range structType.Fields.List {
				decodes, err := fieldDecodesValue(field)
				if err != nil {
					tagErr = err
					return false
				}
				found = found || decodes
			}
		}
		return !found
	})
	return found, tagErr
}

// fieldDecodesValue reports whether one struct field's JSON name, its json
// tag's name or else one of its own names, folds to "value".
func fieldDecodesValue(field *ast.Field) (bool, error) {
	tagName := ""
	if field.Tag != nil {
		tag, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			return false, fmt.Errorf("unquoting the tag %s: %w", field.Tag.Value, err)
		}
		tagName, _, _ = strings.Cut(reflect.StructTag(tag).Get("json"), ",")
	}
	switch tagName {
	case "-":
		return false, nil
	case "":
		for _, name := range field.Names {
			if strings.EqualFold(name.Name, "value") {
				return true, nil
			}
		}
		return false, nil
	default:
		return strings.EqualFold(tagName, "value"), nil
	}
}

// moduleSourceFiles is every non-test Go file of this module.
func moduleSourceFiles(t *testing.T) []string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("locating this package: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("no go.mod above this package")
		}
		root = parent
	}
	var files []string
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walking the module: %v", err)
	}
	return files
}
