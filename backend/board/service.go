package board

import (
	"context"
	"errors"

	"github.com/go-tab/go-tab/backend/query"
)

type Service struct {
	registry *Registry
	queries  *query.Service
}

func NewService(registry *Registry, queries *query.Service) (*Service, error) {
	if registry == nil || queries == nil {
		return nil, errors.New("看板注册表或查询服务未初始化")
	}
	return &Service{registry: registry, queries: queries}, nil
}

func (s *Service) Manifests() []Manifest {
	return s.registry.Manifests()
}

func (s *Service) Manifest(id string) (Manifest, error) {
	pkg, ok := s.registry.Package(id)
	if !ok {
		return Manifest{}, ErrNotFound
	}
	return pkg.Manifest, nil
}

func (s *Service) ResolveWidget(boardID, widgetID string, overrides map[string]any) (ResolvedWidget, error) {
	pkg, ok := s.registry.Package(boardID)
	if !ok {
		return ResolvedWidget{}, ErrNotFound
	}
	var widget Widget
	found := false
	for _, candidate := range pkg.Manifest.Widgets {
		if candidate.ID == widgetID {
			widget, found = candidate, true
			break
		}
	}
	if !found {
		return ResolvedWidget{}, ErrNotFound
	}
	seed, ok := seedByKey(pkg, widget.Binding.QueryKey)
	if !ok {
		return ResolvedWidget{}, ErrInvalidManifest
	}
	definition, err := s.queries.GetByName(seed.Name)
	if err != nil {
		return ResolvedWidget{}, err
	}
	params := make(map[string]any, len(widget.Binding.Params)+len(overrides))
	for key, value := range widget.Binding.Params {
		params[key] = value
	}
	for key, value := range overrides {
		params[key] = value
	}
	return ResolvedWidget{BoardID: boardID, Widget: widget, QueryID: definition.ID, QueryKey: seed.Key, Params: params}, nil
}

func (s *Service) Execute(ctx context.Context, boardID, widgetID string, overrides map[string]any) (query.Result, error) {
	resolved, err := s.ResolveWidget(boardID, widgetID, overrides)
	if err != nil {
		return query.Result{}, err
	}
	return s.queries.Execute(ctx, resolved.QueryID, resolved.Params)
}

func seedByKey(pkg Package, key string) (SeedQuery, bool) {
	for _, seed := range pkg.Queries {
		if seed.Key == key {
			return seed, true
		}
	}
	return SeedQuery{}, false
}
