package main

import "strings"

// Google publishes one set of policy templates for both Chromium and Google
// Chrome, and nothing in them says which policies only do something in Google
// Chrome. The rules below are therefore curated by hand: they tag the policies
// that drive Google services or Google-only components which open-source
// Chromium builds do not ship (Gemini and other generative AI features, Google
// Lens, Chrome Enterprise cloud management, Chrome Remote Desktop, and Google
// account sign-in and sync).
//
// The rules run every time the templates are parsed, so policies Google adds
// later with a matching name or category are tagged too. Review the list when
// Google adds a new family of Chrome-only policies. Tests check that every rule
// still matches at least one policy, so stale entries show up.

// chromeOnlyRule tags policies whose name or category matches.
type chromeOnlyRule struct {
	Category string // exact category
	Prefix   string // name prefix
	Name     string // exact name
	Reason   string
}

const (
	reasonAI     = "Uses Google's generative AI services (Gemini and similar), which only Google Chrome includes."
	reasonLens   = "Uses Google Lens or Google Search features that only Google Chrome includes."
	reasonCloud  = "Part of Chrome Enterprise cloud management, which only Google Chrome supports."
	reasonRemote = "Configures the Chrome Remote Desktop host, a separate Google component that Chromium does not use."
	reasonSignin = "Controls Google account sign-in or sync, which Chromium builds do not offer (they have no Google API access)."
	reasonScan   = "Uses Chrome Enterprise content analysis, which only Google Chrome supports."
)

var chromeOnlyRules = []chromeOnlyRule{
	// Generative AI: the whole category, plus name families in case Google files
	// a new one elsewhere.
	{Category: "Generative AI", Reason: reasonAI},
	{Prefix: "Gemini", Reason: reasonAI},
	{Prefix: "GenAI", Reason: reasonAI},
	{Prefix: "HelpMeWrite", Reason: reasonAI},
	{Prefix: "TabCompare", Reason: reasonAI},
	{Prefix: "CreateThemes", Reason: reasonAI},
	{Prefix: "DevToolsGenAi", Reason: reasonAI},
	{Prefix: "AutofillGenAi", Reason: reasonAI},
	{Name: "AIModeSettings", Reason: reasonAI},
	{Name: "BuiltInAIAPIsEnabled", Reason: reasonAI},

	// Google Lens and Google Search side panel.
	{Prefix: "Lens", Reason: reasonLens},
	{Name: "GoogleSearchSidePanelEnabled", Reason: reasonLens},
	{Name: "EnterpriseSearchAggregatorSettings", Reason: reasonLens},

	// Chrome Enterprise cloud management.
	{Prefix: "CloudManagementEnrollment", Reason: reasonCloud},
	{Prefix: "CloudPolicy", Reason: reasonCloud},
	{Prefix: "CloudUserPolicy", Reason: reasonCloud},
	{Name: "SafeBrowsingDeepScanningEnabled", Reason: reasonScan},

	// Chrome Remote Desktop.
	{Prefix: "RemoteAccessHost", Reason: reasonRemote},

	// Google account sign-in and sync.
	{Name: "BrowserSignin", Reason: reasonSignin},
	{Name: "ForceBrowserSignin", Reason: reasonSignin},
	{Name: "SigninAllowed", Reason: reasonSignin},
	{Name: "SigninInterceptionEnabled", Reason: reasonSignin},
	{Name: "RestrictSigninToPattern", Reason: reasonSignin},
	{Name: "ManagedAccountsSigninRestriction", Reason: reasonSignin},
	{Name: "ProfileSeparationDomainExceptionList", Reason: reasonSignin},
	{Name: "RestrictPdfSaveToGoogleDriveAccountsToPattern", Reason: reasonSignin},
	{Name: "SyncDisabled", Reason: reasonSignin},
	{Name: "SyncTypesListDisabled", Reason: reasonSignin},
}

func (r chromeOnlyRule) matches(p *Policy) bool {
	switch {
	case r.Name != "":
		return p.Name == r.Name
	case r.Prefix != "":
		return strings.HasPrefix(p.Name, r.Prefix)
	case r.Category != "":
		return p.Category == r.Category
	}
	return false
}

// markChromeOnly sets ChromeOnly on every policy a rule matches. The first
// matching rule gives the reason.
func markChromeOnly(list []Policy) {
	for i := range list {
		p := &list[i]
		for _, r := range chromeOnlyRules {
			if r.matches(p) {
				p.ChromeOnly = true
				p.ChromeOnlyReason = r.Reason
				break
			}
		}
	}
}
