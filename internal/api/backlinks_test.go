package api

import "testing"

func TestLinksTo(t *testing.T) {
	const from = "ops/guides/start"
	cases := []struct {
		name, body, target string
		want               bool
	}{
		{"plain", "see [Deploy](/doc/ops/deploy).", "ops/deploy", true},
		{"heading", "[Deploy](/doc/ops/deploy#rollback)", "ops/deploy", true},
		{"link title", `[Deploy](/doc/ops/deploy "How to")`, "ops/deploy", true},
		{"trailing slash", "[Deploy](/doc/ops/deploy/)", "ops/deploy", true},
		{"second link", "[A](/doc/a) [Deploy](/doc/ops/deploy)", "ops/deploy", true},
		{"encoded", "[Mine](/doc/ops/my%20page)", "ops/my page", true},
		{"relative", "[Deploy](../deploy)", "ops/deploy", true},
		{"home", "[Home](/)", "", true},
		{"home as doc", "[Home](/doc/)", "", true},
		{"longer path", "[Deploy](/doc/ops/deploy-old)", "ops/deploy", false},
		{"child page", "[Deploy](/doc/ops/deploy/linux)", "ops/deploy", false},
		{"other section", "[Deploy](/doc/dev/deploy)", "ops/deploy", false},
		{"other site", "[Deploy](https://example.com/doc/ops/deploy)", "ops/deploy", false},
		{"not a link", "the page /doc/ops/deploy", "ops/deploy", false},
		{"own heading", "[Up](#deploy)", from, false},
		{"broken address", "[X](/doc/%zz) [Deploy](/doc/ops/deploy)", "ops/deploy", true},
		{"file", "![x](/api/files/assets/abc/deploy.png)", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := linksTo(tc.body, from, tc.target); got != tc.want {
				t.Errorf("linksTo(%q, %q) = %v, want %v", tc.body, tc.target, got, tc.want)
			}
		})
	}
}
