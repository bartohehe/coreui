package store

import "strings"

// Certainty says how sure the panel is that Argo CD manages the ConfigMap.
type Certainty string

// The values of Certainty.
const (
	// ArgoCDNo means there is no trace of Argo CD.
	ArgoCDNo Certainty = ""
	// ArgoCDLikely means a label Argo CD may have set, but Helm sets the
	// same one.
	ArgoCDLikely Certainty = "likely"
	// ArgoCDCertain means a mark only Argo CD leaves.
	ArgoCDCertain Certainty = "certain"
)

// ArgoCD tells whether Argo CD manages the ConfigMap, and for which
// Application.
//
// It matters because Argo CD writes the state from git back over changes
// made anywhere else. Which mark it leaves depends on its
// application.resourceTrackingMethod setting: an annotation (the default
// since version 3) or a label (the default before).
func (cm ConfigMap) ArgoCD(namespace, name string) (Certainty, string) {
	// "<application>:<group>/<kind>:<namespace>/<name>", and ConfigMap is in
	// the core group, whose name is empty. Argo CD ignores the annotation
	// when it names another object, for example after somebody copied it.
	id := cm.Annotations["argocd.argoproj.io/tracking-id"]
	if app, ok := strings.CutSuffix(id, ":/ConfigMap:"+namespace+"/"+name); ok && app != "" {
		return ArgoCDCertain, app
	}
	const instance = "argocd.argoproj.io/instance"
	for _, app := range []string{cm.Labels[instance], cm.Annotations[instance]} {
		if app != "" {
			return ArgoCDCertain, app
		}
	}
	if app := cm.Labels["app.kubernetes.io/instance"]; app != "" {
		return ArgoCDLikely, app
	}
	return ArgoCDNo, ""
}
