// Package vesapi implements the client-side compatibility surface consumed by
// the generated Terraform resources.
package vesapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"

	"github.com/gogo/protobuf/jsonpb"
	"github.com/gogo/protobuf/proto"
	"sigs.k8s.io/yaml"

	compatclient "github.com/volterraedge/terraform-provider-volterra/internal/compat/client"
	"github.com/volterraedge/terraform-provider-volterra/internal/f5xc"
	ves_io_schema "github.com/volterraedge/terraform-provider-volterra/pbgo/extschema/schema"
)

// The request aliases deliberately accept protobuf messages rather than the
// private generated marker interfaces.
type CreateObjectRequest = proto.Message
type ReplaceObjectRequest = proto.Message

// ObjectMetadata matches the metadata facade returned by the private client.
// UID is carried in system metadata on the wire but exposed here for legacy
// resources that read it through GetObjMetadata.
type ObjectMetadata interface {
	GetName() string
	GetNamespace() string
	GetLabels() map[string]string
	GetAnnotations() map[string]string
	GetDescription() string
	GetDisable() bool
	GetUid() string
}

type CreateObjectResponse interface {
	GetObjMetadata() ObjectMetadata
	GetObjSystemMetadata() *ves_io_schema.SystemObjectGetMetaType
	GetObjSpec() proto.Message
	GetObjUid() string
	GetObjName() string
	GetObjNamespace() string
	GetObjLabels() map[string]string
}

type GetObjectResponse interface {
	GetObjMetadata() ObjectMetadata
	GetObjSystemMetadata() *ves_io_schema.SystemObjectGetMetaType
	GetObjSpec() proto.Message
	GetObjUid() string
	GetObjName() string
	GetObjNamespace() string
	GetObjLabels() map[string]string
}

// ListObjectItem is reserved for the legacy ListObjects surface.
type ListObjectItem interface{}

// APIClient performs F5XC REST operations.
type APIClient struct {
	client *f5xc.Client
}

// NewAPIClient constructs a compatibility client. metadataRegistry is ignored;
// operation metadata is generated from the checked-in OpenAPI documents.
func NewAPIClient(baseURL string, metadataRegistry any, options ...ConfigOpt) (*APIClient, error) {
	_ = metadataRegistry
	configured := configOptions{}
	for _, option := range options {
		if err := option(&configured); err != nil {
			return nil, err
		}
	}

	clientConfig := f5xc.Config{BaseURL: baseURL, Timeout: configured.timeout}
	var err error
	if configured.certPath != "" {
		clientConfig.CertPEM, err = readCredentialFile(configured.certPath)
		if err != nil {
			return nil, fmt.Errorf("read client certificate: %w", err)
		}
	}
	if configured.keyPath != "" {
		clientConfig.KeyPEM, err = readCredentialFile(configured.keyPath)
		if err != nil {
			return nil, fmt.Errorf("read client key: %w", err)
		}
	}
	if configured.caPath != "" {
		clientConfig.CAPEM, err = readCredentialFile(configured.caPath)
		if err != nil {
			return nil, fmt.Errorf("read CA certificate: %w", err)
		}
	}
	if len(configured.p12Content) > 0 {
		clientConfig.P12 = configured.p12Content
		clientConfig.P12Password = configured.p12Password
	} else if configured.p12Path != "" {
		clientConfig.P12, err = readCredentialFile(configured.p12Path)
		if err != nil {
			return nil, fmt.Errorf("read P12 client certificate: %w", err)
		}
		clientConfig.P12Password = configured.p12Password
	}
	if configured.tlsConfig != nil {
		clientConfig.HTTPClient = &http.Client{Transport: &http.Transport{TLSClientConfig: configured.tlsConfig.Clone()}}
	}
	if configured.roundTripperFunc != nil {
		clientConfig.WrapTransport = func(base http.RoundTripper) http.RoundTripper {
			return compatclient.Wrap(configured.roundTripperFunc, base)
		}
	}

	client, err := f5xc.NewClient(clientConfig)
	if err != nil {
		return nil, err
	}
	return &APIClient{client: client}, nil
}

func (a *APIClient) CreateObject(ctx context.Context, objectType string, request CreateObjectRequest, options ...CallOpt) (CreateObjectResponse, error) {
	operation, err := operationFor(objectType)
	if err != nil {
		return nil, err
	}
	if operation.collectionPath == "" {
		return nil, fmt.Errorf("F5XC object type %q does not publish a create operation", objectType)
	}
	body, fields, err := marshalRequest(request)
	if err != nil {
		return nil, err
	}
	path, err := expandPath(operation.collectionPath, fields)
	if err != nil {
		return nil, err
	}
	response, raw, err := a.doProto(ctx, http.MethodPost, path, body, responseType(objectType, "CreateResponse"))
	if err != nil {
		return nil, err
	}
	setOutCallResponse(applyCallOptions(options), response, raw)
	return newObjectResponse(response)
}

