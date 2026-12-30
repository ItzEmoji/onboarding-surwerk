// Package sso signs people in at an OpenID Connect provider such as Microsoft
// Entra ID. It uses the authorization code flow with PKCE; the library checks
// signature, issuer, audience and expiry of the ID token.
package sso

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/ItzEmoji/onboarding-surwerk/internal/accounts"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

// Errors that the sign-in page shows. The details are only in the server log.
var (
	ErrDisabled = texts.NewError(texts.SSODisabled)
	ErrExpired  = texts.NewError(texts.SSOExpired)
	ErrRefused  = texts.NewError(texts.SSORefused)
	ErrFailed   = texts.NewError(texts.SSOFailed)
)

// FlowTime is how long somebody can take to sign in at the provider.
const FlowTime = 10 * time.Minute

const (
	requestTimeout = 10 * time.Second
	providerAge    = time.Hour // afterwards, the addresses of the provider are read again
)

// Service talks to the provider from the settings.
type Service struct {
	Store   store.Store
	Secrets *secret.Box
	Now     func() time.Time

	mu       sync.Mutex
	provider *oidc.Provider
	issuer   string
	loadedAt time.Time
}

// Flow is what the browser keeps, encrypted, while the person is at the provider.
type Flow struct {
	State, Nonce, Verifier string
	Redirect               string // the address to which the provider sends the person back
	Next                   string // the page to open afterwards
	Expires                time.Time
}

func (s *Service) settings(ctx context.Context) (values settings.Values, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) (err error) {
		values, err = settings.Load(tx)
		return err
	})
	return values, err
}

// client limits how long a provider can hold up a request.
func client(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{Timeout: requestTimeout})
}

// discover reads the addresses of the provider and keeps them for a while.
func (s *Service) discover(ctx context.Context, issuer string) (*oidc.Provider, error) {
	s.mu.Lock()
	provider, fresh := s.provider, s.issuer == issuer && s.Now().Sub(s.loadedAt) < providerAge
	s.mu.Unlock()
	if provider != nil && fresh {
		return provider, nil
	}
	provider, err := oidc.NewProvider(client(ctx), issuer)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.provider, s.issuer, s.loadedAt = provider, issuer, s.Now()
	return provider, nil
}

func (s *Service) config(ctx context.Context, redirect string) (*oauth2.Config, *oidc.Provider, settings.Values, error) {
	values, err := s.settings(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if !values.Bool(settings.SSOEnabled) {
		return nil, nil, nil, ErrDisabled
	}
	password, err := s.Secrets.Decrypt(values[settings.SSOSecret])
	if err != nil {
		return nil, nil, nil, fmt.Errorf("client secret: %w", err)
	}
	provider, err := s.discover(ctx, values[settings.SSOIssuer])
	if err != nil {
		return nil, nil, nil, err
	}
	return &oauth2.Config{ClientID: values[settings.SSOClientID], ClientSecret: password, Endpoint: provider.Endpoint(),
		RedirectURL: redirect, Scopes: strings.Fields(values[settings.SSOScopes])}, provider, values, nil
}

// Start returns the address of the provider, and the flow to keep until the
// person comes back.
func (s *Service) Start(ctx context.Context, redirect, next string) (string, Flow, error) {
	config, _, _, err := s.config(ctx, redirect)
	if err != nil {
		return "", Flow{}, err
	}
	flow := Flow{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), Redirect: redirect, Next: next, Expires: s.Now().Add(FlowTime)}
	return config.AuthCodeURL(flow.State, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)), flow, nil
}

