// Representative subset of the v0.11.49 generated IP prefix set API.
package fixture

var APISwaggerJSON string = `{
  "swagger": "2.0",
  "paths": {
    "/public/namespaces/{metadata.namespace}/ip_prefix_sets": {
      "post": {
        "operationId": "ves.io.schema.ip_prefix_set.API.Create",
        "parameters": [
          {"name": "metadata.namespace", "in": "path", "type": "string"},
          {"name": "body", "in": "body", "schema": {"$ref": "#/definitions/ip_prefix_setCreateRequest"}}
        ],
        "responses": {
          "200": {"schema": {"$ref": "#/definitions/ip_prefix_setCreateResponse"}},
          "401": {"schema": {"format": "string"}}
        }
      },
      "get": {
        "operationId": "ves.io.schema.ip_prefix_set.API.List",
        "responses": {
          "200": {"schema": {"$ref": "#/definitions/ip_prefix_setListResponse"}}
        }
      },
      "x-ves-proto-service": "ves.io.schema.ip_prefix_set.API"
    }
  }
}`
