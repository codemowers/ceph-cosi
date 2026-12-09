package main

import (
	"fmt"
	"os"

	"google.golang.org/grpc"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	cosi "sigs.k8s.io/container-object-storage-interface/client/apis/objectstorage/v1alpha2"
	controller "sigs.k8s.io/container-object-storage-interface/controller/pkg/reconciler"
	proto "sigs.k8s.io/container-object-storage-interface/proto"
	sidecar "sigs.k8s.io/container-object-storage-interface/sidecar/pkg/reconciler"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	metrics "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"slices"
)

// Both modes run the driver reconcilers in-process. Bundled mode additionally
// runs the cluster-wide claim/access initialization controllers.
func newManager(config *rest.Config, info *proto.DriverGetInfoResponse, conn *grpc.ClientConn) (ctrl.Manager, error) {
	if *mode != "driver" && *mode != "bundled" {
		return nil, fmt.Errorf("invalid mode %q: use driver or bundled", *mode)
	}
	namespace := os.Getenv("POD_NAMESPACE")
	if namespace == "" {
		return nil, fmt.Errorf("POD_NAMESPACE is required")
	}
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, err
	}
	if err := cosi.AddToScheme(scheme); err != nil {
		return nil, err
	}
	di, err := sidecar.ValidateAndSetDriverConnectionInfo(info, conn)
	if err != nil {
		return nil, err
	}
	mgr, err := ctrl.NewManager(config, ctrl.Options{
		Client: client.Options{Cache: &client.CacheOptions{DisableFor: []client.Object{&corev1.Secret{}}}},
		Scheme: scheme, Metrics: metrics.Options{BindAddress: "0"}, HealthProbeBindAddress: *probeAddress,
		LeaderElection: true, LeaderElectionID: "ceph-cosi-" + info.Name, LeaderElectionNamespace: namespace, LeaderElectionReleaseOnCancel: true,
	})
	if err != nil {
		return nil, err
	}
	if err := setupControllers(mgr, di, *mode == "bundled"); err != nil {
		return nil, err
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		return nil, err
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		return nil, err
	}
	return mgr, nil
}

func setupControllers(mgr ctrl.Manager, di *sidecar.DriverInfo, bundled bool) error {
	if err := (&sidecar.BucketReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), DriverInfo: *di}).SetupWithManager(mgr); err != nil {
		return err
	}
	// Both upstream packages otherwise register the name "bucketaccess".
	// Preserve upstream handoff/deletion/finalizer filtering to avoid status loops.
	if err := ctrl.NewControllerManagedBy(mgr).Named("ceph-bucketaccess").
		For(&cosi.BucketAccess{}).
		WithEventFilter(predicate.And(accessChanges(), predicate.NewPredicateFuncs(func(obj client.Object) bool {
			access, ok := obj.(*cosi.BucketAccess)
			return ok && access.Status.DriverName == di.Name
		}))).Complete(&sidecar.BucketAccessReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme(), DriverInfo: *di}); err != nil {
		return err
	}
	if bundled {
		if err := (&controller.BucketClaimReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}).SetupWithManager(mgr); err != nil {
			return err
		}
		if err := (&controller.BucketAccessReconciler{Client: mgr.GetClient(), Scheme: mgr.GetScheme()}).SetupWithManager(mgr); err != nil {
			return err
		}
	}

	return nil
}

// Matches the pinned upstream sidecar's update triggers. In particular, its own
// ReadyToUse, error and AccountID writes must not issue another backend grant.
func accessChanges() predicate.Funcs {
	return predicate.Funcs{UpdateFunc: func(e event.UpdateEvent) bool {
		old, ok := e.ObjectOld.(*cosi.BucketAccess)
		if !ok {
			return false
		}
		next, ok := e.ObjectNew.(*cosi.BucketAccess)
		if !ok {
			return false
		}
		return sidecarOwnsAccess(old) != sidecarOwnsAccess(next) ||
			(old.DeletionTimestamp.IsZero() && !next.DeletionTimestamp.IsZero()) ||
			(slices.Contains(old.Finalizers, cosi.ProtectionFinalizer) && !slices.Contains(next.Finalizers, cosi.ProtectionFinalizer))
	}}
}
func sidecarOwnsAccess(a *cosi.BucketAccess) bool {
	if _, ok := a.Annotations[cosi.ControllerManagementOverrideAnnotation]; ok {
		return false
	}
	if a.Status.DriverName == "" {
		return false
	}
	if !a.DeletionTimestamp.IsZero() {
		_, done := a.Annotations[cosi.SidecarCleanupFinishedAnnotation]
		return !done
	}
	return true
}
