# provider-garage

A native Go [Crossplane](https://crossplane.io) v2 provider for
[Garage](https://garagehq.deuxfleurs.fr), the self-hosted S3 store. It talks to
the Garage admin API v2 directly, without Terraform or upjet.

> **Status: scaffold.** The API types and CRDs are in place, but the controllers
> are stubs that return "not implemented yet". Nothing is created in Garage.

## Resources

All are namespaced and support safe-start.

| Kind | API group | Manages |
|---|---|---|
| `Bucket` | `s3.garage.despotic-labs.github.io/v1alpha1` | Alias, quotas, website access, lifecycle rules |
| `Key` | `s3.garage.despotic-labs.github.io/v1alpha1` | An S3 access key |
| `BucketPermission` | `s3.garage.despotic-labs.github.io/v1alpha1` | A key's read, write and owner access to a bucket |
| `ProviderConfig`, `ClusterProviderConfig` | `garage.despotic-labs.github.io/v1alpha1` | Admin API endpoint and token |

Cluster layout and daemon configuration are out of scope.

See [`examples/`](examples) for manifests.

## Developing

```shell
make submodules   # once, after cloning
make generate     # after changing anything under apis/
make reviewable   # generate, lint and test
```

`make build` also builds the provider image and package, and needs Docker.

Based on [crossplane/provider-template](https://github.com/crossplane/provider-template).
Licensed under [Apache 2.0](LICENSE).
