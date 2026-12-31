package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

// scimClient sends requests like the provisioning service of Entra ID.
type scimClient struct {
	*testing.T
	base, token string
}

func (c scimClient) do(method, path, body string, status int) map[string]any {
	c.Helper()
	request, err := http.NewRequest(method, c.base+"/scim/v2"+strings.ReplaceAll(path, " ", "%20"), strings.NewReader(body))
	if err != nil {
		c.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/scim+json; charset=utf-8")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		c.Fatal(err)
	}
	if response.StatusCode != status {
		c.Fatalf("%s %s answered %d, want %d: %s", method, path, response.StatusCode, status, text)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "application/scim+json") {
		c.Errorf("%s %s: content type %q", method, path, response.Header.Get("Content-Type"))
	}
	var answer map[string]any
	if len(text) > 0 {
		if err := json.Unmarshal(text, &answer); err != nil {
			c.Fatalf("%s: %v", text, err)
		}
	}
	return answer
}

func (c scimClient) patch(path, operations string, status int) map[string]any {
	c.Helper()
	return c.do("PATCH", path, `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[`+operations+`]}`, status)
}

func (c scimClient) count(path string, want float64) {
	c.Helper()
	if got := c.do("GET", path, "", http.StatusOK)["totalResults"]; got != want {
		c.Errorf("%s found %v, want %v", path, got, want)
	}
}

var shownToken = regexp.MustCompile(`swt_[A-Za-z0-9_-]{43}`)

func startSCIM(t *testing.T) (*httptest.Server, *provider, browser, scimClient) {
	t.Helper()
	server, p, admin := startSSO(t)
	admin.post("/admin/scim", url.Values{"scim.enabled": {"true"}}, http.StatusOK, "saved")
	token := shownToken.FindString(admin.post("/admin/scim/token", nil, http.StatusOK, "New SCIM token"))
	return server, p, admin, scimClient{t, server.URL, token}
}

const nora = `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User","urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"],
	"externalId":"person-1","userName":"Nora.Frey@example.com","active":true,"displayName":"Nora Frey","emails":[{"primary":true,"type":"work","value":"nora.frey@example.com"}],
	"meta":{"resourceType":"User"},"name":{"formatted":"Nora Frey","familyName":"Frey","givenName":"Nora"},"roles":[]}`

func TestSCIM_AccountBelongsToThePersonWhoSignsIn(t *testing.T) {
	server, p, admin, c := startSCIM(t)
	c.count(`/Users?filter=externalId eq "person-1"`, 0)
	id := c.do("POST", "/Users", nora, http.StatusCreated)["id"].(string)
	c.do("POST", "/Users", nora, http.StatusConflict)
	c.do("POST", "/Users", strings.Replace(nora, "person-1", "person-2", 1), http.StatusConflict) // same userName
	user := c.do("GET", "/Users/"+id, "", http.StatusOK)
	if user["userName"] != "Nora.Frey@example.com" || user["externalId"] != "person-1" || user["active"] != true {
		t.Errorf("user = %v", user)
	}

	// The account has no role yet, so nobody can enter. The group brings the role.
	p.claims = map[string]any{"roles": nil}
	b := open(t, server, "")
	b.get("/login/sso", http.StatusForbidden, "no access")
	group := c.do("POST", "/Groups", `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"externalId":"g-1","displayName":"Tickets.Finance"}`, http.StatusCreated)["id"].(string)
	c.do("POST", "/Groups", `{"displayName":"tickets.finance"}`, http.StatusConflict)
	c.patch("/Groups/"+group, `{"op":"Add","path":"members","value":[{"$ref":null,"value":"`+id+`"}]}`, http.StatusNoContent)
	b.get("/login/sso", http.StatusOK, "Nora Frey")
	if page := admin.get("/admin/users?type=sso", http.StatusOK, "Finance (by mapping)"); strings.Count(page, "nora.frey@example.com</td>") != 1 {
		t.Error("the sign-in created a second account")
	}

	// "False" as text is what Entra ID sends without a feature flag.
	c.patch("/Users/"+id, `{"op":"Replace","path":"active","value":"False"}`, http.StatusOK)
	b.get("/tickets", http.StatusOK, "Password")
	b.get("/login/sso", http.StatusForbidden, "no access")
	admin.get("/admin/users?type=sso", http.StatusOK, "Closed by the identity system")
	c.patch("/Users/"+id, `{"op":"replace","value":{"active":true}}`, http.StatusOK)
	b.get("/login/sso", http.StatusOK, "Nora Frey")

	c.patch("/Groups/"+group, `{"op":"Remove","path":"members","value":[{"value":"`+id+`"}]}`, http.StatusNoContent)
	b.get("/tickets", http.StatusOK, "Password")
}

