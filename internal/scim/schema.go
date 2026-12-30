package scim

import "net/http"

const (
	configSchema = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	typeSchema   = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	schemaSchema = "urn:ietf:params:scim:schemas:core:2.0:Schema"
)

func (c *call) providerConfig() (int, any, error) {
	no := resource{"supported": false}
	return http.StatusOK, resource{"schemas": []string{configSchema}, "patch": resource{"supported": true},
		"bulk": resource{"supported": false, "maxOperations": 0, "maxPayloadSize": 0}, "filter": resource{"supported": true, "maxResults": maxPageSize},
		"changePassword": no, "sort": no, "etag": no,
		"authenticationSchemes": []resource{{"type": "oauthbearertoken", "name": "SCIM token", "description": "The token from the administration, valid only for SCIM", "primary": true}},
		"meta":                  resource{"resourceType": "ServiceProviderConfig", "location": c.base + "/ServiceProviderConfig"}}, nil
}

func (c *call) allTypes() []resource {
	describe := func(name, schema string) resource {
		return resource{"schemas": []string{typeSchema}, "id": name, "name": name, "endpoint": "/" + name + "s", "schema": schema,
			"meta": resource{"resourceType": "ResourceType", "location": c.base + "/ResourceTypes/" + name}}
	}
	user := describe("User", userSchema)
	user["schemaExtensions"] = []resource{{"schema": enterpriseSchema, "required": false}}
	return []resource{user, describe("Group", groupSchema)}
}

func attribute(name, kind string, extra resource) resource {
	r := resource{"name": name, "type": kind, "multiValued": false, "required": false, "caseExact": false, "mutability": "readWrite", "returned": "default", "uniqueness": "none"}
	for key, value := range extra {
		r[key] = value
	}
	return r
}

func (c *call) allSchemas() []resource {
	describe := func(id, name string, attributes ...resource) resource {
		return resource{"schemas": []string{schemaSchema}, "id": id, "name": name, "description": name, "attributes": attributes,
			"meta": resource{"resourceType": "Schema", "location": c.base + "/Schemas/" + id}}
	}
	return []resource{
		describe(userSchema, "User",
			attribute("userName", "string", resource{"required": true, "uniqueness": "server"}),
			attribute("externalId", "string", resource{"required": true, "caseExact": true, "mutability": "immutable"}),
			attribute("displayName", "string", nil),
			attribute("name", "complex", resource{"subAttributes": []resource{attribute("formatted", "string", nil), attribute("givenName", "string", nil), attribute("familyName", "string", nil)}}),
			attribute("active", "boolean", nil),
			attribute("emails", "complex", resource{"multiValued": true, "subAttributes": []resource{attribute("value", "string", nil), attribute("type", "string", nil), attribute("primary", "boolean", nil)}})),
		describe(enterpriseSchema, "EnterpriseUser", attribute("department", "string", nil)),
		describe(groupSchema, "Group",
			attribute("displayName", "string", resource{"required": true, "uniqueness": "server"}),
			attribute("externalId", "string", resource{"caseExact": true}),
			attribute("members", "complex", resource{"multiValued": true, "subAttributes": []resource{
				attribute("value", "string", resource{"mutability": "immutable"}),
				attribute("$ref", "reference", resource{"mutability": "immutable", "referenceTypes": []string{"User"}})}})),
	}
}

func everything(list []resource) (int, any, error) {
	return http.StatusOK, resource{"schemas": []string{listSchema}, "totalResults": len(list), "startIndex": 1, "itemsPerPage": len(list), "Resources": list}, nil
}

func (c *call) oneOf(list []resource) (int, any, error) {
	for _, r := range list {
		if r["id"] == c.PathValue("id") {
			return http.StatusOK, r, nil
		}
	}
	return 0, nil, errNotFound
}

func (c *call) resourceTypes() (int, any, error) { return everything(c.allTypes()) }
func (c *call) resourceType() (int, any, error)  { return c.oneOf(c.allTypes()) }
func (c *call) schemas() (int, any, error)       { return everything(c.allSchemas()) }
func (c *call) schema() (int, any, error)        { return c.oneOf(c.allSchemas()) }
