# vesapi-openapi

`vesapi-openapi` extracts deterministic operation metadata from the Swagger 2.0
JSON embedded in generated `*.vesapi.go` files. It parses Go syntax without
compiling or importing the generated package, so the private provider modules
are not required.

The embedded paths use the provider's internal `/public` prefix. The tool emits
that path as `internal_path` and applies the API gateway service slug to produce
the externally callable `public_path`. Defaults cover namespace (`web`) and IP
prefix set (`config`); additional mappings can be supplied with `-slug`.

```sh
cd tools/vesapi-openapi
go test ./...
go run . \
  ../../pbgo/extschema/schema/namespace/public_crudapi.vesapi.go \
  ../../pbgo/extschema/schema/ip_prefix_set/public_crudapi.vesapi.go
```

For another API service:

```sh
go run . -slug ves.io.schema.example.API=config path/to/api.vesapi.go
```
