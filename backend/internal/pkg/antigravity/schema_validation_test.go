package antigravity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateJSONSchemaExpansion_RejectsRecursiveReferences(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema string
	}{
		{
			name:   "self reference",
			schema: `{"$defs":{"Node":{"type":"object","properties":{"child":{"$ref":"#/$defs/Node"}}}},"$ref":"#/$defs/Node"}`,
		},
		{
			name:   "mutual references",
			schema: `{"$defs":{"A":{"items":{"$ref":"#/$defs/B"}},"B":{"items":{"$ref":"#/$defs/A"}}},"$ref":"#/$defs/A"}`,
		},
		{
			name:   "direct reference chain cycle",
			schema: `{"definitions":{"A":{"$ref":"#/definitions/B"},"B":{"$ref":"#/definitions/A"}},"$ref":"#/definitions/A"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var schema map[string]any
			require.NoError(t, json.Unmarshal([]byte(tc.schema), &schema))
			err := ValidateJSONSchemaExpansion(schema)
			var validationErr *JSONSchemaValidationError
			require.ErrorAs(t, err, &validationErr)
			require.Regexp(t, `recursive reference|maximum depth|node limit|work limit`, err.Error())
			unchanged, marshalErr := json.Marshal(schema)
			require.NoError(t, marshalErr)
			require.JSONEq(t, tc.schema, string(unchanged), "validation must not mutate rejected schemas")
		})
	}
}

func TestValidateJSONSchemaExpansion_RejectsBranchingDAG(t *testing.T) {
	defs := make(map[string]any)
	for i := 0; i < 30; i++ {
		next := map[string]any{"$ref": fmt.Sprintf("#/$defs/N%d", i+1)}
		defs[fmt.Sprintf("N%d", i)] = map[string]any{
			"type": "object", "properties": map[string]any{"left": next, "right": next},
		}
	}
	defs["N30"] = map[string]any{"type": "string"}
	schema := map[string]any{"$defs": defs, "$ref": "#/$defs/N0"}

	err := ValidateJSONSchemaExpansion(schema)
	var validationErr *JSONSchemaValidationError
	require.ErrorAs(t, err, &validationErr)
	require.Contains(t, err.Error(), "node limit")
}

func TestValidateJSONSchemaExpansion_RejectsDeepReferenceChain(t *testing.T) {
	defs := make(map[string]any)
	for i := 0; i < 256; i++ {
		defs[fmt.Sprintf("N%d", i)] = map[string]any{"$ref": fmt.Sprintf("#/$defs/N%d", i+1)}
	}
	defs["N256"] = map[string]any{"type": "string"}

	err := ValidateJSONSchemaExpansion(map[string]any{"$defs": defs, "$ref": "#/$defs/N0"})
	var validationErr *JSONSchemaValidationError
	require.ErrorAs(t, err, &validationErr)
	require.Contains(t, err.Error(), "depth")
}

func TestValidateJSONSchemaExpansion_AllowsSharedReferencesAndPreservesOverrides(t *testing.T) {
	schema := map[string]any{
		"$defs": map[string]any{
			"Value":  map[string]any{"type": "string", "enum": []any{"a", "b"}},
			"Unused": map[string]any{"$ref": "#/$defs/Unused"},
		},
		"type": "object",
		"properties": map[string]any{
			"left":  map[string]any{"$ref": "#/$defs/Value", "description": "left value"},
			"right": map[string]any{"$ref": "#/another/path/Value", "enum": []any{"b"}},
		},
		"required": []any{"left", "right"},
	}

	require.NoError(t, ValidateJSONSchemaExpansion(schema))
	cleaned := CleanJSONSchema(schema)
	props, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)
	left, ok := props["left"].(map[string]any)
	require.True(t, ok)
	right, ok := props["right"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, map[string]any{"type": "string", "enum": []any{"a", "b"}, "description": "left value"}, left)
	require.Equal(t, map[string]any{"type": "string", "enum": []any{"b"}}, right)
	leftEnum, ok := left["enum"].([]any)
	require.True(t, ok)
	leftEnum[0] = "changed"
	require.Equal(t, []any{"b"}, right["enum"])
}

func TestValidateJSONSchemaExpansion_MatchesDefinitionPrecedenceAndUndefinedCleaning(t *testing.T) {
	for _, schema := range []map[string]any{
		{
			"$defs":       map[string]any{"Value": map[string]any{"$ref": "#/$defs/Value"}},
			"definitions": map[string]any{"Value": map[string]any{"type": "string"}},
			"$ref":        "#/other/path/Value",
		},
		{
			"$defs": map[string]any{"Value": map[string]any{"$ref": "#/$defs/Value"}},
			"$ref":  "[undefined]",
			"type":  "string",
		},
	} {
		require.NoError(t, ValidateJSONSchemaExpansion(schema))
		DeepCleanUndefined(schema)
		require.Equal(t, map[string]any{"type": "string"}, CleanJSONSchema(schema))
	}
}

func TestValidateJSONSchemaExpansion_RejectsDeepUnusedDefinitions(t *testing.T) {
	// DeepCleanUndefined visits unused definitions before flattening removes them.
	raw := `{"type":"string","$defs":{"unused":` + strings.Repeat(`{"items":`, 256) + `{}` + strings.Repeat(`}`, 256) + `}}`
	var schema map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &schema))
	err := ValidateJSONSchemaExpansion(schema)
	var validationErr *JSONSchemaValidationError
	require.ErrorAs(t, err, &validationErr)
}

func TestValidateJSONSchemaExpansionWithBudgetBoundsCombinedSchemas(t *testing.T) {
	budget := NewJSONSchemaExpansionBudget()
	for i := 0; i < 2; i++ {
		schema := map[string]any{"type": "object", "properties": map[string]any{}}
		properties, ok := schema["properties"].(map[string]any)
		require.True(t, ok)
		for property := 0; property < 4096; property++ {
			properties[fmt.Sprintf("p%d", property)] = map[string]any{"type": "string"}
		}
		err := ValidateJSONSchemaExpansionWithBudget(schema, budget)
		if i == 0 {
			require.NoError(t, err)
		} else {
			var validationErr *JSONSchemaValidationError
			require.ErrorAs(t, err, &validationErr)
			require.Contains(t, err.Error(), "node limit")
		}
	}
}

func TestCleanJSONSchema_ReferenceChainMergesBeforeTraversingChildren(t *testing.T) {
	defs := map[string]any{"Leaf": map[string]any{"type": "string", "enum": []any{"kept"}}}
	for i := 63; i >= 0; i-- {
		next := "Leaf"
		if i < 63 {
			next = fmt.Sprintf("N%d", i+1)
		}
		defs[fmt.Sprintf("N%d", i)] = map[string]any{"$ref": "#/$defs/" + next}
	}
	schema := map[string]any{"$defs": defs, "$ref": "#/$defs/N0", "description": "local"}
	require.NoError(t, ValidateJSONSchemaExpansion(schema))
	require.Equal(t, map[string]any{"type": "string", "enum": []any{"kept"}, "description": "local"}, CleanJSONSchema(schema))
}

func TestValidateJSONSchemaExpansion_AllowsFiniteRecursivePropertyOverride(t *testing.T) {
	var schema map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"$defs":{"Node":{"type":"object","properties":{"child":{"$ref":"#/$defs/Node","properties":{"value":{"type":"string"}}}}}},"$ref":"#/$defs/Node"}`), &schema))

	require.NoError(t, ValidateJSONSchemaExpansion(schema))
	cleaned := CleanJSONSchema(schema)
	properties, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)
	child, ok := properties["child"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, map[string]any{
		"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}},
	}, child)
}
