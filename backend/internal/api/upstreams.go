package api

import (
	"net/http"

	"npm/internal/api/httpx"
	"npm/internal/errs"
	"npm/internal/hostsvc"
	"npm/internal/model"

	"github.com/go-chi/chi/v5"
)

type upstreamServerInput struct {
	Address     string `json:"address"`
	Port        int    `json:"port"`
	MaxFails    *int   `json:"max_fails"`
	FailTimeout int    `json:"fail_timeout"`
	Backup      *bool  `json:"backup"`
}

type upstreamInput struct {
	Name           string                `json:"name"`
	Scheme         string                `json:"scheme"`
	ZoneKB         int                   `json:"zone_kb"`
	ConnectTimeout int                   `json:"connect_timeout"`
	RetryOn        []string              `json:"retry_on"`
	Servers        []upstreamServerInput `json:"servers"`
}

func listUpstreams(w http.ResponseWriter, r *http.Request) {
	rows, err := hostsvc.ListUpstreamServices(actor(r))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.OK(w, rows)
}

func createUpstream(w http.ResponseWriter, r *http.Request) {
	writeUpstream(w, r, "", true)
}

func saveUpstream(w http.ResponseWriter, r *http.Request) {
	writeUpstream(w, r, chi.URLParam(r, "service_id"), false)
}

func writeUpstream(w http.ResponseWriter, r *http.Request, id string, create bool) {
	if !actor(r).IsAdmin() {
		writeErr(w, r, errs.Permission(nil))
		return
	}
	var in upstreamInput
	if err := decode(r, &in); err != nil {
		writeErr(w, r, err)
		return
	}
	service := model.UpstreamService{
		ID: id, Name: in.Name, Scheme: in.Scheme, ZoneKB: in.ZoneKB,
		ConnectTimeout: in.ConnectTimeout, RetryOn: in.RetryOn,
	}
	for _, server := range in.Servers {
		if server.MaxFails == nil || server.Backup == nil {
			writeErr(w, r, errs.Validation("max_fails and backup are required"))
			return
		}
		service.Servers = append(service.Servers, model.UpstreamServer{
			Address: server.Address, Port: server.Port, MaxFails: *server.MaxFails,
			FailTimeout: server.FailTimeout, Backup: *server.Backup,
		})
	}
	row, err := hostsvc.SaveUpstreamService(actor(r), service)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if create {
		httpx.Created(w, row)
	} else {
		httpx.OK(w, row)
	}
}

func deleteUpstream(w http.ResponseWriter, r *http.Request) {
	if err := hostsvc.DeleteUpstreamService(actor(r), chi.URLParam(r, "service_id")); err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.OK(w, true)
}
