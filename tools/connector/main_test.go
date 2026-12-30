package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi2conv"
)

func TestConnector_MatchesTheAPIDescription(t *testing.T) {
	api, err := os.ReadFile("../../" + source)
	if err != nil {
		t.Fatal(err)
	}
	want, err := convert(api)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../" + target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Errorf("%s is out of date: run go run ./tools/connector", target)
	}
	if strings.Contains(strings.ToLower(string(got)), "iban") {
		t.Error("a form must not ask for the IBAN, so the connector must not offer it")
	}
}

func TestConnector_IsValid(t *testing.T) {
	text, err := os.ReadFile("../../" + target)
	if err != nil {
		t.Fatal(err)
	}
	var doc openapi2.T
	if err := json.Unmarshal(text, &doc); err != nil {
		t.Fatal(err)
	}
	newer, err := openapi2conv.ToV3(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := newer.Validate(context.Background()); err != nil {
		t.Error(err)
	}
	if len(doc.Paths) != 2 || doc.Swagger != "2.0" {
		t.Errorf("version %q with %d paths", doc.Swagger, len(doc.Paths))
	}
}
