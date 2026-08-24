// Package server preserves the client-side option types used by generated
// Terraform resources. It intentionally contains no server implementation.
package server

import "github.com/gogo/protobuf/proto"

const TenantHdrName = "X-Volterra-Tenant"

// ObjectFormat selects the shape returned by a configuration-object GET.
type ObjectFormat int32

const (
	DefaultForm ObjectFormat = iota
	CreateRequestForm
	ReplaceRequestForm
	StatusForm
	GetSpecForm
	ReferringObjectsForm
	BrokenRefsForm
)

// CallResponse exposes the concrete protobuf response to callers that need it.
type CallResponse struct {
	ProtoMsg proto.Message
	JSON     string
}