// An offboarding or an administrator closes an account for good.
func TestSCIM_CannotOpenAnAccountThatWasClosedHere(t *testing.T) {
	server, _, admin, c := startSCIM(t)
	id := c.do("POST", "/Users", nora, http.StatusCreated)["id"].(string)
	b := open(t, server, "")
	b.get("/login/sso", http.StatusOK, "Nora Frey")
	admin.post("/admin/users/"+id, url.Values{"role_hr": {"true"}}, http.StatusOK, "saved") // without "active"
	c.patch("/Users/"+id, `{"op":"Replace","path":"active","value":"False"}`, http.StatusOK)
	c.patch("/Users/"+id, `{"op":"Replace","path":"active","value":"True"}`, http.StatusOK)
	b.get("/login/sso", http.StatusForbidden, "no access")
}

func TestSCIM_DeletingKeepsTheRecordAndRevokesTokens(t *testing.T) {
	server, _, admin, c := startSCIM(t)
	id := c.do("POST", "/Users", nora, http.StatusCreated)["id"].(string)
	b := open(t, server, "")
	b.get("/login/sso", http.StatusOK, "Nora Frey")
	personal := shownToken.FindString(b.post("/profile/tokens", url.Values{"name": {"x"}, "days": {"30"}, "permission_cases:list": {"true"}}, http.StatusOK, "New token"))
	call := func() int {
		request, err := http.NewRequest("GET", server.URL+"/api/v1/cases", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+personal)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.StatusCode
	}
	if got := call(); got != http.StatusOK {
		t.Fatalf("personal token: %d", got)
	}
	c.do("DELETE", "/Users/"+id, "", http.StatusNoContent)
	c.do("GET", "/Users/"+id, "", http.StatusNotFound)
	c.do("DELETE", "/Users/"+id, "", http.StatusNotFound)
	c.count("/Users", 0)
	b.get("/tickets", http.StatusOK, "Password")
	b.get("/login/sso", http.StatusForbidden, "no access")
	admin.get("/admin/users?type=sso", http.StatusOK, "Nora Frey")
	if got := c.do("POST", "/Users", nora, http.StatusCreated)["id"]; got != id {
		t.Errorf("the person came back as %v, want the old account %s", got, id)
	}
	b.get("/login/sso", http.StatusOK, "Nora Frey")
	if got := call(); got != http.StatusUnauthorized {
		t.Errorf("the old personal token works again: %d", got)
	}
}

func TestSCIM_TokensAreOnlyValidForTheirOwnPart(t *testing.T) {
	program := startAPI(t)
	admin := program.browser("admin")
	admin.post("/admin/sso", url.Values{"sso.issuer": {"https://id.example.com"}, "sso.name": {"x"}, "sso.scopes": {"openid"}}, http.StatusOK, "saved")
	token := shownToken.FindString(admin.post("/admin/scim/token", nil, http.StatusOK, "New SCIM token"))
	c := scimClient{t, admin.base, token}
	c.do("GET", "/Users", "", http.StatusForbidden) // off by default
	admin.post("/admin/scim", url.Values{"scim.enabled": {"true"}}, http.StatusOK, "saved")
	for _, path := range []string{"/Users", "/Groups", "/ServiceProviderConfig", "/ResourceTypes", "/Schemas"} {
		c.do("GET", path, "", http.StatusOK)
		for name, wrong := range map[string]string{"API token": program.program.DemoToken, "none": "", "unknown": "swt_x"} {
			c.Run(name+path, func(t *testing.T) { scimClient{t, admin.base, wrong}.do("GET", path, "", http.StatusUnauthorized) })
		}
	}
	program.with(token)
	program.problem("GET", "/api/v1/cases", nil, http.StatusUnauthorized, "unauthorized", "")
	if model.SCIMToken.Label().String() != "SCIM" {
		t.Error("the list of tokens does not name the kind")
	}
	admin.get("/admin/tokens", http.StatusOK, "SCIM")
}

