package vesapi

import "testing"

func TestOperationForGeneratedAndPartialAPIs(t *testing.T) {
	tests := []struct {
		objectType     string
		collectionPath string
		itemPath       string
	}{
		{
			objectType:     "ves.io.schema.namespace.Object",
			collectionPath: "/public/namespaces",
			itemPath:       "/public/namespaces/{name}",
		},
		{
			objectType:     "ves.io.schema.ip_prefix_set.Object",
			collectionPath: "/public/namespaces/{namespace}/ip_prefix_sets",
			itemPath:       "/public/namespaces/{namespace}/ip_prefix_sets/{name}",
		},
		{
			objectType: "ves.io.schema.public_ip.Object",
			itemPath:   "/public/namespaces/{namespace}/public_ips/{name}",
		},
		{
			objectType: "ves.io.schema.site.Object",
			itemPath:   "/public/namespaces/{namespace}/sites/{name}",
		},
	}
	for _, test := range tests {
		t.Run(test.objectType, func(t *testing.T) {
			operation, err := operationFor(test.objectType)
			if err != nil {
				t.Fatal(err)
			}
			if operation.collectionPath != test.collectionPath || operation.itemPath != test.itemPath {
				t.Fatalf("operation = %#v, want collection %q and item %q", operation, test.collectionPath, test.itemPath)
			}
		})
	}
}

func TestOperationForUnknownObject(t *testing.T) {
	if _, err := operationFor("ves.io.schema.unknown.Object"); err == nil {
		t.Fatal("operationFor returned no error for an unknown object")
	}
}
