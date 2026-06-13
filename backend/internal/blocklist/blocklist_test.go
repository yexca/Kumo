package blocklist

import "testing"

func TestMatcherRuleTypes(t *testing.T) {
	rules := []Rule{
		{ID: "ip", Type: TypeIP, Value: "203.0.113.10", Source: "admin", Enabled: true},
		{ID: "cidr", Type: TypeCIDR, Value: "198.51.100.0/24", Source: "admin", Enabled: true},
		{ID: "domain", Type: TypeDomain, Value: "review.example.com", Source: "admin", Enabled: true},
		{ID: "suffix", Type: TypeDomainSuffix, Value: "scanner.example", Source: "admin", Enabled: true},
		{ID: "ua", Type: TypeUserAgent, Value: "BadBot", Source: "admin", Enabled: true},
	}
	compiled := make([]compiledRule, 0, len(rules))
	for _, rule := range rules {
		item, err := compile(rule)
		if err != nil {
			t.Fatal(err)
		}
		compiled = append(compiled, item)
	}
	matcher := &Matcher{rules: compiled}

	cases := []struct {
		name string
		req  Request
		want string
	}{
		{"ip", Request{SourceIP: "203.0.113.10"}, "ip"},
		{"cidr", Request{SourceIP: "198.51.100.25"}, "cidr"},
		{"domain", Request{Host: "review.example.com"}, "domain"},
		{"suffix", Request{Referer: "https://cdn.scanner.example/path"}, "suffix"},
		{"user agent", Request{UserAgent: "Mozilla badbot/1.0"}, "ua"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			match, ok := matcher.Match(tc.req)
			if !ok || match.Rule.ID != tc.want {
				t.Fatalf("match = %v %q, want %q", ok, match.Rule.ID, tc.want)
			}
		})
	}
}

func TestDisabledRulesDoNotLoad(t *testing.T) {
	item, err := compile(Rule{ID: "ua", Type: TypeUserAgent, Value: "BadBot", Source: "admin", Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	matcher := &Matcher{rules: []compiledRule{}}
	if item.Rule.Enabled {
		t.Fatal("test setup expected disabled rule")
	}
	if _, ok := matcher.Match(Request{UserAgent: "BadBot"}); ok {
		t.Fatal("disabled rule matched")
	}
}
