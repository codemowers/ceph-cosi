package main

import (
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"net/http"
	cosi "sigs.k8s.io/container-object-storage-interface/client/apis/objectstorage/v1alpha2"
	proto "sigs.k8s.io/container-object-storage-interface/proto"
	sidecar "sigs.k8s.io/container-object-storage-interface/sidecar/pkg/reconciler"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/event"
	metrics "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"testing"
)

// Register the actual reconcilers with a static REST mapper to catch collisions
// without needing a Kubernetes API server or RGW.
func TestBundledControllerRegistration(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := core.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := cosi.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	mapper := meta.NewDefaultRESTMapper(nil)
	for _, kind := range []string{"Bucket", "BucketClass", "BucketAccessClass"} {
		mapper.Add(cosi.GroupVersion.WithKind(kind), meta.RESTScopeRoot)
	}
	for _, kind := range []string{"BucketClaim", "BucketAccess"} {
		mapper.Add(cosi.GroupVersion.WithKind(kind), meta.RESTScopeNamespace)
	}
	mgr, err := ctrl.NewManager(&rest.Config{Host: "http://127.0.0.1:1"}, ctrl.Options{
		Scheme: scheme, Metrics: metrics.Options{BindAddress: "0"}, HealthProbeBindAddress: "0",
		MapperProvider: func(*rest.Config, *http.Client) (meta.RESTMapper, error) { return mapper, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	di := &sidecar.DriverInfo{Name: "cosi.ceph.objectstorage.k8s.io", SupportedProtocols: []proto.ObjectProtocol_Type{proto.ObjectProtocol_S3}}
	if err := setupControllers(mgr, di, true); err != nil {
		t.Fatal(err)
	}
}

func TestAccessStatusDoesNotLoop(t *testing.T) {
	old := &cosi.BucketAccess{}
	next := old.DeepCopy()
	next.Status.DriverName = "cosi.ceph.objectstorage.k8s.io"
	p := accessChanges()
	if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: next}) {
		t.Fatal("missed controller handoff")
	}
	old = next.DeepCopy()
	ready := true
	next.Status.ReadyToUse = &ready
	if p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: next}) {
		t.Fatal("readiness caused another grant")
	}
}
