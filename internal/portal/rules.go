package portal

// This file is the single place every legal citation in the tool lives. A
// verdict, a notice or a warning that quotes a rule reads it from here, so
// there is exactly one copy of each rule's name, what it says, where it is
// sourced and whether that source was confirmed. Nothing in this file is a
// value the tool computes with; it is only the words shown to the operator so
// that no verdict is ever a bare yes or no (see eligibility.go).
//
// Confirmed means a second person checked the source on the date shown.
// Unverified means the figure is editable and the tool marks it so in the UI,
// never presenting a guessed number as settled. No section, form or rate that
// could not be stated with confidence appears here.

// Rule is one cited regulation.
type Rule struct {
	// ID is a short stable key the rest of the code refers to.
	ID string `json:"id"`
	// Name is the regulation's real name and number.
	Name string `json:"name"`
	// Says is a plain-language summary of the part the tool relies on.
	Says string `json:"says"`
	// Source is the URL the summary was taken from.
	Source string `json:"source"`
	// Checked is the ISO date the source was last confirmed.
	Checked string `json:"checked"`
	// Confirmed is true when a named source was read and agreed; false means
	// the figure is editable and shown as unverified.
	Confirmed bool `json:"confirmed"`
}

// Rules are the regulations this tool cites, keyed by ID. The DPDP and TRAI
// entries carry the dates and framing from the catalogue's law_check, verified
// 22 December 2026; the RA 10173 entry was confirmed against privacy.gov.ph on
// 29 December 2026.
var Rules = map[string]Rule{
	"dpdp": {
		ID:   "dpdp",
		Name: "Digital Personal Data Protection Act, 2023 & DPDP Rules, 2025 (India)",
		Says: "The main duties — notice, consent, security, breach reporting and the " +
			"rights of the person whose data you hold — are not in force yet. The rules " +
			"were notified in November 2025 but these duties start eighteen months later, " +
			"given as 13 May 2027. Until then the older section 43A of the IT Act and the " +
			"2011 sensitive-data rules apply. Build for May 2027; it is not required of you now.",
		Source:    "https://www.meity.gov.in/static/uploads/2025/11/53450e6e5dc0bfa85ebd78686cadad39.pdf",
		Checked:   "2026-12-22",
		Confirmed: true,
	},
	"dpdp_retention": {
		ID:   "dpdp_retention",
		Name: "DPDP Rules, 2025 — minimum retention (India)",
		Says: "When a person asks you to erase their data, stop using it, but keep the " +
			"record and the processing log for at least one year from the processing " +
			"before you erase it. So erasure is not instant deletion: it is stop-using-now, " +
			"delete-after-the-minimum.",
		Source:    "https://www.meity.gov.in/static/uploads/2025/11/53450e6e5dc0bfa85ebd78686cadad39.pdf",
		Checked:   "2026-12-22",
		Confirmed: true,
	},
	"trai": {
		ID:   "trai",
		Name: "TCCCPR, 2018 (TRAI), as amended to 2026 (India)",
		Says: "A promotional SMS may go only from a registered sender name (header) ending " +
			"-P, using a registered template, and only to a number whose consent is recorded " +
			"on the telecom operators' DLT system. Consent taken on paper or in an app counts " +
			"only if it can be verified and is recorded there. A phone number collected for " +
			"WiFi or billing is not marketing consent. An enquiry allows messages for only 7 days.",
		Source:    "https://www.trai.gov.in/sites/default/files/2026-11/CR_10112026.pdf",
		Checked:   "2026-12-22",
		Confirmed: true,
	},
	"ra10173": {
		ID:   "ra10173",
		Name: "Data Privacy Act of 2012 (Republic Act No. 10173, Philippines)",
		Says: "Personal information is processed lawfully with the consent of the data " +
			"subject — consent being a freely given, specific and informed indication of will " +
			"(section 3(b)). Consent given for one purpose is not consent for another, and it " +
			"can be withdrawn. Section 16 gives the data subject the rights to be informed, to " +
			"object, to access, to correct, and to suspend, withdraw or order the blocking, " +
			"removal or destruction of their data. The National Privacy Commission enforces the Act.",
		Source:    "https://www.privacy.gov.ph/data-privacy-act/",
		Checked:   "2026-12-29",
		Confirmed: true,
	},
}

// RuleList returns the rules in a stable order for display.
func RuleList() []Rule {
	order := []string{"dpdp", "dpdp_retention", "trai", "ra10173"}
	out := make([]Rule, 0, len(order))
	for _, id := range order {
		out = append(out, Rules[id])
	}
	return out
}
