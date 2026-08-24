package vesapi

import "fmt"

type objectOperation struct {
	collectionPath string
	itemPath       string
}

// objectOperationOverrides contains partial or exceptional lifecycle APIs that
// cannot be inferred as complete CRUD contracts from their Swagger documents.
var objectOperationOverrides = map[string]objectOperation{
	"ves.io.schema.public_ip.Object": {
		itemPath: "/public/namespaces/{namespace}/public_ips/{name}",
	},
	"ves.io.schema.site.Object": {
		itemPath: "/public/namespaces/{namespace}/sites/{name}",
	},
}

func operationFor(objectType string) (objectOperation, error) {
	if operation, ok := objectOperationOverrides[objectType]; ok {
		return operation, nil
	}
	if operation, ok := generatedObjectOperations[objectType]; ok {
		return operation, nil
	}
	return objectOperation{}, fmt.Errorf("F5XC object type %q is not present in the generated OpenAPI operation registry", objectType)
}
