package wordfencereport

// Catalog transcribes the submission dropdown supplied by the operator on
// 2026-12-31. Presence here does not make a type eligible for bounty research.
type VulnerabilityType struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group"`
}

func Catalog() []VulnerabilityType {
	groups := []struct {
		name    string
		entries [][2]string
	}{
		{"Authentication & Authorization", [][2]string{{"50", "2-Factor Authentication Bypass"}, {"3", "Account Takeover (Admin)"}, {"4", "Account Takeover (Limited/User)"}, {"53", "Arbitrary Options Deletion"}, {"51", "Arbitrary Options Update (ONLY USE IF DEFAULT_ROLE CAN BE UPDATED)"}, {"1", "Authentication Bypass (Admin)"}, {"2", "Authentication Bypass (Non-Admin)"}, {"12", "Insecure Direct Object Reference (IDOR) with Availability Impact"}, {"10", "Insecure Direct Object Reference (IDOR) with Confidentiality Impact"}, {"11", "Insecure Direct Object Reference (IDOR) with Integrity Impact"}, {"52", "Limited Options Update"}, {"9", "Missing Authorization with Availability Impact"}, {"7", "Missing Authorization with Confidentiality Impact"}, {"8", "Missing Authorization with Integrity Impact"}, {"5", "Privilege Escalation (Admin)"}, {"6", "Privilege Escalation (Non-Admin)"}, {"54", "Settings Update"}}},
		{"Business Logic & Financial Abuse", [][2]string{{"46", "Business Logic Abuse (Non-Payment)"}, {"45", "Payment / Checkout Manipulation"}}},
		{"Content & Configuration Manipulation", [][2]string{{"39", "Arbitrary Content Deletion"}, {"38", "Arbitrary Content Modification"}, {"41", "Plugin / Theme Installation or Activation"}, {"40", "Settings / Configuration Changes"}}},
		{"Cross-Site Vulnerabilities", [][2]string{{"24", "Cross-Site Request Forgery (CSRF) with Availability Impact"}, {"22", "Cross-Site Request Forgery (CSRF) with Confidentiality Impact"}, {"23", "Cross-Site Request Forgery (CSRF) with Integrity Impact"}, {"21", "Reflected Cross-Site Scripting (XSS)"}, {"20", "Stored Cross-Site Scripting (XSS)"}}},
		{"Data Exposure & Information Disclosure", [][2]string{{"35", "Content Disclosure (Private Content)"}, {"37", "Credential / Secret Disclosure"}, {"36", "General Information Disclosure"}, {"34", "Unauthorized Data Access (PII / User Data)"}}},
		{"File System Access", [][2]string{{"32", "Arbitrary File Deletion (Non-PHP)"}, {"31", "Arbitrary File Deletion (PHP Included)"}, {"28", "Arbitrary File Read / Download (Non-PHP)"}, {"27", "Arbitrary File Read / Download (PHP Included)"}, {"25", "Arbitrary File Upload (Leading to RCE)"}, {"30", "Arbitrary File Write / Overwrite (Non-PHP)"}, {"29", "Arbitrary File Write / Overwrite (PHP Included)"}, {"33", "Directory Traversal"}, {"26", "Limited File Upload (Non-RCE Impact)"}}},
		{"Injection & Code Execution", [][2]string{{"48", "Arbitrary Shortcode Execution"}, {"49", "IP Spoofing"}, {"17", "Local File Inclusion (LFI) - Arbitrary"}, {"18", "Local File Inclusion (LFI) - PHP Files Only"}, {"16", "PHP Object Injection w/o Gadget"}, {"15", "Remote Code Execution / Code Injection"}, {"19", "Remote File Inclusion (RFI)"}, {"14", "SQL Injection (Full Access - DB Read/Write)"}, {"13", "SQL Injection (Standard DB Read)"}}},
		{"Malicious Developer Behavior", [][2]string{{"47", "Intentional Backdoors Accessible by Threat Actors"}}},
		{"Server & Network Abuse", [][2]string{{"44", "Denial of Service (DoS)"}, {"43", "Open Redirect / Phishing"}, {"42", "Server-Side Request Forgery (SSRF)"}}},
	}
	out := []VulnerabilityType{}
	for _, g := range groups {
		for _, e := range g.entries {
			out = append(out, VulnerabilityType{e[0], e[1], g.name})
		}
	}
	return out
}

func (d *Details) Normalize() {
	for _, t := range Catalog() {
		if t.ID == d.VulnerabilityTypeID {
			d.VulnerabilityType = t.Label
			break
		}
	}
}
