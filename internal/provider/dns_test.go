package provider

import (
	"testing"

	"github.com/valgridhq/terraform-provider-valgrid/internal/client"
)

func TestCanonicalRecord(t *testing.T) {
	tests := []struct {
		recordType, content, want string
		ok                        bool
	}{
		{"A", " 10.0.0.1 ", "10.0.0.1", true},
		{"A", "2001:db8::1", "", false},
		{"AAAA", "2001:DB8:0::1", "2001:db8::1", true},
		{"AAAA", "10.0.0.1", "", false},
		{"CNAME", "WWW.Example.internal.", "www.example.internal.", true},
		{"CNAME", "a b", "", false},
		{"MX", "010   Mail.example.internal.", "10 mail.example.internal.", true},
		{"MX", "70000 mail", "", false},
		{"SRV", "10 5 5060 SIP.example.internal.", "10 5 5060 sip.example.internal.", true},
		{"SRV", "10 5 sip.example.internal.", "", false},
		{"CAA", `0 ISSUE "letsencrypt.org"`, `0 issue "letsencrypt.org"`, true},
		{"CAA", `0 is-sue "x"`, "", false},
		{"TXT", "v=spf1 -all", "v=spf1 -all", true},
		{"TXT", "bad\x01", "", false},
		{"SOA", "x", "", false},
	}
	for _, tt := range tests {
		got, ok := canonicalRecord(tt.recordType, tt.content)
		if ok != tt.ok || got != tt.want {
			t.Errorf("canonicalRecord(%q, %q) = %q, %v; want %q, %v", tt.recordType, tt.content, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNames(t *testing.T) {
	for name, want := range map[string]bool{
		"www": true, "@": true, "": true, "*.apps": true, "_sip._tcp": true, "WWW": true,
		"www.corp.internal.": false, "a..b": false, "-bad": false, "apps.*": false,
	} {
		if got := validRRSetName(name); got != want {
			t.Errorf("validRRSetName(%q) = %v, want %v", name, got, want)
		}
	}
	for name, want := range map[string]bool{
		"corp.internal": true, "Corp.Internal.": true, "corp": true, "": false, "_x.internal": false, "a b": false,
	} {
		if got := validZoneName(name); got != want {
			t.Errorf("validZoneName(%q) = %v, want %v", name, got, want)
		}
	}
	if !validHostmaster("dns_admin.corp.internal") {
		t.Error("hostmaster mailboxes may contain underscores")
	}
	if rrsetName.normalize("") != "@" || rrsetName.normalize(" WWW ") != "www" {
		t.Error("rrset names are compared lower-cased, with \"\" as the apex")
	}
	if domainName.normalize("Corp.Internal.") != "corp.internal" {
		t.Error("domain names are compared lower-cased without a trailing dot")
	}
}

func TestReconcileRecords(t *testing.T) {
	stored := []client.Record{
		{Content: "2001:db8::1"},
		{Content: "2001:db8::2"},
		{Content: "2001:db8::3", Disabled: true},
	}
	got := reconcileRecords("AAAA", stored, []string{"2001:DB8::1", "not a record"})
	want := []string{"2001:DB8::1", "2001:db8::2"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
