# Terraform compatibility baselines

`schema-v0.11.49.json` is the complete output of:

```console
terraform providers schema -json
```

for `registry.terraform.io/volterraedge/volterra` v0.11.49. The snapshot was
copied from `upbound/provider-upjet-f5xc/config/schema.json`, whose generator is
pinned to that provider release.

The private-free provider must keep the provider, resource, and data-source
schema values semantically identical to this snapshot. JSON whitespace and map
key order are not part of the contract.

Baseline SHA-256:

```text
49fb8ac15387b880ad11c2b0accbb2c730441c3372c467f07ce25b6c6b967947
```

To validate a locally built replacement, install it as v0.11.49 in a local
Terraform provider mirror, run `terraform providers schema -json` from this
directory, and compare the result with `go run ./tools/schema-compat`.
