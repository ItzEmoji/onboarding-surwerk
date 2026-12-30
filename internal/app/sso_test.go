package app

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"golang.org/x/oauth2"
)

// provider is an OpenID Connect provider that signs everybody in at once.
type provider struct {
	*httptest.Server
	key    *rsa.PrivateKey
	claims map[string]any    // added to the ID token, or replacing its values
	signer *rsa.PrivateKey   // signs the token, normally the published key
	asked  map[string]string // the last authorization request
}

const clientSecret = "only-for-this-test"

func startProvider(t *testing.T) *provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{key: key, signer: key}
	published := &oidctest.Server{PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: oidc.RS256}}}
	mux := http.NewServeMux()
	mux.Handle("GET /keys", published)
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]any{"issuer": p.URL, "authorization_endpoint": p.URL + "/auth", "token_endpoint": p.URL + "/token", "jwks_uri": p.URL + "/keys",
			"end_session_endpoint": p.URL + "/end", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("GET /auth", func(w http.ResponseWriter, r *http.Request) {
		p.asked = map[string]string{}
		for name := range r.URL.Query() {
			p.asked[name] = r.URL.Query().Get(name)
		}
		answer := url.Values{"code": {"the-code"}, "state": {p.asked["state"]}}
		http.Redirect(w, r, p.asked["redirect_uri"]+"?"+answer.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, password, _ := r.BasicAuth()
		if id != "tickets" || password != clientSecret || r.PostFormValue("code") != "the-code" || r.PostFormValue("redirect_uri") != p.asked["redirect_uri"] ||
			p.asked["code_challenge_method"] != "S256" || oauth2.S256ChallengeFromVerifier(r.PostFormValue("code_verifier")) != p.asked["code_challenge"] {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims := map[string]any{"iss": p.URL, "aud": "tickets", "sub": "person-1", "nonce": p.asked["nonce"], "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
			"name": "Nora Frey", "preferred_username": "nora.frey@example.com", "email": "nora.frey@example.com", "roles": []string{"Tickets.Finance"}}
		maps.Copy(claims, p.claims)
		text, err := json.Marshal(claims)
		if err != nil {
			t.Error(err)
		}
		writeJSON(t, w, map[string]any{"access_token": "unused", "token_type": "Bearer", "id_token": oidctest.SignIDToken(p.signer, "k", oidc.RS256, string(text))})
	})
	mux.HandleFunc("GET /end", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("signed out at the provider")) })
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}

// startSSO returns the program with a configured provider, and its administrator.
func startSSO(t *testing.T) (*httptest.Server, *provider, browser) {
	t.Helper()
	server, p := startDemo(t), startProvider(t)
	admin := open(t, server, "admin")
	admin.post("/admin/sso", url.Values{"sso.enabled": {"true"}, "sso.name": {"Example ID"}, "sso.issuer": {p.URL}, "sso.client_id": {"tickets"},
		"sso.client_secret": {clientSecret}, "sso.scopes": {"openid profile email"}, "sso.roles": {"Tickets.Finance=finance\nTickets.Admin=Administrator"},
		"sso.provider_logout": {"true"}}, http.StatusOK, "saved")
	return server, p, admin
}