// Local and domain accounts do not exist for SCIM.
func TestSCIM_NeverTouchesOtherAccounts(t *testing.T) {
	_, _, admin, c := startSCIM(t)
	c.count("/Users", 0)
	id := regexp.MustCompile(`href="/admin/users/(\d+)">Anna Keller<`).FindStringSubmatch(admin.get("/admin/users", http.StatusOK, "Anna Keller"))[1]
	c.do("GET", "/Users/"+id, "", http.StatusNotFound)
	c.do("DELETE", "/Users/"+id, "", http.StatusNotFound)
	c.do("PUT", "/Users/"+id, nora, http.StatusNotFound)
	c.patch("/Users/"+id, `{"op":"replace","path":"active","value":false}`, http.StatusNotFound)
	c.do("POST", "/Groups", `{"displayName":"G","members":[{"value":"`+id+`"}]}`, http.StatusBadRequest)
	c.do("POST", "/Users", strings.Replace(nora, "Nora.Frey@example.com", "anna.keller", 1), http.StatusCreated)
	admin.get("/admin/users?type=local", http.StatusOK, "Anna Keller")
}

func TestSCIM_PatchReplaceAndFilter(t *testing.T) {
	_, _, _, c := startSCIM(t)
	id := c.do("POST", "/Users", nora, http.StatusCreated)["id"].(string)
	user := c.patch("/Users/"+id, `{"op":"Replace","path":"emails[type eq \"work\"].value","value":"new@example.com"},{"op":"Replace","path":"name.familyName","value":"Kunz"},
		{"op":"Add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"Finance"},{"op":"Add","path":"nickName","value":"ignored"}`, http.StatusOK)
	if user["emails"].([]any)[0].(map[string]any)["value"] != "new@example.com" || user["name"].(map[string]any)["familyName"] != "Kunz" ||
		user["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"].(map[string]any)["department"] != "Finance" {
		t.Errorf("after the first change: %v", user)
	}
	user = c.patch("/Users/"+id, `{"op":"replace","value":{"displayName":"N. K.","name.givenName":"Eleonora"}},{"op":"remove","path":"emails"}`, http.StatusOK)
	if user["displayName"] != "N. K." || user["name"].(map[string]any)["givenName"] != "Eleonora" || user["emails"] != nil {
		t.Errorf("after the second change: %v", user)
	}
	c.count(`/Users?filter=userName eq "NORA.frey@example.com"`, 1)
	c.count(`/Users?filter=externalId eq "person-1" and active eq true`, 1)
	c.count(`/Users?filter=userName eq "nobody"`, 0)
	for _, filter := range []string{`userName co "x"`, `password eq "x"`, `userName eq`} {
		if answer := c.do("GET", "/Users?filter="+url.QueryEscape(filter), "", http.StatusBadRequest); answer["scimType"] != "invalidFilter" {
			t.Errorf("%s: %v", filter, answer)
		}
	}
	for _, operation := range []string{`{"op":"Replace","path":"externalId","value":"person-9"}`, `{"op":"Replace","path":"userName","value":""}`,
		`{"op":"Replace","path":"active","value":"perhaps"}`, `{"op":"Add","path":"emails","value":[{"value":"a@b.ch\r\nBcc: x@y.z"}]}`, `{"op":"move"}`, `{"op":"remove"}`} {
		c.patch("/Users/"+id, operation, http.StatusBadRequest)
	}
	if user := c.do("PUT", "/Users/"+id, `{"userName":"nora@example.com","externalId":"person-1"}`, http.StatusOK); user["userName"] != "nora@example.com" || user["name"] != nil {
		t.Errorf("after replacing: %v", user)
	}
}

