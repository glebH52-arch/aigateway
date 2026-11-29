package structuredoutput

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"aigateway/internal/models"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type Schema struct {
	compiled *jsonschema.Schema
}

type localOnlyLoader struct{}

func (localOnlyLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external schema resource is not allowed: %s", url)
}

func Compile(raw string) (*Schema, error) {
	document, err := decodeJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("decode JSON schema: %w", err)
	}

	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(localOnlyLoader{})
	const schemaURL = "https://aigateway.invalid/request-schema.json"
	if err := compiler.AddResource(schemaURL, document); err != nil {
		return nil, fmt.Errorf("register JSON schema: %w", err)
	}
	compiled, err := compiler.Compile(schemaURL)
	if err != nil {
		return nil, fmt.Errorf("compile JSON schema: %w", err)
	}
	return &Schema{compiled: compiled}, nil
}

func (s *Schema) Validate(raw string) ([]models.ValidationError, error) {
	if s == nil || s.compiled == nil {
		return nil, fmt.Errorf("JSON schema is not compiled")
	}
	document, err := decodeJSON(raw)
	if err != nil {
		return []models.ValidationError{{
			InstancePath: "",
			Message:      fmt.Sprintf("invalid JSON: %v", err),
		}}, nil
	}
	if err := s.compiled.Validate(document); err != nil {
		var validationErr *jsonschema.ValidationError
		if !errors.As(err, &validationErr) {
			return nil, fmt.Errorf("validate structured output: %w", err)
		}
		var result []models.ValidationError
		collectValidationErrors(validationErr, &result)
		return result, nil
	}
	return nil, nil
}

func decodeJSON(raw string) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("expected one JSON value")
	}
	return document, nil
}

func collectValidationErrors(source *jsonschema.ValidationError, result *[]models.ValidationError) {
	if len(source.Causes) > 0 {
		for _, cause := range source.Causes {
			collectValidationErrors(cause, result)
		}
		return
	}
	parts := make([]string, len(source.InstanceLocation))
	for i, part := range source.InstanceLocation {
		part = strings.ReplaceAll(part, "~", "~0")
		parts[i] = strings.ReplaceAll(part, "/", "~1")
	}
	path := ""
	if len(parts) > 0 {
		path = "/" + strings.Join(parts, "/")
	}
	*result = append(*result, models.ValidationError{
		InstancePath: path,
		Message:      source.Error(),
	})
}