func TestSSO_SignsInWithMappedRoleAndOpensTheRequestedPage(t *testing.T) {
	server, p, admin := startSSO(t)
	b := open(t, server, "")
	b.get("/cases?status=all", http.StatusOK, `href="/login/sso?next=%2fcases%3fstatus%3dall"`)
	response, err := b.client.Get(server.URL + "/login/sso?next=%2Fcases%3Fstatus%3Dall")
	b.check(response, err, http.StatusOK, "Nora Frey")
	if got := response.Request.URL.RequestURI(); got != "/cases?status=all" {
		t.Errorf("opened %s", got)
	}
	if p.asked["response_type"] != "code" || p.asked["nonce"] == "" || p.asked["state"] == "" {
		t.Errorf("authorization request = %v", p.asked)
	}
	b.get("/profile/overview", http.StatusOK, "SSO account")
	b.get("/admin/users", http.StatusForbidden, "")
	admin.get("/admin/users?type=sso", http.StatusOK, "Finance (by mapping)")

	b.post("/logout", nil, http.StatusOK, "Also sign out at Example ID")
	b.get("/tickets", http.StatusOK, "Password")
	b.get("/login/sso/logout", http.StatusOK, "signed out at the provider")

	// The next sign-in finds the same account and takes over the new role.
	p.claims = map[string]any{"roles": "Tickets.Admin", "name": "Nora Frey-Kunz"}
	b.get("/login/sso", http.StatusOK, "Nora Frey-Kunz")
	b.get("/admin/users?type=sso", http.StatusOK, "Administrator (by mapping)")
	if page := b.get("/admin/users?type=sso", http.StatusOK, ""); strings.Count(page, "<td>nora.frey@example.com</td>") != 1 {
		t.Error("the second sign-in created another account")
	}
}

func TestSSO_RefusesBadTokens(t *testing.T) {
	foreign, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server, p, _ := startSSO(t)
	const failed = "Sign-in through the provider failed"
	for name, test := range map[string]struct {
		claims  map[string]any
		signer  *rsa.PrivateKey
		status  int
		message string
	}{
		"wrong nonce":         {map[string]any{"nonce": "another"}, p.key, http.StatusBadGateway, failed},
		"no nonce":            {map[string]any{"nonce": ""}, p.key, http.StatusBadGateway, failed},
		"another application": {map[string]any{"aud": "other"}, p.key, http.StatusBadGateway, failed},
		"another issuer":      {map[string]any{"iss": "https://evil.example"}, p.key, http.StatusBadGateway, failed},
		"expired":             {map[string]any{"exp": now.Add(-time.Hour).Unix()}, p.key, http.StatusBadGateway, failed},
		"foreign signature":   {nil, foreign, http.StatusBadGateway, failed},
		"no mapped role":      {map[string]any{"roles": []string{"Other"}}, p.key, http.StatusForbidden, "Your account has no access yet"},
		"too many groups": {map[string]any{"roles": nil, "_claim_names": map[string]string{"groups": "src1"},
			"_claim_sources": map[string]any{"src1": map[string]string{"endpoint": "https://graph.example/groups"}}}, p.key, http.StatusForbidden, "You are in too many groups"},
	} {
		t.Run(name, func(t *testing.T) {
			p.claims, p.signer = test.claims, test.signer
			b := open(t, server, "")
			b.get("/login/sso", test.status, test.message)
			b.get("/tickets", http.StatusOK, "Password")
		})
	}
}

func TestSSO_AnswerNeedsTheSignInOfTheSameBrowser(t *testing.T) {
	server, p, _ := startSSO(t)
	const expired = "started in another window"
	stranger := open(t, server, "")
	stranger.get("/login/sso/callback?code=the-code&state=", http.StatusBadRequest, expired)
	stranger.get("/login/sso", http.StatusOK, "Nora Frey")
	victim := open(t, server, "")
	callback := "/login/sso/callback?code=the-code&state=" + p.asked["state"]
	victim.get(callback, http.StatusBadRequest, expired)
	stranger.get(callback, http.StatusBadRequest, expired) // every answer counts once
}

