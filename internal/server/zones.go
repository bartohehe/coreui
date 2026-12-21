package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/miekg/dns"

	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/zone"
)

type zoneResponse struct {
	Name            string        `json:"name"`
	ResourceVersion string        `json:"resourceVersion"`
	Serial          uint32        `json:"serial"`
	NextSerial      uint32        `json:"nextSerial"`
	DefaultTTL      uint32        `json:"defaultTTL"`
	SOA             soaInfo       `json:"soa"`
	Records         []zone.Record `json:"records"`
	// Preserved are records the panel shows but does not edit.
	Preserved []preservedRecord `json:"preserved"`
	Losses    []zone.Loss       `json:"losses"`
	// Shared means several zones use this file, so it cannot be edited.
	Shared bool `json:"shared"`
}

type soaInfo struct {
	NS      string `json:"ns"`
	Mbox    string `json:"mbox"`
	Refresh uint32 `json:"refresh"`
	Retry   uint32 `json:"retry"`
	Expire  uint32 `json:"expire"`
	Minimum uint32 `json:"minimum"`
}

type preservedRecord struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type zoneUpdate struct {
	ResourceVersion string        `json:"resourceVersion"`
	Records         []zone.Record `json:"records"`
}

func (a *api) handleGetZone(w http.ResponseWriter, r *http.Request) {
	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	if lz, ok := loadZone(w, cm, r.PathValue("zone")); ok {
		writeJSON(w, http.StatusOK, a.zoneResponse(lz, cm.ResourceVersion))
	}
}

func (a *api) handlePutZone(w http.ResponseWriter, r *http.Request) {
	var body zoneUpdate
	if !readJSON(w, r, &body) {
		return
	}
	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	// The user edited a version that is gone. Checked first, because every
	// other message would be about data they have not seen.
	if cm.ResourceVersion != body.ResourceVersion {
		writeConflict(w)
		return
	}
	lz, ok := loadZone(w, cm, r.PathValue("zone"))
	if !ok {
		return
	}
	if lz.shared {
		writeError(w, http.StatusUnprocessableEntity, "shared_file",
			"Z tego pliku korzysta kilka stref, więc panel go nie zmienia.")
		return
	}

	if err := lz.SetRecords(body.Records); err != nil {
		var invalid *zone.Invalid
		if errors.As(err, &invalid) {
			writeJSON(w, http.StatusUnprocessableEntity, errorBody{
				Code: "invalid_record", Message: "Jeden z rekordów jest niepoprawny.", Record: invalid,
			})
			return
		}
		a.internalError(w, "set records", err)
		return
	}
	lz.SOA.Serial = zone.NextSerial(lz.SOA.Serial, a.now())
	text, err := lz.Render()
	if err != nil {
		a.internalError(w, "render zone", err)
		return
	}

	cm, err = a.store.UpdateConfigMap(r.Context(), body.ResourceVersion, lz.key, text)
	if errors.Is(err, store.ErrConflict) {
		writeConflict(w)
		return
	}
	if err != nil {
		a.clusterError(w, "update ConfigMap", err)
		return
	}
	a.log.Info("zone saved", "zone", lz.Origin, "serial", lz.SOA.Serial, "records", len(lz.Records))

	// Answer with what is stored now, read back the same way as in GET.
	if lz, ok = loadZone(w, cm, r.PathValue("zone")); ok {
		writeJSON(w, http.StatusOK, a.zoneResponse(lz, cm.ResourceVersion))
	}
}

// loadedZone is a parsed zone together with where it came from. Embedding
// *zone.Zone gives it all fields and methods of the zone.
type loadedZone struct {
	*zone.Zone
	key    string
	shared bool
}

// loadZone finds and parses a zone. When it returns false it has already
// written the error response.
func loadZone(w http.ResponseWriter, cm store.ConfigMap, name string) (loadedZone, bool) {
	blocks, err := corefile.Parse(cm.Data[store.CorefileKey])
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "corefile_unreadable", "Nie udało się odczytać Corefile: "+err.Error())
		return loadedZone{}, false
	}
	var out loadedZone
	files := corefile.ZoneFiles(blocks)
	for _, f := range files {
		if f.Zone == name {
			out.key = f.Key()
			break // CoreDNS also uses the first match
		}
	}
	if out.key == "" {
		writeError(w, http.StatusNotFound, "zone_not_found", "W Corefile nie ma strefy "+name+".")
		return loadedZone{}, false
	}
	for _, f := range files {
		if f.Key() == out.key && f.Zone != name {
			out.shared = true
		}
	}

	text, ok := cm.Data[out.key]
	if !ok {
		writeError(w, http.StatusNotFound, "zone_file_missing",
			"ConfigMap nie ma klucza "+out.key+", z którego strefa "+name+" powinna być czytana.")
		return loadedZone{}, false
	}
	if out.Zone, err = zone.Parse(name, text); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "zone_unreadable",
			"Nie udało się odczytać pliku "+out.key+": "+err.Error())
		return loadedZone{}, false
	}
	return out, true
}

func (a *api) zoneResponse(z loadedZone, resourceVersion string) zoneResponse {
	resp := zoneResponse{
		Name:            strings.TrimSuffix(z.Origin, "."),
		ResourceVersion: resourceVersion,
		Serial:          z.SOA.Serial,
		NextSerial:      zone.NextSerial(z.SOA.Serial, a.now()),
		DefaultTTL:      z.DefaultTTL,
		SOA: soaInfo{
			NS: z.SOA.Ns, Mbox: z.SOA.Mbox, Refresh: z.SOA.Refresh,
			Retry: z.SOA.Retry, Expire: z.SOA.Expire, Minimum: z.SOA.Minttl,
		},
		// append to an empty slice: JSON must have [] and not null.
		Records:   append([]zone.Record{}, z.Records...),
		Preserved: []preservedRecord{},
		Losses:    append([]zone.Loss{}, z.Losses...),
		Shared:    z.shared,
	}
	for _, rr := range z.Preserved {
		h := rr.Header()
		resp.Preserved = append(resp.Preserved, preservedRecord{
			Name: strings.TrimSuffix(h.Name, "."), Type: dns.Type(h.Rrtype).String(),
		})
	}
	return resp
}

// maxBody is above the 1 MiB a ConfigMap can hold.
const maxBody = 2 << 20

// readJSON decodes the request body. When it returns false it has already
// written the error response.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Niepoprawne dane żądania: "+err.Error())
		return false
	}
	return true
}

func writeConflict(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, "conflict", "Konfiguracja zmieniła się od czasu wczytania.")
}