func (a *APIClient) GetObject(ctx context.Context, objectType, namespace, name string, options ...CallOpt) (GetObjectResponse, error) {
	operation, err := operationFor(objectType)
	if err != nil {
		return nil, err
	}
	if operation.itemPath == "" {
		return nil, fmt.Errorf("F5XC object type %q does not publish a get operation", objectType)
	}
	path, err := expandPath(operation.itemPath, map[string]any{"namespace": namespace, "name": name})
	if err != nil {
		return nil, err
	}
	call := applyCallOptions(options)
	path += "?response_format=" + fmt.Sprint(int32(call.responseFormat))
	response, raw, err := a.doProto(ctx, http.MethodGet, path, nil, responseType(objectType, "GetResponse"))
	if err != nil {
		return nil, err
	}
	setOutCallResponse(call, response, raw)
	return newObjectResponse(response)
}

func (a *APIClient) ReplaceObject(ctx context.Context, objectType string, request ReplaceObjectRequest, options ...CallOpt) error {
	operation, err := operationFor(objectType)
	if err != nil {
		return err
	}
	if operation.itemPath == "" {
		return fmt.Errorf("F5XC object type %q does not publish a replace operation", objectType)
	}
	body, fields, err := marshalRequest(request)
	if err != nil {
		return err
	}
	path, err := expandPath(operation.itemPath, fields)
	if err != nil {
		return err
	}
	response, raw, err := a.doProto(ctx, http.MethodPut, path, body, responseType(objectType, "ReplaceResponse"))
	if err != nil {
		return err
	}
	setOutCallResponse(applyCallOptions(options), response, raw)
	return nil
}

