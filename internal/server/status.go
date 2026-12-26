package server

import (
	"net/http"
	"time"
)

type statusResponse struct {
	Pods []podInfo `json:"pods"`
}

type podInfo struct {
	Name     string    `json:"name"`
	Node     string    `json:"node"`
	Image    string    `json:"image"`
	Phase    string    `json:"phase"`
	Reason   string    `json:"reason"`
	Stopping bool      `json:"stopping"`
	Ready    bool      `json:"ready"`
	Restarts int       `json:"restarts"`
	Created  time.Time `json:"created"`
}

func (a *api) handleStatus(w http.ResponseWriter, r *http.Request) {
	pods, err := a.store.Pods(r.Context())
	if err != nil {
		a.clusterError(w, "list pods", err)
		return
	}
	resp := statusResponse{Pods: make([]podInfo, 0, len(pods))}
	for _, p := range pods {
		resp.Pods = append(resp.Pods, podInfo{
			Name: p.Name, Node: p.Node, Image: p.Image, Phase: p.Phase,
			Ready: p.Ready, Reason: p.Reason, Stopping: p.Stopping, Restarts: p.Restarts, Created: p.Created,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}
