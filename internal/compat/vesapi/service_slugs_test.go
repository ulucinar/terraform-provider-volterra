package vesapi

import "testing"

func TestServiceSlugForObject(t *testing.T) {
	tests := []struct {
		objectType string
		want       string
		wantOK     bool
	}{
		{objectType: "ves.io.schema.views.http_loadbalancer.Object", want: "config", wantOK: true},
		{objectType: "ves.io.schema.dns_zone.Object", want: "config/dns", wantOK: true},
		{objectType: "ves.io.schema.views.http_loadbalancer.StatusObject", wantOK: false},
		{objectType: "not-an-object", wantOK: false},
	}
	for _, test := range tests {
		t.Run(test.objectType, func(t *testing.T) {
			got, ok := ServiceSlugForObject(test.objectType)
			if got != test.want || ok != test.wantOK {
				t.Fatalf("ServiceSlugForObject(%q) = %q, %v; want %q, %v", test.objectType, got, ok, test.want, test.wantOK)
			}
		})
	}
}

func TestServiceSlugForRPC(t *testing.T) {
	tests := []struct {
		rpcFQN string
		want   string
		wantOK bool
	}{
		{rpcFQN: "ves.io.schema.namespace.NamespaceCustomAPI.SetActiveAlertPolicies", want: "config", wantOK: true},
		{rpcFQN: "ves.io.schema.api_credential.CustomAPI.Create", want: "web", wantOK: true},
		{rpcFQN: "ves.io.schema.unknown.CustomAPI.Get", wantOK: false},
		{rpcFQN: "malformed", wantOK: false},
	}
	for _, test := range tests {
		t.Run(test.rpcFQN, func(t *testing.T) {
			got, ok := ServiceSlugForRPC(test.rpcFQN)
			if got != test.want || ok != test.wantOK {
				t.Fatalf("ServiceSlugForRPC(%q) = %q, %v; want %q, %v", test.rpcFQN, got, ok, test.want, test.wantOK)
			}
		})
	}
}
