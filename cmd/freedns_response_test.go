package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDNSRecordListAddresses(t *testing.T) {
	for _, tc := range []struct{ recordType, address string }{
		{"A", "192.0.2.10"},
		{"AAAA", "2001:db8::10"},
	} {
		for _, format := range []string{"table", "json"} {
			t.Run(tc.recordType+"/"+format, func(t *testing.T) {
				// Keep the fields required by the previous SDK so this also
				// reproduces the rendering regression against that version.
				body := fmt.Sprintf(`[{"Line":1,"name":"www.example.test.","ttl":3600,
					"type":%q,"address":%q,"cname":"","exchange":"","preference":0,
					"txtdata":"","unencoded":"","target":"","priority":0,"weight":0,
					"port":0,"flag":0,"tag":"","value":""}]`, tc.recordType, tc.address)
				out, err := runResponseCommand(t,
					"freedns record list --domain example.test --source internal", format, body)
				if err != nil {
					t.Fatal(err)
				}
				if format == "json" {
					var records []map[string]any
					if err := json.Unmarshal([]byte(out), &records); err != nil {
						t.Fatal(err)
					}
					if len(records) != 1 || records[0]["address"] != tc.address {
						t.Fatalf("address missing from JSON: %s", out)
					}
					return
				}
				want := "LINE TYPE NAME TTL ADDRESS 1 " + tc.recordType + " www.example.test. 3600 " + tc.address
				if got := strings.Join(strings.Fields(out), " "); got != want {
					t.Errorf("table = %q, want %q", got, want)
				}
			})
		}
	}
}

func TestDNSRecordListWithoutAddress(t *testing.T) {
	out, err := runResponseCommand(t,
		"freedns record list --domain example.test --source internal", "table",
		`[{"Line":2,"name":"example.test.","ttl":3600,"type":"TXT","txtdata":"example"}]`)
	if err != nil {
		t.Fatal(err)
	}
	want := "LINE TYPE NAME TTL ADDRESS 2 TXT example.test. 3600 <none>"
	if got := strings.Join(strings.Fields(out), " "); got != want {
		t.Errorf("table = %q, want %q", got, want)
	}
}

const externalWaiting = `{"domain":"example.test","status":"waiting_for_proof",
	"nameservers":["dns01.example.net","dns06.example.net"],"txt_name":"_proof.example.test",
	"txt_value":"abc123","ends_at":"2027-01-16T10:00:00Z"}`

func TestExternalDomainAdd(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want, not  []string
	}{
		{"waiting", externalWaiting,
			[]string{"waiting_for_proof", "dns01.example.net", "dns06.example.net", "_proof.example.test", "abc123",
				"This request ends at 2027-01-16T10:00:00Z", "instead of all the others", "freedns external list"}, nil},
		{"support", strings.Replace(externalWaiting, "waiting_for_proof", "contact_support", 1),
			[]string{"contact_support", "Contact support"}, []string{"dns01.example.net", "abc123"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runResponseCommand(t, "freedns external add example.test", "table", tc.body)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "waiting" {
				copyAt := strings.Index(out, "copy your records")
				if strings.Index(out, "abc123") >= copyAt || copyAt >= strings.Index(out, "dns01.example.net") {
					t.Errorf("show how to preserve working DNS before changing nameservers: %s", out)
				}
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("output misses %q:\n%s", want, out)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(out, not) {
					t.Errorf("output has %q:\n%s", not, out)
				}
			}
		})
	}
	t.Run("json", func(t *testing.T) {
		out, err := runResponseCommand(t, "freedns external add example.test", "json", externalWaiting)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil || got["txt_value"] != "abc123" {
			t.Fatalf("JSON = %s, error = %v", out, err)
		}
	})
}

// The API answers with the ASCII name of the registered domain, also for a pasted
// URL. An error here would hide that the domain was added.
func TestExternalDomainNormalizedName(t *testing.T) {
	for _, tc := range []struct{ given, returned string }{
		{"Example.Test.", "example.test"},
		{"b\u00fccher.test", "xn--bcher-kva.test"},
		{"https://example.test/", "example.test"},
	} {
		out, err := runResponseCommand(t, "freedns external add "+tc.given, "table",
			strings.Replace(externalWaiting, `"example.test"`, `"`+tc.returned+`"`, 1))
		if err != nil || !strings.Contains(out, tc.returned+": waiting_for_proof") {
			t.Errorf("%s: out = %q, err = %v", tc.given, out, err)
		}
	}
}

func TestExternalDomainInvalidResponses(t *testing.T) {
	const add = "freedns external add example.test"
	for _, tc := range []struct{ name, command, body string }{
		{"no domain", add, strings.Replace(externalWaiting, `"example.test"`, `""`, 1)},
		{"no nameservers", add, strings.Replace(externalWaiting, `["dns01.example.net","dns06.example.net"]`, "[]", 1)},
		{"blank nameserver", add, strings.Replace(externalWaiting, "dns01.example.net", " ", 1)},
		{"no confirmation", "freedns external remove example.test", `{"message":null}`},
	} {
		for _, format := range []string{"table", "json"} {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				out, err := runResponseCommand(t, tc.command, format, tc.body)
				if err == nil || out != "" {
					t.Errorf("out = %q, err = %v, want an error without success output", out, err)
				}
			})
		}
	}
}

func TestExternalDomainList(t *testing.T) {
	out, err := runResponseCommand(t, "freedns external list", "table", "["+externalWaiting+`,
		{"domain":"ready.test","status":"waiting_for_nameservers","nameservers":["dns03.example.net","dns08.example.net"],
		"txt_name":null,"txt_value":null,"ends_at":"2027-01-17T10:00:00Z"},
		{"domain":"used.test","status":"active","nameservers":["dns02.example.net","dns07.example.net"],
		"txt_name":null,"txt_value":null,"ends_at":null}]`)
	if err != nil {
		t.Fatal(err)
	}
	want := "DOMAIN STATUS NAMESERVERS DEADLINE " +
		"example.test waiting_for_proof dns01.example.net, dns06.example.net request expires 2027-01-16T10:00:00Z " +
		"ready.test waiting_for_nameservers dns03.example.net, dns08.example.net zone removed 2027-01-17T10:00:00Z " +
		"used.test active dns02.example.net, dns07.example.net <none> " +
		"DOMAIN TXT RECORD FOR PROOF OF CONTROL example.test _proof.example.test TXT abc123"
	if got := strings.Join(strings.Fields(out), " "); got != want {
		t.Errorf("table = %q, want %q", got, want)
	}
}

func TestExternalDomainEmptyList(t *testing.T) {
	out, err := runResponseCommand(t, "freedns external list", "json", "[]")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Errorf("empty list = %q, err = %v", out, err)
	}
}
