package npm

import (
	"context"
	"net/http"
	"net/url"
)

const upstreamServicesPath = "/api/nginx/upstream-services"

type UpstreamServer struct {
	Address     string `json:"address"`
	Port        int    `json:"port"`
	MaxFails    int    `json:"max_fails"`
	FailTimeout int    `json:"fail_timeout"`
	Backup      bool   `json:"backup"`
}

type UpstreamSettings struct {
	Name           string           `json:"name"`
	Scheme         string           `json:"scheme"`
	ZoneKB         int              `json:"zone_kb"`
	ConnectTimeout int              `json:"connect_timeout"`
	RetryOn        []string         `json:"retry_on"`
	Servers        []UpstreamServer `json:"servers"`
}

type UpstreamService struct {
	ID string `json:"id"`
	UpstreamSettings
}

func (c *Client) UpstreamServices(ctx context.Context) ([]UpstreamService, error) {
	var out []UpstreamService
	err := c.getJSON(ctx, upstreamServicesPath, &out)
	return out, err
}

func (c *Client) PutUpstreamService(ctx context.Context, service UpstreamService) error {
	return c.sendJSON(ctx, http.MethodPut, upstreamServicesPath+"/"+url.PathEscape(service.ID), service.UpstreamSettings, nil)
}

func (c *Client) DeleteUpstreamService(ctx context.Context, id string) error {
	err := c.deleteObject(ctx, upstreamServicesPath+"/"+url.PathEscape(id))
	if IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}
