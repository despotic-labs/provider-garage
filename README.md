# provider-garage

A native Go [Crossplane](https://crossplane.io) v2 provider for
[Garage](https://garagehq.deuxfleurs.fr), the self-hosted S3 store. It talks to
the Garage admin API v2 directly, without Terraform or upjet.

> **Status: early.** The controllers work and are tested against Garage 2.6.0,
> but no package is published yet and the API may still change.

## Resources

All are namespaced and support safe-start.

| Kind | API group | Manages |
|---|---|---|
| `Bucket` | `s3.garage.despotic-labs.github.io/v1alpha1` | Alias, quotas, website access, lifecycle rules |
| `Key` | `s3.garage.despotic-labs.github.io/v1alpha1` | An S3 access key |
| `BucketPermission` | `s3.garage.despotic-labs.github.io/v1alpha1` | A key's read, write and owner access to a bucket |
| `ProviderConfig`, `ClusterProviderConfig` | `garage.despotic-labs.github.io/v1alpha1` | Admin API endpoint and token |

Cluster layout and daemon configuration are out of scope.

### Behaviour to know about

- **What a `Bucket` leaves out is turned off.** Without `quotas`, `website` or
  `lifecycleRules`, the bucket has none. List existing settings before adopting
  a bucket. CORS and website routing rules are left alone.
- **Deleting a `Bucket` deletes it in Garage**, unless it still holds objects:
  Garage refuses, and the resource stays until it is empty. To always keep the
  bucket, leave `Delete` out of `managementPolicies`.
- **Adopting:** set `crossplane.io/external-name` to the bucket ID or access key
  ID. Start with `managementPolicies: ["Observe"]`. An ID that doesn't exist is
  an error.
- **`Key` credentials** go to `writeConnectionSecretToRef` as `access-key-id`
  and `secret-access-key`.
- **Interrupted creation:** a `Key` recovers by itself. A `Bucket` stops with
  "cannot determine creation result". Check whether Garage has a bucket with
  that alias. If so, set its ID as the external name. Then remove the
  `crossplane.io/external-create-pending` annotation.
- **One `BucketPermission` per bucket and key.** It sets the exact permissions,
  so two for the same pair would undo each other.
- **Access:** anyone who can create a `Key` can adopt any key in the cluster and
  read its secret. Treat that right as Garage admin access.

See [`examples/`](examples) for manifests.

## Developing

```shell
make submodules   # once, after cloning
make generate     # after changing anything under apis/
make reviewable   # generate, lint and test
make test-garage  # test against a real Garage, needs Docker
```

`make build` also builds the provider image and package, and needs Docker.

Based on [crossplane/provider-template](https://github.com/crossplane/provider-template).
Licensed under [Apache 2.0](LICENSE).
