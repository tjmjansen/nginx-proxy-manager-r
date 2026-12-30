package sync

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"

	"github.com/toyonix/nginx-proxy-manager-sync/internal/npm"
)

const typeUpstreamService = "upstream service"

type upstreamChange struct {
	service npm.UpstreamService
	action  Action
}

type upstreamPlan struct {
	desired map[string]bool
	save    []upstreamChange
	remove  []npm.UpstreamService
}

func syncUpstreamsEnabled() bool {
	return os.Getenv("NPM_SYNC_UPSTREAM_SERVICES") == "true"
}

func requireV3() bool {
	return os.Getenv("NPM_SYNC_REQUIRE_V3") == "true"
}

func compareUpstreams(source, replica []npm.UpstreamService) upstreamPlan {
	plan := upstreamPlan{desired: make(map[string]bool, len(source))}
	onReplica := make(map[string]npm.UpstreamService, len(replica))
	for _, service := range replica {
		onReplica[service.ID] = service
	}
	for _, service := range source {
		plan.desired[service.ID] = true
		current, found := onReplica[service.ID]
		action := ActionUnchanged
		if !found {
			action = ActionCreated
		} else if !sameUpstream(service.UpstreamSettings, current.UpstreamSettings) {
			action = ActionUpdated
		}
		plan.save = append(plan.save, upstreamChange{service, action})
	}
	for _, service := range replica {
		if !plan.desired[service.ID] {
			plan.remove = append(plan.remove, service)
		}
	}
	return plan
}

func sameUpstream(left, right npm.UpstreamSettings) bool {
	return left.Name == right.Name &&
		left.Scheme == right.Scheme &&
		left.ZoneKB == right.ZoneKB &&
		left.ConnectTimeout == right.ConnectTimeout &&
		slices.Equal(left.RetryOn, right.RetryOn) &&
		slices.Equal(left.Servers, right.Servers)
}

func (r *backupRun) planUpstreams(ctx context.Context) (upstreamPlan, error) {
	if !syncUpstreamsEnabled() {
		return upstreamPlan{}, nil
	}
	replica, err := r.c.UpstreamServices(ctx)
	if err != nil {
		return upstreamPlan{}, fmt.Errorf("reading backup upstream services: %w", err)
	}
	if !r.s.cfg.AllowEmptyMaster && len(r.ms.upstreams) == 0 && len(replica) > 0 {
		return upstreamPlan{}, fmt.Errorf("safety check: master has no upstream services, but the backup has %d", len(replica))
	}
	return compareUpstreams(r.ms.upstreams, replica), nil
}

func (r *backupRun) applyUpstreams(ctx context.Context, plan upstreamPlan, available map[string]bool) error {
	for _, change := range plan.save {
		service := change.service
		result := ObjectResult{Type: typeUpstreamService, Name: service.Name, Action: change.action}
		if !r.dry && change.action != ActionUnchanged {
			if err := r.c.PutUpstreamService(ctx, service); err != nil {
				delete(available, service.ID)
				result.Message = err.Error()
				if err := r.fail(result); err != nil {
					return err
				}
				continue
			}
		}
		r.record(result)
	}
	return nil
}

func (r *backupRun) cleanupUpstreams(ctx context.Context, plan upstreamPlan) error {
	for _, service := range plan.remove {
		result := ObjectResult{Type: typeUpstreamService, Name: service.Name, Action: ActionDeleted}
		if !r.dry {
			if err := r.c.DeleteUpstreamService(ctx, service.ID); err != nil {
				if npm.IsStatus(err, http.StatusConflict) {
					result.Action = ActionSkipped
					result.Message = "still used by a proxy host"
					r.record(result)
					continue
				}
				result.Message = err.Error()
				if err := r.fail(result); err != nil {
					return err
				}
				continue
			}
		}
		r.record(result)
	}
	return nil
}
