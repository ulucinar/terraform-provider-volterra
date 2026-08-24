// Copyright (c) 2023 F5 Inc. All rights reserved.
package volterra

import (
	"context"

	"github.com/volterraedge/terraform-provider-volterra/internal/compat/vesapi"
)

// API gateway service slug e.g. "config"
type ctxServiceSlug struct{}

// contextFromServiceSlug sets the api gateway service discriminator in the context
func contextFromServiceSlug(ctx context.Context, slug string) context.Context {
	return context.WithValue(ctx, ctxServiceSlug{}, slug)
}

// addSvcSlugToContextForCRUD get slugs for given objType
func addSvcSlugToContextForCRUD(ctx context.Context, objType string) (context.Context, error) {
	if slug, exists := vesapi.ServiceSlugForObject(objType); exists {
		ctx = contextFromServiceSlug(ctx, slug)
	}
	return ctx, nil
}

// addSvcSlugToContextForCustom get slugs for given objType
func addSvcSlugToContextForCustom(ctx context.Context, rpcFQN string) (context.Context, error) {
	if slug, exists := vesapi.ServiceSlugForRPC(rpcFQN); exists {
		ctx = contextFromServiceSlug(ctx, slug)
	}
	return ctx, nil
}
