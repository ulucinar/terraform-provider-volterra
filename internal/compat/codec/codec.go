// Package codec implements the protobuf serialization needed by custom APIs.
package codec

import (
	"bytes"
	"fmt"

	"github.com/gogo/protobuf/jsonpb"
	"github.com/gogo/protobuf/proto"
	"sigs.k8s.io/yaml"
)

// ToYAML encodes a protobuf message using its original field names.
func ToYAML(value any) (string, error) {
	message, ok := value.(proto.Message)
	if !ok {
		encoded, err := yaml.Marshal(value)
		if err != nil {
			return "", fmt.Errorf("encode YAML: %w", err)
		}
		return string(encoded), nil
	}

	var jsonBuffer bytes.Buffer
	marshaler := jsonpb.Marshaler{OrigName: true}
	if err := marshaler.Marshal(&jsonBuffer, message); err != nil {
		return "", fmt.Errorf("encode protobuf JSON: %w", err)
	}
	encoded, err := yaml.JSONToYAML(jsonBuffer.Bytes())
	if err != nil {
		return "", fmt.Errorf("convert protobuf JSON to YAML: %w", err)
	}
	return string(encoded), nil
}
