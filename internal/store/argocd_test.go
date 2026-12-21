package store

import "testing"

func TestArgoCD(t *testing.T) {
	const tracking = "argocd.argoproj.io/tracking-id"
	type m = map[string]string
	tests := []struct {
		name                string
		labels, annotations m
		want                Certainty
		app                 string
	}{
		{"nothing", nil, nil, ArgoCDNo, ""},
		{"unrelated labels", m{"app": "coredns"}, m{"note": "x"}, ArgoCDNo, ""},
		{"tracking annotation", nil, m{tracking: "coredns:/ConfigMap:lan-dns/coredns-lan"}, ArgoCDCertain, "coredns"},
		{"application in another namespace", nil, m{tracking: "team_coredns:/ConfigMap:lan-dns/coredns-lan"}, ArgoCDCertain, "team_coredns"},
		{"tracking annotation copied from another object", nil, m{tracking: "coredns:/ConfigMap:lan-dns/other"}, ArgoCDNo, ""},
		{"broken tracking annotation", nil, m{tracking: "coredns"}, ArgoCDNo, ""},
		{"instance label of Argo CD", m{"argocd.argoproj.io/instance": "dns"}, nil, ArgoCDCertain, "dns"},
		{"instance annotation of Argo CD", nil, m{"argocd.argoproj.io/instance": "dns"}, ArgoCDCertain, "dns"},
		{"common instance label", m{"app.kubernetes.io/instance": "dns"}, nil, ArgoCDLikely, "dns"},
		{"annotation wins over the common label", m{"app.kubernetes.io/instance": "release"},
			m{tracking: "coredns:/ConfigMap:lan-dns/coredns-lan"}, ArgoCDCertain, "coredns"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, app := ConfigMap{Labels: tt.labels, Annotations: tt.annotations}.ArgoCD("lan-dns", "coredns-lan")
			if got != tt.want || app != tt.app {
				t.Errorf("got %q %q, want %q %q", got, app, tt.want, tt.app)
			}
		})
	}
}
