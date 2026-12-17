//go:build generator

package main

import (
	"testing"

	"github.com/dave/jennifer/jen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderWriteStruct(t *testing.T, s *Schema) string {
	t.Helper()
	f := jen.NewFile("x")
	require.NoError(t, writeStruct(f, s))
	return f.GoString()
}

func renderGetType(s *Schema) string {
	f := jen.NewFile("x")
	f.Var().Id("_").Add(getType(s))
	return f.GoString()
}

func TestWriteStructEnumNullable(t *testing.T) {
	tests := []struct {
		name       string
		schemaType SchemaType
		enum       []any
		want       []string
		notWant    []string
	}{
		{
			name:       "integer skips JSON null",
			schemaType: SchemaTypeInteger,
			enum:       []any{float64(3), float64(24), nil},
			want:       []string{"FooType3", "= 3", "FooType24", "= 24"},
			notWant:    []string{"null", "<nil>", "Null"},
		},
		{
			name:       "integer skips null string",
			schemaType: SchemaTypeInteger,
			enum:       []any{"1", "2", "null"},
			want:       []string{"FooType1", "= 1", "FooType2", "= 2"},
			notWant:    []string{`"null"`, "Null"},
		},
		{
			name:       "string keeps null value",
			schemaType: SchemaTypeString,
			enum:       []any{"a", "null", nil},
			want:       []string{"FooTypeNull", `"null"`, "FooTypeA", `"a"`},
			notWant:    []string{"<nil>"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Schema{
				Type:      tt.schemaType,
				Enum:      tt.enum,
				CamelName: "FooType",
			}
			require.True(t, s.isEnum())

			out := renderWriteStruct(t, s)
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
			for _, nw := range tt.notWant {
				assert.NotContains(t, out, nw)
			}
		})
	}
}

// registerRole registers a response with a "role" object nested under the given number of wrappers
func registerRole(scope map[string]*Schema, opName string, wrappers int, props map[string]*Schema) *Schema {
	role := &Schema{Type: SchemaTypeObject, Properties: props}
	body := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{"role": role}}
	for range wrappers {
		body = &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{"w": body}}
	}

	root := &Schema{
		Type:       SchemaTypeObject,
		Properties: map[string]*Schema{"body": body},
		out:        true,
	}
	root.init(&Doc{}, scope, opName)
	return role
}

func TestSchemaDuplicateAnonymity(t *testing.T) {
	propsA := map[string]*Schema{"id": {Type: SchemaTypeString}}
	propsB := map[string]*Schema{"name": {Type: SchemaTypeString}}

	t.Run("a shallow duplicate added after the collision names the group", func(t *testing.T) {
		scope := map[string]*Schema{}
		owner := registerRole(scope, "Op1", 4, propsA)
		registerRole(scope, "Op2", 4, propsB)
		dup := registerRole(scope, "Op3", 1, propsA)

		require.Same(t, owner, scope["RoleOut"])
		require.Same(t, owner, dup.duplicateOf)
		require.True(t, owner.hasCollision)

		assert.False(t, owner.isAnonymous())
		assert.False(t, dup.isAnonymous())
		assert.Contains(t, renderGetType(owner), "RoleOut")
		assert.Contains(t, renderGetType(dup), "RoleOut")
		assert.Contains(t, renderWriteStruct(t, owner), "type RoleOut struct")
	})

	t.Run("deep duplicates added before the collision stay anonymous", func(t *testing.T) {
		scope := map[string]*Schema{}
		owner := registerRole(scope, "Op1", 4, propsA)
		dup := registerRole(scope, "Op2", 4, propsA)
		registerRole(scope, "Op3", 4, propsB)

		require.Same(t, owner, scope["RoleOut"])
		require.Same(t, owner, dup.duplicateOf)

		assert.True(t, owner.isAnonymous())
		assert.True(t, dup.isAnonymous())
		assert.NotContains(t, renderGetType(dup), "RoleOut")
		assert.NotContains(t, renderWriteStruct(t, owner), "type RoleOut struct")
	})
}
