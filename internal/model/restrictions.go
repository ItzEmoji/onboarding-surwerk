package model

import (
	"errors"
	"net/netip"
	"slices"
)

// Restrictions limit where a token works. An empty field does not limit.
type Restrictions struct {
	CaseType     CaseType `json:"caseType,omitempty"`
	Departments  []int64  `json:"departments,omitempty"` // of the person in the case
	Lanes        []Role   `json:"lanes,omitempty"`
	OnlyAssigned bool     `json:"onlyAssigned,omitempty"` // tickets that the owner has taken or was given
	DeniedFrom   []string `json:"deniedFrom,omitempty"`   // networks; wins over APIToken.AllowedFrom
	PerMinute    int      `json:"perMinute,omitempty"`    // requests
}

// LimitedLanes are the lanes that a token can be limited to.
var LimitedLanes = slices.DeleteFunc(slices.Clone(AssignableRoles), func(role Role) bool { return role == RoleAdmin })

// LimitsTickets reports whether the token works only with some tickets of a case.
// It then sees only the parts of a case that belong to these tickets.
func (r Restrictions) LimitsTickets() bool { return len(r.Lanes) > 0 || r.OnlyAssigned }

// LimitsContent reports whether some cases or tickets are hidden from the token.
func (r Restrictions) LimitsContent() bool {
	return r.CaseType != "" || len(r.Departments) > 0 || r.LimitsTickets()
}

// aboutEverything are the permissions whose answers mix all cases, so no
// restriction to some of them could work.
var aboutEverything = []Permission{ViewMetrics, ListLog, ListOutbox, SendMessages, LoadSamples}

// Excludes reports whether the restrictions make a permission impossible.
func (r Restrictions) Excludes(permission Permission) bool {
	return r.LimitsContent() && slices.Contains(aboutEverything, permission)
}

// SeesCase reports whether a case is within the restrictions of the token. The
// restrictions to tickets are not part of it.
func (g Grant) SeesCase(c Case, employee Employee) bool {
	limits := g.Token.Restrictions
	return (limits.CaseType == "" || c.Type == limits.CaseType) &&
		(len(limits.Departments) == 0 || slices.Contains(limits.Departments, employee.DepartmentID))
}

// SeesTicket reports whether a ticket is within the restrictions of the token.
// The case has to be as well.
func (g Grant) SeesTicket(ticket Ticket) bool {
	limits := g.Token.Restrictions
	if len(limits.Lanes) > 0 && !slices.Contains(limits.Lanes, ticket.Role) {
		return false
	}
	return !limits.OnlyAssigned || ticket.AssigneeID != 0 && (ticket.AssigneeID == g.Owner.ID || ticket.AssigneeID == g.Owner.LinkedTo)
}

// ParseNetwork reads a single address or a network such as 192.168.1.0/24. Callers
// always arrive with their plain address, so an IPv4 address written as IPv6 is
// brought to that form, and a network that could never match is refused.
func ParseNetwork(text string) (netip.Prefix, error) {
	if address, err := netip.ParseAddr(text); err == nil {
		address = address.Unmap().WithZone("")
		return netip.PrefixFrom(address, address.BitLen()), nil
	}
	network, err := netip.ParsePrefix(text)
	if err == nil && network.Addr().Is4In6() {
		err = errors.New("an IPv4 network must be written as IPv4")
	}
	return network, err
}

// inNetworks reports whether one of the networks contains the address.
func inNetworks(networks []string, address netip.Addr) bool {
	return slices.ContainsFunc(networks, func(text string) bool {
		network, err := ParseNetwork(text)
		return err == nil && network.Contains(address)
	})
}

// WorksFrom reports whether the token may be used from an address. An excluded
// network wins over an allowed one.
func (t APIToken) WorksFrom(address netip.Addr) bool {
	if len(t.Restrictions.DeniedFrom) > 0 && (!address.IsValid() || inNetworks(t.Restrictions.DeniedFrom, address)) {
		return false
	}
	return len(t.AllowedFrom) == 0 || inNetworks(t.AllowedFrom, address)
}

// The names of the restrictions, as the API uses them.
const (
	LimitCaseType  = "caseType"
	LimitDepts     = "departments"
	LimitLanes     = "lanes"
	LimitAssigned  = "onlyAssigned"
	LimitAddresses = "addresses"
	LimitRequests  = "requestsPerMinute"
	LimitUntil     = "validUntil"
)

// Inherit gives a token the restrictions of the one that creates or changes it,
// wherever it has none of its own. If its own ones are wider, it returns the name
// of the first one.
func (t *APIToken) Inherit(parent APIToken) (wider string) {
	own, limits := &t.Restrictions, parent.Restrictions
	if own.CaseType == "" {
		own.CaseType = limits.CaseType
	}
	if len(own.Departments) == 0 {
		own.Departments = limits.Departments
	}
	if len(own.Lanes) == 0 {
		own.Lanes = limits.Lanes
	}
	if len(t.AllowedFrom) == 0 {
		t.AllowedFrom = parent.AllowedFrom
	}
	if own.PerMinute == 0 {
		own.PerMinute = limits.PerMinute
	}
	own.OnlyAssigned = own.OnlyAssigned || limits.OnlyAssigned
	for _, network := range limits.DeniedFrom {
		if !slices.Contains(own.DeniedFrom, network) {
			own.DeniedFrom = append(own.DeniedFrom, network)
		}
	}
	switch {
	case limits.CaseType != "" && own.CaseType != limits.CaseType:
		return LimitCaseType
	case len(limits.Departments) > 0 && !within(own.Departments, limits.Departments):
		return LimitDepts
	case len(limits.Lanes) > 0 && !within(own.Lanes, limits.Lanes):
		return LimitLanes
	case len(parent.AllowedFrom) > 0 && !networksWithin(t.AllowedFrom, parent.AllowedFrom):
		return LimitAddresses
	case limits.PerMinute > 0 && own.PerMinute > limits.PerMinute:
		return LimitRequests
	case !parent.ExpiresAt.IsZero() && (t.ExpiresAt.IsZero() || t.ExpiresAt.After(parent.ExpiresAt)):
		return LimitUntil
	}
	return ""
}

func within[T comparable](own, limits []T) bool {
	return !slices.ContainsFunc(own, func(value T) bool { return !slices.Contains(limits, value) })
}

func networksWithin(own, limits []string) bool {
	return !slices.ContainsFunc(own, func(text string) bool {
		inner, err := ParseNetwork(text)
		return err == nil && !slices.ContainsFunc(limits, func(text string) bool {
			outer, err := ParseNetwork(text)
			return err == nil && outer.Bits() <= inner.Bits() && outer.Contains(inner.Addr())
		})
	})
}
