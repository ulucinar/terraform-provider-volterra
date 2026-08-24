package vesapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gogo/protobuf/jsonpb"
	"github.com/gogo/protobuf/proto"

	compatcodec "github.com/volterraedge/terraform-provider-volterra/internal/compat/codec"
	compatserver "github.com/volterraedge/terraform-provider-volterra/internal/compat/server"
	ves_io_schema "github.com/volterraedge/terraform-provider-volterra/pbgo/extschema/schema"
	ip_prefix_set "github.com/volterraedge/terraform-provider-volterra/pbgo/extschema/schema/ip_prefix_set"
	namespace "github.com/volterraedge/terraform-provider-volterra/pbgo/extschema/schema/namespace"
)

const (
	namespaceObjectType   = "ves.io.schema.namespace.Object"
	ipPrefixSetObjectType = "ves.io.schema.ip_prefix_set.Object"
)

type wireRequest struct {
	method string
	path   string
	query  url.Values
	body   map[string]any
}

type protobufServer struct {
	*httptest.Server
	mu        sync.Mutex
	requests  []wireRequest
	responses []proto.Message
}

func newProtobufServer(t *testing.T, responses ...proto.Message) *protobufServer {
	t.Helper()
	server := &protobufServer{responses: responses}
	server.Server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		decoded := map[string]any{}
		if len(body) > 0 {
			if err := json.Unmarshal(body, &decoded); err != nil {
				t.Errorf("decode request body %q: %v", body, err)
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
		}

		server.mu.Lock()
		index := len(server.requests)
		server.requests = append(server.requests, wireRequest{
			method: request.Method,
			path:   request.URL.Path,
			query:  request.URL.Query(),
			body:   decoded,
		})
		var response proto.Message
		if index < len(server.responses) {
			response = server.responses[index]
		}
		server.mu.Unlock()

		if response == nil {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		if err := (&jsonpb.Marshaler{OrigName: true}).Marshal(writer, response); err != nil {
			t.Errorf("marshal protobuf response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func (s *protobufServer) recordedRequests() []wireRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]wireRequest(nil), s.requests...)
}

func TestNamespaceCRUDWire(t *testing.T) {
	createResponse := &namespace.CreateResponse{
		Metadata: &ves_io_schema.ObjectGetMetaType{
			Name:        "team-a",
			Labels:      map[string]string{"environment": "test"},
			Description: "test namespace",
		},
		SystemMetadata: &ves_io_schema.SystemObjectGetMetaType{Uid: "namespace-uid", Tenant: "tenant-a"},
		Spec:           &namespace.GetSpecType{},
	}
	getResponse := &namespace.GetResponse{
		Metadata:       createResponse.Metadata,
		SystemMetadata: createResponse.SystemMetadata,
		Spec:           &namespace.GetSpecType{},
	}
	cascadeResponse := &namespace.CascadeDeleteResponse{Items: []*namespace.CascadeDeleteItemType{{
		ObjectType: "ves.io.schema.ip_prefix_set.Object",
		ObjectUid:  "deleted-prefix-set-uid",
		ObjectName: "trusted-networks",
	}}}
	server := newProtobufServer(t, createResponse, getResponse, &namespace.ReplaceResponse{}, nil, cascadeResponse)
	client, err := NewAPIClient(server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	created, err := client.CreateObject(context.Background(), namespaceObjectType, &namespace.CreateRequest{
		Metadata: &ves_io_schema.ObjectCreateMetaType{
			Name:        "team-a",
			Labels:      map[string]string{"environment": "test"},
			Description: "test namespace",
		},
		Spec: &namespace.CreateSpecType{},
	})
	if err != nil {
		t.Fatalf("CreateObject: %v", err)
	}
	assertObjectFacade(t, created, "team-a", "", "namespace-uid", "tenant-a", map[string]string{"environment": "test"}, &namespace.GetSpecType{})

	got, err := client.GetObject(context.Background(), namespaceObjectType, "", "team-a")
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	assertObjectFacade(t, got, "team-a", "", "namespace-uid", "tenant-a", map[string]string{"environment": "test"}, &namespace.GetSpecType{})

	var replaceCall compatserver.CallResponse
	err = client.ReplaceObject(context.Background(), namespaceObjectType, &namespace.ReplaceRequest{
		Metadata:        &ves_io_schema.ObjectReplaceMetaType{Name: "team-a", Description: "updated namespace"},
		Spec:            &namespace.ReplaceSpecType{},
		ResourceVersion: "42",
	}, WithOutCallResponse(&replaceCall))
	if err != nil {
		t.Fatalf("ReplaceObject: %v", err)
	}
	if _, ok := replaceCall.ProtoMsg.(*namespace.ReplaceResponse); !ok {
		t.Fatalf("replace response = %T, want *namespace.ReplaceResponse", replaceCall.ProtoMsg)
	}

	if err := client.DeleteObject(context.Background(), namespaceObjectType, "", "team-a"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	deleteYAML, err := compatcodec.ToYAML(&namespace.CascadeDeleteRequest{Name: "team-a"})
	if err != nil {
		t.Fatalf("encode CascadeDeleteRequest: %v", err)
	}
	var cascadeCall compatserver.CallResponse
	cascadeMessage, err := client.CustomAPI(
		context.Background(),
		http.MethodPost,
		"/public/namespaces/team-a/cascade_delete",
		"ves.io.schema.namespace.CustomAPI.CascadeDelete",
		deleteYAML,
		WithOutCallResponse(&cascadeCall),
	)
	if err != nil {
		t.Fatalf("CascadeDelete CustomAPI: %v", err)
	}
	decodedCascade, ok := cascadeMessage.(*namespace.CascadeDeleteResponse)
	if !ok {
		t.Fatalf("cascade response = %T, want *namespace.CascadeDeleteResponse", cascadeMessage)
	}
	if len(decodedCascade.GetItems()) != 1 || decodedCascade.GetItems()[0].GetObjectUid() != "deleted-prefix-set-uid" {
		t.Fatalf("decoded cascade response = %#v", decodedCascade)
	}
	if !strings.Contains(cascadeCall.JSON, `"object_type"`) || strings.Contains(cascadeCall.JSON, `"objectType"`) {
		t.Errorf("cascade response did not preserve snake_case protobuf JSON: %s", cascadeCall.JSON)
	}

	requests := server.recordedRequests()
	assertWireSequence(t, requests, []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/public/namespaces"},
		{http.MethodGet, "/public/namespaces/team-a"},
		{http.MethodPut, "/public/namespaces/team-a"},
		{http.MethodDelete, "/public/namespaces/team-a"},
		{http.MethodPost, "/public/namespaces/team-a/cascade_delete"},
	})
	assertQuery(t, requests[1].query, "response_format", "0")
	assertJSONFields(t, requests[0].body, map[string]any{
		"metadata.name":               "team-a",
		"metadata.description":        "test namespace",
		"metadata.labels.environment": "test",
	})
	if _, exists := requests[0].body["systemMetadata"]; exists {
		t.Error("create body used camelCase systemMetadata")
	}
	assertJSONFields(t, requests[2].body, map[string]any{
		"metadata.name":        "team-a",
		"metadata.description": "updated namespace",
		"resource_version":     "42",
	})
	if _, exists := requests[3].body["fail_if_referred"]; exists {
		t.Error("default delete body includes fail_if_referred")
	}
	assertJSONFields(t, requests[3].body, map[string]any{"namespace": "", "name": "team-a"})
	assertJSONFields(t, requests[4].body, map[string]any{"name": "team-a"})
}

func TestIPPrefixSetCRUDWire(t *testing.T) {
	metadata := &ves_io_schema.ObjectGetMetaType{
		Name:      "trusted-networks",
		Namespace: "app-ns",
		Labels:    map[string]string{"scope": "edge"},
	}
	systemMetadata := &ves_io_schema.SystemObjectGetMetaType{Uid: "prefix-set-uid", Tenant: "tenant-a"}
	createResponse := &ip_prefix_set.CreateResponse{
		Metadata:       metadata,
		SystemMetadata: systemMetadata,
		Spec: &ip_prefix_set.GetSpecType{
			Ipv4Prefixes: []*ip_prefix_set.Ipv4Prefix{{Ipv4Prefix: "192.0.2.0/24", Description: "primary"}},
		},
	}
	getResponse := &ip_prefix_set.GetResponse{
		Metadata:       metadata,
		SystemMetadata: systemMetadata,
		Spec: &ip_prefix_set.GetSpecType{
			Ipv4Prefixes: []*ip_prefix_set.Ipv4Prefix{{Ipv4Prefix: "198.51.100.0/24", Description: "updated"}},
		},
	}
	server := newProtobufServer(t, createResponse, getResponse, &ip_prefix_set.ReplaceResponse{}, nil)
	client, err := NewAPIClient(server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	created, err := client.CreateObject(context.Background(), ipPrefixSetObjectType, &ip_prefix_set.CreateRequest{
		Metadata: &ves_io_schema.ObjectCreateMetaType{Name: "trusted-networks", Namespace: "app-ns", Labels: map[string]string{"scope": "edge"}},
		Spec: &ip_prefix_set.CreateSpecType{
			Ipv4Prefixes: []*ip_prefix_set.Ipv4Prefix{{Ipv4Prefix: "192.0.2.0/24", Description: "primary"}},
		},
	})
	if err != nil {
		t.Fatalf("CreateObject: %v", err)
	}
	assertObjectFacade(t, created, "trusted-networks", "app-ns", "prefix-set-uid", "tenant-a", map[string]string{"scope": "edge"}, createResponse.Spec)

	got, err := client.GetObject(context.Background(), ipPrefixSetObjectType, "app-ns", "trusted-networks", WithResponseFormat(compatserver.GetSpecForm))
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	assertObjectFacade(t, got, "trusted-networks", "app-ns", "prefix-set-uid", "tenant-a", map[string]string{"scope": "edge"}, getResponse.Spec)

	var replaceCall compatserver.CallResponse
	err = client.ReplaceObject(context.Background(), ipPrefixSetObjectType, &ip_prefix_set.ReplaceRequest{
		Metadata: &ves_io_schema.ObjectReplaceMetaType{Name: "trusted-networks", Namespace: "app-ns", Labels: map[string]string{"scope": "edge"}},
		Spec: &ip_prefix_set.ReplaceSpecType{
			Ipv4Prefixes: []*ip_prefix_set.Ipv4Prefix{{Ipv4Prefix: "198.51.100.0/24", Description: "updated"}},
		},
		ResourceVersion: "7",
	}, WithOutCallResponse(&replaceCall))
	if err != nil {
		t.Fatalf("ReplaceObject: %v", err)
	}
	if _, ok := replaceCall.ProtoMsg.(*ip_prefix_set.ReplaceResponse); !ok {
		t.Fatalf("replace response = %T, want *ip_prefix_set.ReplaceResponse", replaceCall.ProtoMsg)
	}

	if err := client.DeleteObject(context.Background(), ipPrefixSetObjectType, "app-ns", "trusted-networks", WithFailIfReferred()); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}

	requests := server.recordedRequests()
	assertWireSequence(t, requests, []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/public/namespaces/app-ns/ip_prefix_sets"},
		{http.MethodGet, "/public/namespaces/app-ns/ip_prefix_sets/trusted-networks"},
		{http.MethodPut, "/public/namespaces/app-ns/ip_prefix_sets/trusted-networks"},
		{http.MethodDelete, "/public/namespaces/app-ns/ip_prefix_sets/trusted-networks"},
	})
	assertQuery(t, requests[1].query, "response_format", "4")
	assertJSONFields(t, requests[0].body, map[string]any{
		"metadata.name":                    "trusted-networks",
		"metadata.namespace":               "app-ns",
		"metadata.labels.scope":            "edge",
		"spec.ipv4_prefixes.0.ipv4_prefix": "192.0.2.0/24",
		"spec.ipv4_prefixes.0.description": "primary",
	})
	if _, exists := nestedJSONValue(requests[0].body, "spec.ipv4Prefixes"); exists {
		t.Error("create body used camelCase ipv4Prefixes")
	}
	assertJSONFields(t, requests[2].body, map[string]any{
		"metadata.name":                    "trusted-networks",
		"metadata.namespace":               "app-ns",
		"resource_version":                 "7",
		"spec.ipv4_prefixes.0.ipv4_prefix": "198.51.100.0/24",
	})
	assertJSONFields(t, requests[3].body, map[string]any{
		"namespace":        "app-ns",
		"name":             "trusted-networks",
		"fail_if_referred": true,
	})
}

type objectFacade interface {
	GetObjMetadata() ObjectMetadata
	GetObjSystemMetadata() *ves_io_schema.SystemObjectGetMetaType
	GetObjSpec() proto.Message
	GetObjUid() string
	GetObjName() string
	GetObjNamespace() string
	GetObjLabels() map[string]string
}

func assertObjectFacade(t *testing.T, response objectFacade, name, namespaceName, uid, tenant string, labels map[string]string, wantSpec proto.Message) {
	t.Helper()
	if response.GetObjName() != name || response.GetObjNamespace() != namespaceName || response.GetObjUid() != uid {
		t.Errorf("facade identity = %q/%q uid %q, want %q/%q uid %q", response.GetObjNamespace(), response.GetObjName(), response.GetObjUid(), namespaceName, name, uid)
	}
	if !reflect.DeepEqual(response.GetObjLabels(), labels) {
		t.Errorf("facade labels = %#v, want %#v", response.GetObjLabels(), labels)
	}
	metadata := response.GetObjMetadata()
	if metadata == nil || metadata.GetName() != name || metadata.GetNamespace() != namespaceName || metadata.GetUid() != uid {
		t.Errorf("metadata facade = %#v", metadata)
	}
	systemMetadata := response.GetObjSystemMetadata()
	if systemMetadata == nil || systemMetadata.GetUid() != uid || systemMetadata.GetTenant() != tenant {
		t.Errorf("system metadata = %#v, want uid %q tenant %q", systemMetadata, uid, tenant)
	}
	if !proto.Equal(response.GetObjSpec(), wantSpec) {
		t.Errorf("spec = %v, want %v", response.GetObjSpec(), wantSpec)
	}
}

func assertWireSequence(t *testing.T, requests []wireRequest, want []struct {
	method string
	path   string
}) {
	t.Helper()
	if len(requests) != len(want) {
		t.Fatalf("recorded %d requests, want %d: %#v", len(requests), len(want), requests)
	}
	for index := range want {
		if requests[index].method != want[index].method || requests[index].path != want[index].path {
			t.Errorf("request %d = %s %s, want %s %s", index, requests[index].method, requests[index].path, want[index].method, want[index].path)
		}
	}
}

func assertQuery(t *testing.T, query url.Values, name, want string) {
	t.Helper()
	if got := query.Get(name); got != want {
		t.Errorf("query %s = %q, want %q (full query: %v)", name, got, want, query)
	}
}

func assertJSONFields(t *testing.T, body map[string]any, fields map[string]any) {
	t.Helper()
	for path, want := range fields {
		got, ok := nestedJSONValue(body, path)
		if !ok {
			t.Errorf("JSON field %q is absent in %#v", path, body)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("JSON field %q = %#v, want %#v", path, got, want)
		}
	}
}

func nestedJSONValue(body map[string]any, path string) (any, bool) {
	var current any = body
	for _, segment := range splitJSONPath(path) {
		switch typed := current.(type) {
		case map[string]any:
			var ok bool
			current, ok = typed[segment]
			if !ok {
				return nil, false
			}
		case []any:
			if segment != "0" || len(typed) == 0 {
				return nil, false
			}
			current = typed[0]
		default:
			return nil, false
		}
	}
	return current, true
}

func splitJSONPath(path string) []string {
	var result []string
	for path != "" {
		index := 0
		for index < len(path) && path[index] != '.' {
			index++
		}
		result = append(result, path[:index])
		if index == len(path) {
			break
		}
		path = path[index+1:]
	}
	return result
}