// Finish checks the answer of the provider and returns who has signed in.
func (s *Service) Finish(ctx context.Context, flow Flow, answer url.Values) (person accounts.External, err error) {
	if flow.State == "" || subtle.ConstantTimeCompare([]byte(flow.State), []byte(answer.Get("state"))) != 1 || !s.Now().Before(flow.Expires) {
		return person, ErrExpired
	}
	if code := answer.Get("error"); code != "" {
		return person, fmt.Errorf("%w (%q)", ErrRefused, code)
	}
	config, provider, values, err := s.config(ctx, flow.Redirect)
	if err != nil {
		return person, err
	}
	token, err := config.Exchange(client(ctx), answer.Get("code"), oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return person, fmt.Errorf("exchange the code: %w", err)
	}
	raw, _ := token.Extra("id_token").(string)
	verified, err := provider.VerifierContext(client(ctx), &oidc.Config{ClientID: config.ClientID, Now: s.Now}).Verify(client(ctx), raw)
	if err != nil {
		return person, fmt.Errorf("ID token: %w", err)
	}
	// The library leaves the nonce to the caller.
	if subtle.ConstantTimeCompare([]byte(verified.Nonce), []byte(flow.Nonce)) != 1 {
		return person, errors.New("ID token: the nonce is wrong")
	}
	var c claims
	if err := verified.Claims(&c); err != nil {
		return person, fmt.Errorf("ID token: %w", err)
	}
	return c.person(values[settings.SSOIssuer], verified.Subject)
}

// list accepts a list and also a single value, because providers differ.
type list []string

func (l *list) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*l = list{one}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(l))
}

type claims struct {
	Name       string `json:"name"`
	Username   string `json:"preferred_username"`
	Email      string `json:"email"`
	Department string `json:"department"`
	Roles      list   `json:"roles"`
	Groups     list   `json:"groups"`
	// Only Entra ID:
	Tenant    string                     `json:"tid"`
	Object    string                     `json:"oid"`
	HasGroups bool                       `json:"hasgroups"`
	Elsewhere map[string]json.RawMessage `json:"_claim_names"`
}

// person decides which account the token belongs to. Entra ID gives every
// application another subject, so its object ID is used, which SCIM knows too.
func (c claims) person(issuer, subject string) (accounts.External, error) {
	key := accounts.SSOKey(issuer, subject)
	if tenant, entra := settings.EntraTenant(issuer); entra {
		if !strings.EqualFold(c.Tenant, tenant) {
			return accounts.External{}, fmt.Errorf("ID token: tenant %q is not the configured one", c.Tenant)
		}
		if c.Object == "" {
			return accounts.External{}, errors.New("ID token: oid is missing, the scope profile is needed")
		}
		key = accounts.EntraKey(tenant, c.Object)
	} else if subject == "" {
		return accounts.External{}, errors.New("ID token: the subject is missing")
	}
	_, elsewhere := c.Elsewhere["groups"]
	return accounts.External{Key: key, Username: firstOf(c.Username, c.Email, subject), Name: firstOf(c.Name, c.Username, c.Email, subject),
		Email: c.Email, Department: c.Department, Groups: append(c.Roles, c.Groups...), GroupsMissing: elsewhere || c.HasGroups}, nil
}

func firstOf(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// Test checks whether the provider answers under the saved issuer address.
func (s *Service) Test(ctx context.Context) error {
	values, err := s.settings(ctx)
	if err != nil {
		return err
	}
	if values[settings.SSOIssuer] == "" {
		return errors.New(texts.SSONeedsIssuer.String())
	}
	_, err = oidc.NewProvider(client(ctx), values[settings.SSOIssuer])
	return err
}

// LogoutURL returns the address that ends the session at the provider, or
// nothing if this is switched off or the provider has none.
func (s *Service) LogoutURL(ctx context.Context, back string) (string, error) {
	config, provider, values, err := s.config(ctx, "")
	if err != nil || !values.Bool(settings.SSOLogout) {
		return "", err
	}
	var metadata struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return "", err
	}
	address, err := url.Parse(metadata.EndSession)
	if err != nil || address.Host == "" {
		return "", err
	}
	query := address.Query()
	query.Set("client_id", config.ClientID)
	query.Set("post_logout_redirect_uri", back)
	address.RawQuery = query.Encode()
	return address.String(), nil
}
