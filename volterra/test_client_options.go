//go:build !f5xc_private

package volterra

import "github.com/volterraedge/terraform-provider-volterra/internal/compat/vesapi"

// getTestClientOpts keeps the provider's internal test configuration compilable
// without including F5's private in-memory API server.
func getTestClientOpts(apiURL, tenant string) ([]vesapi.ConfigOpt, error) {
	return []vesapi.ConfigOpt{
		vesapi.WithCfgRoundTripperFn(uriRemapperFn(apiURL, tenant)),
	}, nil
}
