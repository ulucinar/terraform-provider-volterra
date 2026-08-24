// Representative subset of the v0.11.49 generated namespace API.
package fixture

var APISwaggerJSON string = `{
  "swagger": "2.0",
  "paths": {
    "/public/namespaces": {
      "get": {
        "operationId": "ves.io.schema.namespace.API.List",
        "responses": {
          "200": {"schema": {"$ref": "#/definitions/namespaceListResponse"}},
          "401": {"schema": {"format": "string"}}
        }
      },
      "post": {
        "operationId": "ves.io.schema.namespace.API.Create",
        "parameters": [
          {"name": "body", "in": "body", "schema": {"$ref": "#/definitions/namespaceCreateRequest"}}
        ],
        "responses": {
          "200": {"schema": {"$ref": "#/definitions/namespaceCreateResponse"}}
        }
      },
      "x-ves-proto-service": "ves.io.schema.namespace.API"
    }
  }
}`
