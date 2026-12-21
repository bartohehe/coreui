package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
)

type corefileResponse struct {
	Text            string           `json:"text"`
	ResourceVersion string           `json:"resourceVersion"`
	Analysis        corefileAnalysis `json:"analysis"`
}

type corefileAnalysis struct {
	// PluginsVersion is the CoreDNS version the plugin order comes from.
	PluginsVersion string `json:"pluginsVersion"`
	// Blocks are empty when the text cannot be parsed.
	Blocks []blockInfo `json:"blocks"`
	// Problems keep CoreDNS from loading the file, so they block saving.
	Problems []corefile.Problem `json:"problems"`
	// Reload tells whether CoreDNS picks up later changes by itself.
	Reload bool `json:"reload"`
}

type blockInfo struct {
	Label string   `json:"label"`
	Line  int      `json:"line"`
	Zones []string `json:"zones"`
	// Chain has the plugins in the order CoreDNS runs them.
	Chain []stepInfo `json:"chain"`
}

type stepInfo struct {
	Name       string `json:"name"`
	Args       string `json:"args"`
	Line       int    `json:"line"`
	Known      bool   `json:"known"`
	Supporting bool   `json:"supporting"`
	Moved      bool   `json:"moved"`
}

type corefileText struct {
	Text string `json:"text"`
}

type corefileUpdate struct {
	ResourceVersion string `json:"resourceVersion"`
	Text            string `json:"text"`
}

type corefileSaved struct {
	corefileResponse
	// RestartNeeded means the running CoreDNS will not notice the change.
	RestartNeeded bool `json:"restartNeeded"`
}

func (a *api) handleGetCorefile(w http.ResponseWriter, r *http.Request) {
	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	writeJSON(w, http.StatusOK, newCorefileResponse(cm))
}

// handleAnalyzeCorefile checks a text without saving it. The editor calls it
// while the user types, so the preview comes from the same parser that
// CoreDNS uses. It changes nothing and also works in read-only mode.
func (a *api) handleAnalyzeCorefile(w http.ResponseWriter, r *http.Request) {
	var body corefileText
	if readJSON(w, r, &body) {
		writeJSON(w, http.StatusOK, analyze(body.Text))
	}
}

func (a *api) handlePutCorefile(w http.ResponseWriter, r *http.Request) {
	var body corefileUpdate
	if !readJSON(w, r, &body) {
		return
	}
	if _, problems := corefile.Check(body.Text); len(problems) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{
			Code: "invalid_corefile", Message: "CoreDNS nie wczyta takiego Corefile.", Corefile: &problems[0],
		})
		return
	}
	before, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	after, err := a.store.UpdateConfigMap(r.Context(), body.ResourceVersion, store.CorefileKey, body.Text)
	if errors.Is(err, store.ErrConflict) {
		writeConflict(w)
		return
	}
	if err != nil {
		a.clusterError(w, "update ConfigMap", err)
		return
	}
	a.log.Info("corefile saved", "bytes", len(body.Text))

	// What counts is the configuration CoreDNS runs now, not the new one:
	// without reload in it, nothing watches the file.
	running, _ := corefile.Check(before.Data[store.CorefileKey])
	writeJSON(w, http.StatusOK, corefileSaved{
		corefileResponse: newCorefileResponse(after),
		RestartNeeded:    !corefile.HasPlugin(running, "reload"),
	})
}

func (a *api) handleRestart(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Restart(r.Context(), a.now()); err != nil {
		a.clusterError(w, "restart deployment", err)
		return
	}
	a.log.Info("deployment restarted", "deployment", a.cfg.Deployment)
	writeJSON(w, http.StatusOK, struct{}{})
}

func newCorefileResponse(cm store.ConfigMap) corefileResponse {
	text := cm.Data[store.CorefileKey]
	return corefileResponse{Text: text, ResourceVersion: cm.ResourceVersion, Analysis: analyze(text)}
}

func analyze(text string) corefileAnalysis {
	blocks, problems := corefile.Check(text)
	out := corefileAnalysis{
		PluginsVersion: corefile.PluginsVersion,
		Blocks:         make([]blockInfo, 0, len(blocks)),
		Problems:       append([]corefile.Problem{}, problems...), // [] and not null
		Reload:         corefile.HasPlugin(blocks, "reload"),
	}
	for _, b := range blocks {
		info := blockInfo{Label: strings.Join(b.Keys, ", "), Line: b.Line, Zones: b.Zones(), Chain: []stepInfo{}}
		for _, s := range b.Chain() {
			info.Chain = append(info.Chain, stepInfo{
				Name: s.Name, Args: strings.Join(s.Args, " "), Line: s.Line,
				Known: s.Known, Supporting: s.Supporting, Moved: s.Moved,
			})
		}
		out.Blocks = append(out.Blocks, info)
	}
	return out
}