func (a *APIClient) DeleteObject(ctx context.Context, objectType, namespace, name string, options ...CallOpt) error {
	operation, err := operationFor(objectType)
	if err != nil {
		return err
	}
	if operation.itemPath == "" {
		return fmt.Errorf("F5XC object type %q does not publish a delete operation", objectType)
	}
	path, err := expandPath(operation.itemPath, map[string]any{"namespace": namespace, "name": name})
	if err != nil {
		return err
	}
	call := applyCallOptions(options)
	request := map[string]any{"namespace": namespace, "name": name}
	if call.failIfReferred {
		request["fail_if_referred"] = true
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	_, raw, err := a.doProto(ctx, http.MethodDelete, path, body, "")
	if err != nil {
		return err
	}
	setOutCallResponse(call, nil, raw)
	return nil
}

func (a *APIClient) ListObjects(context.Context, string, string, ...CallOpt) ([]ListObjectItem, error) {
	return nil, errors.New("F5XC ListObjects compatibility is not implemented")
}

func (a *APIClient) CustomAPI(ctx context.Context, method, path, rpcFQN, requestYAML string, options ...CallOpt) (proto.Message, error) {
	body, err := yaml.YAMLToJSON([]byte(requestYAML))
	if err != nil {
		return nil, fmt.Errorf("convert custom API request to JSON: %w", err)
	}
	responseFQN := customResponseType(rpcFQN)
	response, raw, err := a.doProto(ctx, method, path, body, responseFQN)
	if err != nil {
		return nil, err
	}
	setOutCallResponse(applyCallOptions(options), response, raw)
	return response, nil
}

func (a *APIClient) doProto(ctx context.Context, method, path string, body []byte, responseFQN string) (proto.Message, string, error) {
	var output bytes.Buffer
	var result any
	if responseFQN != "" {
		result = &output
	}
	_, err := a.client.DoJSON(ctx, method, path, body, result)
	if err != nil {
		return nil, "", err
	}
	raw := output.String()
	if responseFQN == "" || strings.TrimSpace(raw) == "" {
		return nil, raw, nil
	}
	message, err := newMessage(responseFQN)
	if err != nil {
		return nil, raw, err
	}
	if err := jsonpb.Unmarshal(strings.NewReader(raw), message); err != nil {
		return nil, raw, fmt.Errorf("decode %s: %w", responseFQN, err)
	}
	return message, raw, nil
}

type objectResponse struct {
	metadata       *ves_io_schema.ObjectGetMetaType
	systemMetadata *ves_io_schema.SystemObjectGetMetaType
	spec           proto.Message
}

type objectMetadata struct {
	*ves_io_schema.ObjectGetMetaType
	uid string
}

func (m objectMetadata) GetUid() string { return m.uid }

func (r objectResponse) GetObjMetadata() ObjectMetadata {
	return objectMetadata{ObjectGetMetaType: r.metadata, uid: r.GetObjUid()}
}
func (r objectResponse) GetObjSystemMetadata() *ves_io_schema.SystemObjectGetMetaType {
	return r.systemMetadata
}
func (r objectResponse) GetObjSpec() proto.Message { return r.spec }
func (r objectResponse) GetObjUid() string {
	if r.systemMetadata == nil {
		return ""
	}
	return r.systemMetadata.GetUid()
}
func (r objectResponse) GetObjName() string {
	if r.metadata == nil {
		return ""
	}
	return r.metadata.GetName()
}
func (r objectResponse) GetObjNamespace() string {
	if r.metadata == nil {
		return ""
	}
	return r.metadata.GetNamespace()
}
func (r objectResponse) GetObjLabels() map[string]string {
	if r.metadata == nil {
		return nil
	}
	return r.metadata.GetLabels()
}

func newObjectResponse(message proto.Message) (objectResponse, error) {
	if message == nil {
		return objectResponse{}, errors.New("F5XC object response is empty")
	}
	metadata, _ := callGetter(message, "GetMetadata").(*ves_io_schema.ObjectGetMetaType)
	systemMetadata, _ := callGetter(message, "GetSystemMetadata").(*ves_io_schema.SystemObjectGetMetaType)
	spec, _ := callGetter(message, "GetSpec").(proto.Message)
	return objectResponse{metadata: metadata, systemMetadata: systemMetadata, spec: spec}, nil
}

func callGetter(message proto.Message, name string) any {
	method := reflect.ValueOf(message).MethodByName(name)
	if !method.IsValid() {
		return nil
	}
	values := method.Call(nil)
	if len(values) != 1 || !values[0].IsValid() || (values[0].Kind() == reflect.Ptr && values[0].IsNil()) {
		return nil
	}
	return values[0].Interface()
}

func marshalRequest(message proto.Message) ([]byte, map[string]any, error) {
	var output bytes.Buffer
	marshaler := jsonpb.Marshaler{OrigName: true}
	if err := marshaler.Marshal(&output, message); err != nil {
		return nil, nil, fmt.Errorf("encode F5XC protobuf request: %w", err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal(output.Bytes(), &fields); err != nil {
		return nil, nil, fmt.Errorf("inspect F5XC request metadata: %w", err)
	}
	return output.Bytes(), fields, nil
}

func expandPath(template string, fields map[string]any) (string, error) {
	metadata, _ := fields["metadata"].(map[string]any)
	namespace := stringField(fields, "namespace")
	if namespace == "" {
		namespace = stringField(metadata, "namespace")
	}
	name := stringField(fields, "name")
	if name == "" {
		name = stringField(metadata, "name")
	}
	values := map[string]string{
		"namespace":          namespace,
		"name":               name,
		"metadata.namespace": namespace,
		"metadata.name":      name,
	}
	result := template
	for key, value := range values {
		placeholder := "{" + key + "}"
		if !strings.Contains(result, placeholder) {
			continue
		}
		if value == "" && key != "metadata.namespace" {
			return "", fmt.Errorf("F5XC path %q requires %s", template, key)
		}
		result = strings.ReplaceAll(result, placeholder, url.PathEscape(value))
	}
	if strings.Contains(result, "{") {
		return "", fmt.Errorf("F5XC path %q has unresolved parameters", result)
	}
	return result, nil
}

func stringField(fields map[string]any, name string) string {
	value, _ := fields[name].(string)
	return value
}

func responseType(objectType, suffix string) string {
	return strings.TrimSuffix(objectType, ".Object") + "." + suffix
}

func customResponseType(rpcFQN string) string {
	parts := strings.Split(rpcFQN, ".")
	if len(parts) < 2 {
		return ""
	}
	method := parts[len(parts)-1]
	return strings.Join(parts[:len(parts)-2], ".") + "." + method + "Response"
}

func newMessage(fqn string) (proto.Message, error) {
	typeOf := proto.MessageType(fqn)
	if typeOf == nil {
		return nil, fmt.Errorf("protobuf response type %q is not registered", fqn)
	}
	if typeOf.Kind() != reflect.Ptr {
		return nil, fmt.Errorf("protobuf response type %q is not a pointer", fqn)
	}
	message, ok := reflect.New(typeOf.Elem()).Interface().(proto.Message)
	if !ok {
		return nil, fmt.Errorf("protobuf response type %q does not implement proto.Message", fqn)
	}
	return message, nil
}

func setOutCallResponse(options callOptions, message proto.Message, raw string) {
	if options.outCallResponse == nil {
		return
	}
	options.outCallResponse.ProtoMsg = message
	options.outCallResponse.JSON = raw
}

func readCredentialFile(rawPath string) ([]byte, error) {
	path := rawPath
	if strings.HasPrefix(rawPath, "file://") {
		parsed, err := url.Parse(rawPath)
		if err != nil {
			return nil, err
		}
		path = parsed.Path
	}
	return os.ReadFile(path)
}
