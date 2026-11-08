package antigravity

import "strings"

const (
	maxJSONSchemaDepth         = 128
	maxJSONSchemaNodes         = 16384
	maxJSONSchemaExpansionWork = 65536
)

// JSONSchemaExpansionBudget shares the node/work allowance across schemas in
// one request. A zero value is ready for use.
type JSONSchemaExpansionBudget struct {
	rawNodes      int
	expandedNodes int
	work          int
}

func NewJSONSchemaExpansionBudget() *JSONSchemaExpansionBudget {
	return &JSONSchemaExpansionBudget{}
}

// JSONSchemaValidationError identifies a schema that cannot safely be flattened.
// Callers must reject it rather than forwarding a partially cleaned schema.
type JSONSchemaValidationError struct {
	Reason string
}

func (e *JSONSchemaValidationError) Error() string {
	return "invalid JSON schema: " + e.Reason
}

// ValidateJSONSchemaExpansion checks the work CleanJSONSchema will perform without
// modifying the input. Definition lookup and local-key precedence match flattenRefs.
// The raw-tree pass also bounds DeepCleanUndefined, including unused definitions.
func ValidateJSONSchemaExpansion(schema map[string]any) error {
	return ValidateJSONSchemaExpansionWithBudget(schema, &JSONSchemaExpansionBudget{})
}

// ValidateJSONSchemaExpansionWithBudget validates one schema while consuming a
// request-wide budget shared by all schemas selected for cleaning.
func ValidateJSONSchemaExpansionWithBudget(schema map[string]any, budget *JSONSchemaExpansionBudget) error {
	if budget == nil {
		budget = &JSONSchemaExpansionBudget{}
	}
	v := schemaExpansionValidator{budget: budget}
	if err := v.checkRawValue(schema, 0); err != nil {
		return err
	}
	defs := make(map[string]any)
	for _, key := range []string{"$defs", "definitions"} {
		if values, ok := schema[key].(map[string]any); ok {
			for name, value := range values {
				if !isUndefinedSchemaValue(value) {
					defs[name] = value
				}
			}
		}
	}
	v.defs = defs
	return v.checkExpandedValue(schema, 0, len(defs) > 0, true)
}

type schemaExpansionValidator struct {
	defs   map[string]any
	budget *JSONSchemaExpansionBudget
}

func (v *schemaExpansionValidator) checkRawValue(value any, depth int) error {
	v.budget.rawNodes++
	if v.budget.rawNodes > maxJSONSchemaNodes {
		return &JSONSchemaValidationError{Reason: "schema exceeds node limit"}
	}
	if depth > maxJSONSchemaDepth {
		return &JSONSchemaValidationError{Reason: "schema exceeds maximum depth"}
	}
	switch value := value.(type) {
	case map[string]any:
		for _, child := range value {
			if err := v.checkRawValue(child, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := v.checkRawValue(child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *schemaExpansionValidator) spendWork() error {
	v.budget.work++
	if v.budget.work > maxJSONSchemaExpansionWork {
		return &JSONSchemaValidationError{Reason: "schema expansion exceeds work limit"}
	}
	return nil
}

func (v *schemaExpansionValidator) checkExpandedValue(value any, depth int, expandRefs, root bool) error {
	v.budget.expandedNodes++
	if v.budget.expandedNodes > maxJSONSchemaNodes {
		return &JSONSchemaValidationError{Reason: "schema expansion exceeds node limit"}
	}
	if depth > maxJSONSchemaDepth {
		return &JSONSchemaValidationError{Reason: "schema expansion exceeds maximum depth"}
	}
	if err := v.spendWork(); err != nil {
		return err
	}
	switch value := value.(type) {
	case map[string]any:
		merged := make(map[string]any, len(value))
		for key, child := range value {
			if err := v.spendWork(); err != nil {
				return err
			}
			if isUndefinedSchemaValue(child) {
				continue
			}
			if root && (key == "$defs" || key == "definitions") {
				if _, ok := child.(map[string]any); ok {
					continue // extractDefs removes only root definition maps.
				}
			}
			merged[key] = child
		}
		// A repeated reference in this virtual map cannot terminate: flattenRefs
		// deletes the map's $ref and then re-inserts the definition's $ref. Keep
		// this set local to the map so child maps may validly reuse definitions
		// when their own fields take precedence over copied fields.
		seenRefs := make(map[string]bool)
		for expandRefs {
			ref, ok := merged["$ref"].(string)
			if !ok {
				break
			}
			if err := v.spendWork(); err != nil {
				return err
			}
			delete(merged, "$ref")
			name := schemaReferenceName(ref)
			definition, ok := v.defs[name].(map[string]any)
			if !ok {
				break
			}
			if seenRefs[name] {
				return &JSONSchemaValidationError{Reason: "recursive reference cannot be flattened"}
			}
			seenRefs[name] = true
			depth++
			if depth > maxJSONSchemaDepth {
				return &JSONSchemaValidationError{Reason: "schema expansion exceeds maximum depth"}
			}
			for key, child := range definition {
				if err := v.spendWork(); err != nil {
					return err
				}
				if _, exists := merged[key]; !exists && !isUndefinedSchemaValue(child) {
					merged[key] = child
				}
			}
		}
		for _, child := range merged {
			if err := v.checkExpandedValue(child, depth+1, expandRefs, false); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			// flattenRefs visits maps immediately inside arrays, not nested arrays.
			_, isMap := child.(map[string]any)
			if err := v.checkExpandedValue(child, depth+1, expandRefs && isMap, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func isUndefinedSchemaValue(value any) bool {
	text, ok := value.(string)
	return ok && text == "[undefined]"
}

func schemaReferenceName(ref string) string {
	return ref[strings.LastIndexByte(ref, '/')+1:]
}
