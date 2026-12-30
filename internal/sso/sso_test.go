package sso

import (
	"encoding/json"
	"testing"
)

const tenant = "11111111-2222-3333-4444-555555555555"

func TestPerson_EntraIDUsesTenantAndObjectID(t *testing.T) {
	const issuer = "https://login.microsoftonline.com/" + tenant + "/v2.0"
	read := func(text string) (c claims) {
		if err := json.Unmarshal([]byte(text), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	person, err := read(`{"tid":"`+tenant+`","oid":"AAAA-1","name":"Nora","roles":["R"],"groups":["G"]}`).person(issuer, "pairwise")
	if err != nil || person.Key != "sso:"+tenant+"/aaaa-1" || len(person.Groups) != 2 || person.GroupsMissing {
		t.Errorf("person = %+v, %v", person, err)
	}
	if person, err := read(`{"tid":"`+tenant+`","oid":"a","hasgroups":true}`).person(issuer, "x"); err != nil || !person.GroupsMissing {
		t.Errorf("too many groups are not noticed: %+v, %v", person, err)
	}
	for name, text := range map[string]string{"another tenant": `{"tid":"other","oid":"a"}`, "no object ID": `{"tid":"` + tenant + `"}`} {
		if _, err := read(text).person(issuer, "x"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// Another provider cannot pretend to be Entra ID with the same claims.
	if person, err := read(`{"tid":"`+tenant+`","oid":"AAAA-1"}`).person("https://id.example.com", "s"); err != nil || person.Key != "sso:https://id.example.com#s" {
		t.Errorf("person = %+v, %v", person, err)
	}
}