func TestSCIM_Groups(t *testing.T) {
	_, _, _, c := startSCIM(t)
	a := c.do("POST", "/Users", nora, http.StatusCreated)["id"].(string)
	b := c.do("POST", "/Users", `{"userName":"tim@example.com","externalId":"person-2"}`, http.StatusCreated)["id"].(string)
	id := c.do("POST", "/Groups", `{"displayName":"G","members":[{"value":"`+a+`"}]}`, http.StatusCreated)["id"].(string)
	members := func(want int) {
		t.Helper()
		if got := c.do("GET", "/Groups/"+id, "", http.StatusOK)["members"].([]any); len(got) != want {
			t.Errorf("members = %v, want %d", got, want)
		}
	}
	c.patch("/Groups/"+id, `{"op":"Add","path":"members","value":[{"value":"`+b+`"},{"value":"`+a+`"}]}`, http.StatusNoContent)
	members(2)
	c.count(`/Groups?excludedAttributes=members&filter=id eq "`+id+`" and members eq "`+b+`"`, 1)
	c.patch("/Groups/"+id, `{"op":"remove","path":"members[value eq \"`+a+`\"]"}`, http.StatusNoContent)
	members(1)
	c.patch("/Groups/"+id, `{"op":"Replace","path":"displayName","value":"H"}`, http.StatusNoContent)
	if group := c.do("GET", "/Groups/"+id+"?excludedAttributes=members", "", http.StatusOK); group["displayName"] != "H" || group["members"] != nil {
		t.Errorf("group = %v", group)
	}
	c.do("DELETE", "/Users/"+b, "", http.StatusNoContent)
	members(0)
	c.do("PUT", "/Groups/"+id, `{"displayName":"H","members":[{"value":"`+a+`"}]}`, http.StatusOK)
	members(1)
	c.do("DELETE", "/Groups/"+id, "", http.StatusNoContent)
	c.do("GET", "/Groups/"+id, "", http.StatusNotFound)

	page := c.do("GET", "/Users?startIndex=1&count=0", "", http.StatusOK)
	if page["totalResults"] != 1.0 || len(page["Resources"].([]any)) != 0 {
		t.Errorf("page = %v", page)
	}
	c.do("POST", "/Users", `{"userName":"lea@example.com","externalId":"person-3"}`, http.StatusCreated)
	page = c.do("GET", "/Users?startIndex=2&count=1", "", http.StatusOK)
	if first := page["Resources"].([]any); page["totalResults"] != 2.0 || len(first) != 1 || first[0].(map[string]any)["userName"] != "lea@example.com" {
		t.Errorf("page = %v", page)
	}
}

// With Entra ID, the external ID must be the object ID. Its default mapping
// sends the mail nickname, which would never match a sign-in.
func TestSCIM_EntraIDNeedsTheObjectID(t *testing.T) {
	_, _, admin, c := startSCIM(t)
	admin.post("/admin/sso", url.Values{"sso.issuer": {"https://login.microsoftonline.com/11111111-2222-3333-4444-555555555555/v2.0"}, "sso.name": {"x"}, "sso.client_id": {"x"},
		"sso.scopes": {"openid"}}, http.StatusOK, "saved")
	if answer := c.do("POST", "/Users", nora, http.StatusBadRequest); !strings.Contains(answer["detail"].(string), "map objectId to externalId") {
		t.Errorf("answer = %v", answer)
	}
	const object = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	if user := c.do("POST", "/Users", strings.Replace(nora, "person-1", object, 1), http.StatusCreated); user["externalId"] != object {
		t.Errorf("user = %v", user)
	}
}