func TestSSO_ReturnsOnlyToThisApplication(t *testing.T) {
	server, _, _ := startSSO(t)
	for _, next := range []string{"https://evil.example/", "//evil.example/", `/\evil.example`, "javascript:alert(1)", "evil"} {
		b := open(t, server, "")
		response, err := b.client.Get(server.URL + "/login/sso?next=" + url.QueryEscape(next))
		b.check(response, err, http.StatusOK, "Nora Frey")
		if response.Request.URL.Path != "/tickets" || !strings.HasPrefix(server.URL, "http://"+response.Request.URL.Host) {
			t.Errorf("%q led to %s", next, response.Request.URL)
		}
		b = open(t, server, "")
		response, err = b.client.PostForm(server.URL+"/login", url.Values{"username": {"anna.keller"}, "password": {"demo"}, "next": {next}})
		b.check(response, err, http.StatusOK, "Anna Keller")
		if response.Request.URL.Path != "/tickets" {
			t.Errorf("the password form led from %q to %s", next, response.Request.URL)
		}
	}
}

// The same email address and user name must not open the account of somebody else.
func TestSSO_NeverTakesOverAnotherAccount(t *testing.T) {
	server, p, admin := startSSO(t)
	p.claims = map[string]any{"preferred_username": "admin", "email": "admin@surrwerk.local", "name": "Somebody"}
	b := open(t, server, "")
	b.get("/login/sso", http.StatusOK, "Somebody")
	b.get("/admin/users", http.StatusForbidden, "")
	admin.get("/admin/users?type=sso", http.StatusOK, "Somebody")
}

func TestSSO_SettingsAreCheckedAndTheSecretStaysHidden(t *testing.T) {
	server, p, admin := startSSO(t)
	page := admin.get("/admin/sso", http.StatusOK, server.URL+"/login/sso/callback")
	if strings.Contains(page, clientSecret) || strings.Contains(admin.get("/admin/log", http.StatusOK, "Client secret"), clientSecret) {
		t.Error("the client secret is visible")
	}
	admin.post("/admin/sso/test", nil, http.StatusOK, "The provider answers")
	for issuer, message := range map[string]string{
		"http://id.example.com":                         "starts with https://",
		"https://login.microsoftonline.com/common/v2.0": "your own tenant",
		"": "needs a display name",
	} {
		admin.post("/admin/sso", url.Values{"sso.enabled": {"true"}, "sso.name": {"x"}, "sso.issuer": {issuer}, "sso.client_id": {"x"}, "sso.scopes": {"openid"}},
			http.StatusUnprocessableEntity, message)
	}
	p.Close()
	admin.post("/admin/sso/test", nil, http.StatusOK, "The connection test failed")
	admin.post("/admin/sso", url.Values{"sso.name": {"x"}, "sso.issuer": {p.URL}, "sso.client_id": {"x"}, "sso.scopes": {"openid"}}, http.StatusOK, "saved")
	open(t, server, "").get("/login/sso", http.StatusNotFound, "switched off")
}

// An administrator links the two accounts of a person. The SSO account can then
// complete the tickets that are addressed to the domain account.
func TestSSO_AdministratorLinksADomainAccount(t *testing.T) {
	server, _, admin := startSSO(t)
	open(t, server, "").get("/login/sso", http.StatusOK, "Nora Frey")
	admin.post("/admin/users/new", url.Values{"type": {"domain"}, "name": {"Nora Frey"}, "username": {"nora.frey"}, "active": {"true"}}, http.StatusOK, "saved")
	id := func(accountType string) string {
		found := regexp.MustCompile(`href="/admin/users/(\d+)">Nora Frey<`).FindStringSubmatch(admin.get("/admin/users?type="+accountType, http.StatusOK, "Nora Frey"))
		if found == nil {
			t.Fatal("no account of the type " + accountType)
		}
		return found[1]
	}
	single, domain := id("sso"), id("domain")
	admin.get("/admin/users/"+single, http.StatusOK, "Domain account of the same person")
	admin.post("/admin/users/"+single, url.Values{"active": {"true"}, "linked_to": {single}}, http.StatusUnprocessableEntity, "Please choose")
	admin.post("/admin/users/"+single, url.Values{"active": {"true"}, "linked_to": {domain}}, http.StatusOK, "saved")
	admin.get("/admin/log", http.StatusOK, "Domain account of the same person: Not linked → Nora Frey (nora.frey)")
}
