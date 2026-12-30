// Command connector converts the two endpoints that start a case from
// openapi.json into an OpenAPI 2.0 file. A custom connector of Power Automate
// understands no newer version.
//
//	go run ./tools/connector
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
)

const (
	source = "internal/web/openapi.json"
	target = "docs/connector.swagger.json"
)

func main() {
	api, err := os.ReadFile(source)
	if err != nil {
		log.Fatal(err)
	}
	connector, err := convert(api)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(target, connector, 0o644); err != nil {
		log.Fatal(err)
	}
}

type object = map[string]any

func convert(api []byte) ([]byte, error) {
	var doc struct {
		Info  struct{ Version string }
		Paths map[string]map[string]struct {
			OperationID, Summary, Description string
			RequestBody                       struct {
				Content map[string]struct{ Schema object }
			}
			Responses map[string]any
		}
		Components struct{ Schemas map[string]object }
	}
	if err := json.Unmarshal(api, &doc); err != nil {
		return nil, err
	}
	paths := object{}
	for _, path := range []string{"/api/v1/onboardings", "/api/v1/offboardings"} {
		operation, ok := doc.Paths[path]["post"]
		if !ok {
			return nil, fmt.Errorf("%s has no POST %s", source, path)
		}
		responses := object{}
		for status := range operation.Responses {
			schema, text := "Error", "Refused, see the message"
			if strings.HasPrefix(status, "2") {
				schema, text = "Started", "Case started"
			}
			responses[status] = object{"description": text, "schema": object{"$ref": "#/definitions/" + schema}}
		}
		paths[path] = object{"post": object{"operationId": operation.OperationID, "summary": operation.Summary, "description": operation.Description,
			"parameters": []object{{"name": "body", "in": "body", "required": true, "schema": operation.RequestBody.Content["application/json"].Schema}},
			"responses":  responses}}
	}
	definitions := object{}
	for _, name := range []string{"Onboarding", "Offboarding", "Started", "Error"} {
		definitions[name] = doc.Components.Schemas[name]
	}
	// A bank account number must not travel through a form and several clouds.
	delete(definitions["Onboarding"].(object)["properties"].(object), "iban")

	text, err := json.MarshalIndent(object{
		"swagger": "2.0",
		"info": object{"title": "Surrwerk Tickets", "version": doc.Info.Version,
			"description": "Starts onboardings and offboardings. Generated from internal/web/openapi.json, do not edit."},
		"host": "srv01.surrwerk.local:8443", "basePath": "/", "schemes": []string{"https"},
		"consumes": []string{"application/json"}, "produces": []string{"application/json"},
		"securityDefinitions": object{"token": object{"type": "apiKey", "in": "header", "name": "Authorization", "description": "The word Bearer, a space and the service token"}},
		"security":            []object{{"token": []string{}}},
		"paths":               paths, "definitions": definitions,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return []byte(strings.ReplaceAll(string(text), "#/components/schemas/", "#/definitions/") + "\n"), nil
}
