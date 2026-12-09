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
`561f6cef30820bdcd11dac619c154268053f642c`. The Ceph migration builds on
[upstream PR #53](https://github.com/ceph/ceph-cosi/pull/53), updated to this revision.
The Codemowers COSI fork's `codemowers/release-0.2` fixes target v1alpha1 and are
**not included**: that branch cannot serve these v1alpha2 drivers. Port and test
those fixes before replacing this common pin; update both drivers together.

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
git -C cosi checkout 561f6cef30820bdcd11dac619c154268053f642c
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

The legacy `resources/` and Kustomize examples describe the upstream v1alpha1
sidecar deployment. Use this chart for the Codemowers v1alpha2 binary.

## CI and releases

The reusable `codemowers/workflows` v2.2.0 image and Helm workflows test and build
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

## Upstream documentation (v1alpha1)

# cosi-driver-ceph

Sample Driver that provides reference implementation for Container Object Storage Interface (COSI) API for [Ceph Object Store aka RADOS Gateway (RGW)](https://docs.ceph.com/en/latest/man/8/radosgw/)

## Installing CRDs, COSI controller, Node adapter

```console
kubectl create -k 'github.com/kubernetes-sigs/container-object-storage-interface//?ref=release-0.2'
```

Following pods will running in the container-object-storage-system namespace :

```console
NAME                                                   READY   STATUS    RESTARTS   AGE
container-object-storage-controller-64ff5586fb-jl96b   1/1     Running   0          2d6h
```

## Building, Installing, Setting Up

Code can be compiled using:

```bash
make build
```

Now build docker image and provide tag as `ceph/ceph-cosi-driver:latest`

```console
make container
Sending build context to Docker daemon  41.95MB
Step 1/5 : FROM gcr.io/distroless/static:latest
 ---> 1d9948f921db
Step 2/5 : LABEL maintainers="Ceph COSI Authors"
 ---> Using cache
 ---> 8659e9813ec5
Step 3/5 : LABEL description="Ceph COSI driver"
 ---> Using cache
 ---> 0c55b21ff64f
Step 4/5 : COPY ./cmd/ceph-cosi-driver/ceph-cosi-driver ceph-cosi-driver
 ---> a21275402998
Step 5/5 : ENTRYPOINT ["/ceph-cosi-driver"]
 ---> Running in 620bfa992683
Removing intermediate container 620bfa992683
 ---> 09575229056e
Successfully built 09575229056e

docker tag ceph-cosi-driver:latest ceph/ceph-cosi-driver:latest
```

Now start the sidecar and cosi driver with:

```console
kubectl apply -k .
kubectl -n ceph-cosi-driver get pods
NAME                                         READY   STATUS    RESTARTS   AGE
objectstorage-provisioner-6c8df56cc6-lqr26   2/2     Running   0          26h
```

## Create Bucket Requests, Bucket Access Request and consuming it in App

```console
kubectl create -f examples/bucketclass.yaml
kubectl create -f examples/bucketclaim.yaml
kubectl create -f examples/bucketaccessclass.yaml
kubectl create -f examples/bucketaccess.yaml
```

Need to provide access details for RGW server via secret and it needs to be referenced in BucketAccessClass and BucketClass.

```yaml
parameters:
  objectStoreUserSecretName: <secret name>
  objectStoreUserSecretNamespace: <namespace>
```

In the app, credentials can be consumed as secret volume mount using the secret name specified in the BucketAccess:

```yaml
spec:
  containers:
      volumeMounts:
        - name: cosi-secrets
          mountPath: /data/cosi
  volumes:
  - name: cosi-secrets
    secret:
      secretName: sample-access-secret
```

An example for awscli pods can be found at `examples/awscliapppod.yaml`. Credentials will be in json format in the file.

```json
{
      apiVersion: "v1alpha1",
      kind: "BucketInfo",
      metadata: {
          name: "ba-$uuid"
      },
      spec: {
          bucketName: "ba-$uuid",
          authenticationType: "KEY",
          endpoint: "https://rook-ceph-my-store:443",
          accessKeyID: "AKIAIOSFODNN7EXAMPLE",
          accessSecretKey: "wJalrXUtnFEMI/K...",
          region: "us-east-1",
          protocols: [
            "s3"
          ]
      }
    }
```

## Known limitations

1. Handle access policies for Bucket Access Request

## Configuration Options

| Option                    | Default value                          | Description                                                        |
| ------------------------- | -------------------------------------- | -------------------------------------------------------------------|
| `--driver-address`        | `unix:///var/lib/cosi/cosi.sock`       | COSI driver address, must be a UNIX socket                         |
| `--driver-prefix`         |  _empty_                               | prefix added before name, e.g, `<prefix>.ceph.objectstorage.k8s.io`|

### RGW IAM accounts

With Ceph Squid or later, you can use an existing RGW IAM account. Configure the credentials Secret as you would for an RGW user without an account, using `AccessKey`, `SecretKey`, and `Endpoint`. Use account root credentials or credentials with bucket and IAM management permissions. Reference the Secret using `objectStoreUserSecretName` and `objectStoreUserSecretNamespace`.

Set these parameters identically on **both** BucketClass and BucketAccessClass. Use `authenticationType: Key` on BucketAccessClass:

```yaml
parameters:
  objectStoreUserSecretName: <secret name>
  objectStoreUserSecretNamespace: <namespace>
  userProvisioningMode: iam
  rgwAccountID: <account ID>
  rgwTenant: <tenant> # omit for an account without a tenant
```

Buckets belong to the account; the credentials determine their tenant. Each BucketAccess gets an IAM user, key, and policy limited to its bucket. The driver stores the key in an internal Secret for retries and removes its IAM resources and Secret on revoke.

Omitting `userProvisioningMode` or setting it to `adminops` selects the default RGW Admin Ops mode.

## Integration with Rook

The ceph cosi driver integrates with [Rook](https://rook.io/) from v1.12 onwards to provide object storage for Kubernetes applications. More details can be found [here](https://rook.io/docs/rook/v1.12/Storage-Configuration/Object-Storage-RGW/cosi/).

### RGW IAM accounts managed by Rook

Follow Rook's [Object Store Accounts guide](https://rook.io/docs/rook/latest/Storage-Configuration/Object-Storage-RGW/ceph-object-accounts/) to create a `CephObjectStoreAccount`. Once the account is ready, retrieve its ID and root credentials Secret name:

```sh
kubectl -n rook-ceph get cephobjectstoreaccount my-account \
  -o jsonpath='{.status.accountID}{"\n"}{.status.rootAccountSecretName}{"\n"}'
```

Use the reported `accountID` from the account status as `rgwAccountID`. Copy `AccessKey` and `SecretKey` from the reported Secret into a COSI provisioning Secret, adding `Endpoint` with the RGW S3 endpoint URL. Reference that provisioning Secret through `objectStoreUserSecretName` and `objectStoreUserSecretNamespace` on both classes, together with the parameters described under [RGW IAM accounts](#rgw-iam-accounts).

Alternatively, use a `CephObjectStoreUser` associated with the account through `spec.accountRef.name`, as described in the Rook guide. Account users have no permissions by default; grant the user bucket and IAM management permissions before using its credentials for COSI provisioning.

## Community, discussion, contribution, and support

You can reach the maintainers of this project at:

- [Slack](https://kubernetes.slack.com/messages/sig-storage)
- [Mailing List](https://groups.google.com/forum/#!forum/kubernetes-sig-storage)

## Code of conduct

Participation in the Kubernetes community is governed by the [Kubernetes Code of Conduct](code-of-conduct.md).
