package tui

import ()

// testAuthCheck is a provider's configured auth for the selector tests.
type testAuthCheck struct{ typ, source string }

func (c testAuthCheck) AuthCheckType() string   { return c.typ }
func (c testAuthCheck) AuthCheckSource() string { return c.source }

type oauthStatusProbe struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	AuthType     string           `json:"authType"`
	Subscription *bool            `json:"subscription,omitempty"`
	Status       *oauthStatusJSON `json:"status,omitempty"`
}

type oauthStatusJSON struct {
	Type   string `json:"type"`
	Source string `json:"source,omitempty"`
}
