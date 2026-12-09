package main

import (
	"errors"
	"fmt"
	"slices"

	"github.com/atombender/go-jsonschema/pkg/schemas"
)

var errProtocolDefault = errors.New("review changed protocol field or default")

// protocolSchemaLoader supplies reviewed Go representations without changing
// the upstream schemas used by the inventory and manual-type checks.
type protocolSchemaLoader struct {
	schemas.Loader
}

// Load applies reviewed Go representations to the schema used for generation.
func (loader protocolSchemaLoader) Load(uri, parentURI string) (*schemas.Schema, error) {
	schema, err := loader.Loader.Load(uri, parentURI)
	if err != nil {
		return nil, err
	}
	status := protocolSchemaObject(schema, "McpServerStatus")
	if status != nil {
		if metadata := status.Properties["toolListMeta"]; metadata != nil {
			rawType := "json.RawMessage"
			metadata.GoJSONSchemaExtension = &schemas.GoJSONSchemaExtension{
				Type: &rawType, Nillable: true, Imports: []string{"encoding/json"},
			}
		}
	}
	if feedback := protocolSchemaObject(schema, "FeedbackSaveParams"); feedback != nil {
		if path := feedback.Properties["savePath"]; path != nil {
			// Schema sanitization strips this property's allOf reference. Restore
			// its wire string type instead of exposing an opaque interface{}.
			pathType := "LegacyAppPathString"
			path.GoJSONSchemaExtension = &schemas.GoJSONSchemaExtension{Type: &pathType}
		}
	}
	if hook := protocolSchemaObject(schema, "HookRunSummary"); hook != nil {
		if source := hook.Properties["source"]; source != nil {
			// Sanitization drops the allOf reference beside the default value.
			sourceType := "HookSource"
			source.GoJSONSchemaExtension = &schemas.GoJSONSchemaExtension{Type: &sourceType}
		}
	}
	// OnlyModels does not apply JSON Schema defaults. Generate pointers so
	// callers can distinguish omission from an explicit false or spend unit.
	if config := protocolSchemaObject(schema, "ConfigRequirements"); config != nil {
		field := config.Properties["allowLocal"]
		if field == nil || field.Default != true || !slices.Equal(field.Type, []string{"boolean"}) || slices.Contains(config.Required, "allowLocal") {
			return nil, fmt.Errorf("%w: ConfigRequirements.allowLocal must be an optional boolean defaulting to true", errProtocolDefault)
		}
		field.Default = nil
	}
	if spend := protocolSchemaObject(schema, "SpendControlLimitSnapshot"); spend != nil {
		field := spend.Properties["unit"]
		if field == nil || field.Default != "credit" || slices.Contains(spend.Required, "unit") || len(field.AllOf) != 1 ||
			field.AllOf[0] == nil || field.AllOf[0].Ref != "#/definitions/SpendControlUnit" {
			return nil, fmt.Errorf("%w: SpendControlLimitSnapshot.unit must be an optional SpendControlUnit defaulting to credit", errProtocolDefault)
		}
		field.Ref = field.AllOf[0].Ref
		field.AllOf = nil
		field.Default = nil
	}
	return schema, nil
}

func protocolSchemaObject(schema *schemas.Schema, name string) *schemas.Type {
	if schema.Title == name {
		return (*schemas.Type)(schema.ObjectAsType)
	}
	return schema.Definitions[name]
}
