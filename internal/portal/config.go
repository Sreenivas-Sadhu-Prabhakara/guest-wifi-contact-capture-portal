package portal

import (
	"fmt"
	"net/url"
	"strings"
)

// Region decides which privacy regime's figures the tool cites as the basis for
// a retention or enquiry window. The two markets this catalogue serves have
// different law: India's DPDP carries a one-year minimum retention and TRAI a
// seven-day enquiry window, both sourced; the Philippines' Data Privacy Act
// fixes neither number, so there those windows are the operator's own policy
// and the tool says so rather than borrowing India's figures.
type Region string

const (
	India       Region = "IN"
	Philippines Region = "PH"
)

// ParseRegion validates a region code from the form, rather than trusting
// whatever an <option> submitted.
func ParseRegion(raw string) (Region, error) {
	switch Region(strings.ToUpper(strings.TrimSpace(raw))) {
	case India:
		return India, nil
	case Philippines:
		return Philippines, nil
	default:
		return "", fmt.Errorf("%q is not a region: use IN or PH", raw)
	}
}

// Label is the region's name for display.
func (r Region) Label() string {
	switch r {
	case India:
		return "India"
	case Philippines:
		return "Philippines"
	default:
		return string(r)
	}
}

// Config is the operator's portal: the branding a guest sees, which contact
// fields the splash asks for, the consent wording shown, and the two windows
// the tool counts in days. It is master data: it can be edited, but a change to
// a window never rewrites a past capture, because each capture carries its own
// snapshot of the windows that governed it (see Event.EnquiryDays /
// RetentionDays).
type Config struct {
	BusinessName string `json:"businessName"`
	Region       Region `json:"region"`
	Tagline      string `json:"tagline"`

	// AskName/Email/Phone choose the splash fields. At least one of email or
	// phone must be asked, or there is no contact to capture.
	AskName  bool `json:"askName"`
	AskEmail bool `json:"askEmail"`
	AskPhone bool `json:"askPhone"`

	// ConsentText is the privacy notice the guest agrees to. The splash will
	// not capture anyone until the operator has written one: a contact taken
	// with no notice shown is exactly the thing the law forbids.
	ConsentText string `json:"consentText"`

	// MarketingOptInText labels the optional, separate marketing consent. A
	// blank marketing opt-in means the splash does not offer marketing at all.
	MarketingOptInText string `json:"marketingOptInText"`

	// WifiInstructions is shown after a capture — the password, or "you're
	// online". ReviewURL/ReviewPrompt drive the review request. None of these
	// cause an outbound call; the review link is one the guest taps themselves.
	WifiInstructions string `json:"wifiInstructions"`
	ReviewURL        string `json:"reviewUrl"`
	ReviewPrompt     string `json:"reviewPrompt"`

	// EnquiryDays and RetentionDays are the two windows, in whole days. Their
	// defaults and whether they are a sourced figure or the operator's own
	// policy depend on Region (see EnquiryBasis / RetentionBasis).
	EnquiryDays   int `json:"enquiryDays"`
	RetentionDays int `json:"retentionDays"`
}

// DefaultConfig is an empty, safe starting point. It asks for name, email and
// phone, carries India's sourced windows, and has no consent text yet, so the
// splash refuses to capture until the operator configures it.
func DefaultConfig() Config {
	return Config{
		Region:             India,
		AskName:            true,
		AskEmail:           true,
		AskPhone:           true,
		MarketingOptInText: "Yes, you may email or message me about offers and news for booking direct.",
		ReviewPrompt:       "Enjoyed your stay? A quick review helps other guests find us.",
		EnquiryDays:        7,
		RetentionDays:      365,
	}
}

// EnquiryBasis returns the rule that governs the enquiry window in this region,
// and whether that figure is a sourced statutory one or the operator's policy.
func (c Config) EnquiryBasis() (ruleID string, sourced bool) {
	if c.Region == India {
		return "trai", true
	}
	return "operator_policy", false
}

// RetentionBasis returns the rule that governs the minimum retention in this
// region, and whether the figure is sourced or the operator's policy.
func (c Config) RetentionBasis() (ruleID string, sourced bool) {
	if c.Region == India {
		return "dpdp_retention", true
	}
	return "operator_policy", false
}

// Validate refuses a configuration that would let the splash misbehave.
func (c *Config) Validate() error {
	c.BusinessName = strings.TrimSpace(c.BusinessName)
	if c.BusinessName == "" {
		return fmt.Errorf("the portal needs a business name to show on the splash")
	}
	if _, err := ParseRegion(string(c.Region)); err != nil {
		return err
	}
	if !c.AskEmail && !c.AskPhone {
		return fmt.Errorf("the splash must ask for an email or a phone, or there is no contact to capture")
	}
	if c.EnquiryDays < 0 || c.EnquiryDays > 3650 {
		return fmt.Errorf("the enquiry window must be between 0 and 3650 days")
	}
	if c.RetentionDays < 0 || c.RetentionDays > 36500 {
		return fmt.Errorf("the minimum retention must be between 0 and 36500 days")
	}
	if c.ReviewURL != "" {
		u, err := url.Parse(strings.TrimSpace(c.ReviewURL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("the review link must be a full http(s) URL, or left blank")
		}
		c.ReviewURL = u.String()
	}
	return nil
}

// Ready reports whether the splash can capture: it needs a business name and a
// consent notice. The dashboard shows this so the operator knows the guest page
// is live rather than refusing everyone.
func (c Config) Ready() bool {
	return strings.TrimSpace(c.BusinessName) != "" && strings.TrimSpace(c.ConsentText) != ""
}

// OffersMarketing reports whether the splash shows the optional marketing
// opt-in at all.
func (c Config) OffersMarketing() bool {
	return strings.TrimSpace(c.MarketingOptInText) != ""
}
