# Ceph COSI (Codemowers)

COSI v1alpha2 driver for existing Ceph RGW installations, based on Ceph COSI
PR #53. Requires Kubernetes 1.35+. The driver, provisioner reconcilers and optional
cluster-wide controller run in one native Go binary. There is no external sidecar.
The local Unix socket connects the embedded provisioner reconcilers to the RGW
RPC implementation; it is not exposed outside the Pod.

## Deployment modes

Both Codemowers SILO and Ceph charts use `mode: driver` (default) or
`mode: bundled`. Helm rejects other modes. `bundled` runs the cluster-wide COSI
claim/access initialization controllers in the same process as the driver.
`driver` runs only the backend-specific reconcilers and requires an existing COSI
controller. There is one container in either mode, not a second controller Pod.

All components and CRDs are pinned to COSI v1alpha2 commit
`433b5d98d85d3239163b73861345d7a2dc93833f`. The Ceph migration builds on
[upstream PR #53](https://github.com/ceph/ceph-cosi/pull/53), updated to this revision.
Only COSI v1alpha2 is supported. Keep both drivers and their CRDs on the same
upstream revision.

Install exactly one cluster-wide controller: either a standalone controller or
one bundled driver. When running SILO and Ceph together, use a standalone
controller with both in driver mode, or bundle the controller in one driver and
leave the other in driver mode. Their leader-election locks are independent;
enabling bundled mode in both releases does not coordinate them.

CRD installation is independent of mode. `crds.install: false` is the default.
The optional `cosi-crds` subchart installs the five standard CRDs once per cluster.
Helm preserves these on uninstall and does not upgrade existing CRDs. Administrators
must apply CRD upgrades explicitly, after reviewing API compatibility. Do not apply
these CRDs over a v1alpha1 installation as a migration strategy.

### Driver only

With the matching v1alpha2 controller and CRDs already installed:

```sh
helm upgrade --install ceph-cosi ./chart --namespace rook-ceph --create-namespace \
  --set image=YOUR_BUILT_IMAGE --set mode=driver -f values.yaml
```

### Controller and driver installed separately

Build the standalone controller from the exact same source revision (the source
manifest's default image can lag behind its code):

```sh
git clone https://github.com/kubernetes-sigs/container-object-storage-interface.git cosi
git -C cosi checkout 433b5d98d85d3239163b73861345d7a2dc93833f
docker build -f cosi/controller/Dockerfile -t YOUR_CONTROLLER_IMAGE cosi
docker push YOUR_CONTROLLER_IMAGE
kubectl apply --server-side -f chart/charts/cosi-crds/crds/
(cd cosi/controller && kustomize edit set image \
  gcr.io/k8s-staging-sig-storage/objectstorage-controller=YOUR_CONTROLLER_IMAGE)
kubectl apply -k cosi/controller
helm upgrade --install ceph-cosi ./chart --namespace rook-ceph --create-namespace \
  --set image=YOUR_BUILT_IMAGE --set mode=driver -f values.yaml
```

### Bundled controller and driver (2-in-1)

For a cluster without a COSI controller:

```sh
helm upgrade --install ceph-cosi ./chart --namespace rook-ceph --create-namespace \
  --set image=YOUR_BUILT_IMAGE --set mode=bundled --set crds.install=true -f values.yaml
```

If the CRDs are already managed by the platform, omit `--set crds.install=true`.
When switching to an external controller, stop the bundled controller before
starting the external one. When switching the other way, stop the external
controller first. Existing claims and buckets remain; reconciliation pauses during
that handover.

## Backend configuration

The driver name is `cosi.ceph.objectstorage.k8s.io` by default; `driverPrefix`
changes its first label. Administrators create v1alpha2 BucketClass and
BucketAccessClass resources with this driver name. Both classes use the existing
Ceph parameters `objectStoreUserSecretName` and `objectStoreUserSecretNamespace`.
The referenced RGW administrator Secret contains `AccessKey`, `SecretKey`, and
`Endpoint`. Use a dedicated RGW provisioning user with the required bucket and
user management permissions. Applications select claims and access modes, never
administrator credentials. See `examples/alpha2.yaml` for the API shape.

The existing RGW IAM-account mode is preserved and adapted to v1alpha2. It
currently accepts exactly one bucket per BucketAccess; use separate accesses
for multiple buckets. Both AdminOps and IAM policies honor requested access modes.

## CI and releases

The reusable `codemowers/workflows` v2.3.0 image and Helm workflows test and build
linux/amd64 and linux/arm64 images. A `vMAJOR.MINOR.PATCH` tag publishes
`ghcr.io/codemowers/ceph-cosi` and the chart at
`oci://ghcr.io/codemowers/charts/ceph-cosi`, stamped with the image index digest.

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build ./cmd/ceph-cosi-driver
helm lint chart
```

RGW integration must be validated against your Ceph version before production use.
