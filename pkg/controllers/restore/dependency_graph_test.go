package restore

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	lasso "github.com/rancher/lasso/pkg/client"
	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	k8sv1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const testNamespace = "fleet-default"

var (
	capiClusterV1beta1 = schema.GroupVersionResource{Group: "cluster.x-k8s.io", Version: "v1beta1", Resource: "clusters"}
	capiClusterV1beta2 = schema.GroupVersionResource{Group: "cluster.x-k8s.io", Version: "v1beta2", Resource: "clusters"}
	capiMachineV1beta1 = schema.GroupVersionResource{Group: "cluster.x-k8s.io", Version: "v1beta1", Resource: "machines"}
	capiMachineV1beta2 = schema.GroupVersionResource{Group: "cluster.x-k8s.io", Version: "v1beta2", Resource: "machines"}
	rkeBootstrapV1     = schema.GroupVersionResource{Group: "rke.cattle.io", Version: "v1", Resource: "rkebootstraps"}
	secretV1           = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}
	namespaceV1        = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
)

type servedResource struct {
	gvr        schema.GroupVersionResource
	namespaced bool
}

type fakeSharedClientFactory struct {
	lasso.SharedClientFactory
	served map[schema.GroupVersionKind]servedResource
}

func (f *fakeSharedClientFactory) ResourceForGVK(gvk schema.GroupVersionKind) (schema.GroupVersionResource, bool, error) {
	res, ok := f.served[gvk]
	if !ok {
		return schema.GroupVersionResource{}, false, fmt.Errorf("no matches for kind %q in version %q", gvk.Kind, gvk.GroupVersion().String())
	}
	return res.gvr, res.namespaced, nil
}

func servedResources() map[schema.GroupVersionKind]servedResource {
	return map[schema.GroupVersionKind]servedResource{
		capiClusterV1beta1.GroupVersion().WithKind("Cluster"):  {gvr: capiClusterV1beta1, namespaced: true},
		capiClusterV1beta2.GroupVersion().WithKind("Cluster"):  {gvr: capiClusterV1beta2, namespaced: true},
		capiMachineV1beta1.GroupVersion().WithKind("Machine"):  {gvr: capiMachineV1beta1, namespaced: true},
		capiMachineV1beta2.GroupVersion().WithKind("Machine"):  {gvr: capiMachineV1beta2, namespaced: true},
		rkeBootstrapV1.GroupVersion().WithKind("RKEBootstrap"): {gvr: rkeBootstrapV1, namespaced: true},
		secretV1.GroupVersion().WithKind("Secret"):             {gvr: secretV1, namespaced: true},
		namespaceV1.GroupVersion().WithKind("Namespace"):       {gvr: namespaceV1, namespaced: false},
	}
}

func newTestHandler(t *testing.T, served map[schema.GroupVersionKind]servedResource) (*handler, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	dynamicClient := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	tracker := dynamicClient.Tracker()
	storageGVR := func(gvr schema.GroupVersionResource) schema.GroupVersionResource {
		if gvr.Group == capiClusterV1beta2.Group {
			return gvr.GroupResource().WithVersion(capiClusterV1beta2.Version)
		}
		return gvr
	}
	dynamicClient.PrependReactor("*", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		gvr := action.GetResource()
		storage := storageGVR(gvr)
		if storage == gvr {
			return false, nil, nil
		}
		var obj runtime.Object
		var err error
		switch action.GetVerb() {
		case "get":
			obj, err = tracker.Get(storage, action.GetNamespace(), action.(k8stesting.GetAction).GetName())
		case "create", "update":
			o := action.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured).DeepCopy()
			o.SetAPIVersion(storage.GroupVersion().String())
			if action.GetVerb() == "create" {
				err = tracker.Create(storage, o, action.GetNamespace())
			} else {
				err = tracker.Update(storage, o, action.GetNamespace())
			}
			obj = o
		default:
			return false, nil, nil
		}
		if err != nil {
			return true, nil, err
		}
		u := obj.(*unstructured.Unstructured).DeepCopy()
		u.SetAPIVersion(gvr.GroupVersion().String())
		return true, u, nil
	})
	dynamicClient.PrependReactor("create", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		obj := action.(k8stesting.CreateAction).GetObject().(*unstructured.Unstructured)
		obj.SetUID(types.UID("uid-" + obj.GetName()))
		obj.SetResourceVersion("1")
		return false, nil, nil
	})
	dynamicClient.PrependReactor("update", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		obj := action.(k8stesting.UpdateAction).GetObject().(*unstructured.Unstructured)
		existing, err := tracker.Get(storageGVR(action.GetResource()), action.GetNamespace(), obj.GetName())
		if err == nil {
			obj.SetUID(existing.(*unstructured.Unstructured).GetUID())
		}
		return false, nil, nil
	})
	return &handler{
		ctx:                 context.Background(),
		dynamicClient:       dynamicClient,
		sharedClientFactory: &fakeSharedClientFactory{served: served},
	}, dynamicClient
}

type ownerRef struct {
	apiVersion, kind, name string
}

type testObject struct {
	gvr       schema.GroupVersionResource
	kind      string
	namespace string
	name      string
	owners    []ownerRef
}

func newBackup(objects ...testObject) ObjectsFromBackupCR {
	backup := ObjectsFromBackupCR{
		crdInfoToData:                   map[objInfo]unstructured.Unstructured{},
		clusterscopedResourceInfoToData: map[objInfo]unstructured.Unstructured{},
		namespacedResourceInfoToData:    map[objInfo]unstructured.Unstructured{},
		resourcesFromBackup:             map[string]bool{},
	}
	for _, o := range objects {
		obj := unstructured.Unstructured{Object: map[string]any{}}
		obj.SetAPIVersion(o.gvr.GroupVersion().String())
		obj.SetKind(o.kind)
		obj.SetName(o.name)
		obj.SetNamespace(o.namespace)
		if len(o.owners) > 0 {
			var refs []any
			for _, owner := range o.owners {
				refs = append(refs, map[string]any{
					"apiVersion": owner.apiVersion,
					"kind":       owner.kind,
					"name":       owner.name,
					"uid":        "uid-from-source-cluster",
				})
			}
			obj.Object[metadataMapKey].(map[string]any)[ownerRefsMapKey] = refs
		}

		dir := fmt.Sprintf("%s.%s#%s", o.gvr.Resource, o.gvr.Group, o.gvr.Version)
		info := objInfo{
			Name:       o.name,
			Namespace:  o.namespace,
			GVR:        o.gvr,
			ConfigPath: filepath.Join(dir, o.namespace, o.name+".json"),
		}
		backup.resourcesFromBackup[info.ConfigPath] = true
		if o.namespace == "" {
			backup.clusterscopedResourceInfoToData[info] = obj
		} else {
			backup.namespacedResourceInfoToData[info] = obj
		}
	}
	return backup
}

func restoreFromBackup(t *testing.T, h *handler, backup ObjectsFromBackupCR) {
	t.Helper()
	created := map[string]bool{}
	createdOwners := map[string]bool{}
	numOwnerReferences := map[string]int{}

	ownerToDependentsList := map[string][]restoreObj{}
	var toRestore []restoreObj
	require.NoError(t, h.restoreClusterScopedResources(ownerToDependentsList, &toRestore, numOwnerReferences, created, createdOwners, backup, nil))

	ownerToDependentsList = map[string][]restoreObj{}
	toRestore = []restoreObj{}
	require.NoError(t, h.restoreNamespacedResources(ownerToDependentsList, &toRestore, numOwnerReferences, created, createdOwners, backup, nil))
}

func getObject(t *testing.T, client *dynamicfake.FakeDynamicClient, gvr schema.GroupVersionResource, namespace, name string) *unstructured.Unstructured {
	t.Helper()
	obj, err := client.Resource(gvr).Namespace(namespace).Get(context.Background(), name, k8sv1.GetOptions{})
	require.NoError(t, err, "expected %s %s/%s to be restored", gvr.String(), namespace, name)
	return obj
}

func assertNotRestored(t *testing.T, client *dynamicfake.FakeDynamicClient, gvr schema.GroupVersionResource, namespace, name string) {
	t.Helper()
	_, err := client.Resource(gvr).Namespace(namespace).Get(context.Background(), name, k8sv1.GetOptions{})
	assert.Error(t, err, "expected %s %s/%s not to be restored", gvr.String(), namespace, name)
}

func capiChain(machineOwnerAPIVersion, bootstrapOwnerAPIVersion string) []testObject {
	return []testObject{
		{gvr: capiClusterV1beta2, kind: "Cluster", namespace: testNamespace, name: "custom"},
		{gvr: capiMachineV1beta2, kind: "Machine", namespace: testNamespace, name: "custom-machine",
			owners: []ownerRef{{apiVersion: machineOwnerAPIVersion, kind: "Cluster", name: "custom"}}},
		{gvr: rkeBootstrapV1, kind: "RKEBootstrap", namespace: testNamespace, name: "custom-bootstrap",
			owners: []ownerRef{{apiVersion: bootstrapOwnerAPIVersion, kind: "Machine", name: "custom-machine"}}},
		{gvr: secretV1, kind: "Secret", namespace: testNamespace, name: "custom-bootstrap-machine-plan",
			owners: []ownerRef{{apiVersion: "rke.cattle.io/v1", kind: "RKEBootstrap", name: "custom-bootstrap"}}},
	}
}

func assertChainRestored(t *testing.T, client *dynamicfake.FakeDynamicClient, capiOwnerAPIVersion string) {
	t.Helper()
	getObject(t, client, capiClusterV1beta2, testNamespace, "custom")
	machine := getObject(t, client, capiMachineV1beta2, testNamespace, "custom-machine")
	bootstrap := getObject(t, client, rkeBootstrapV1, testNamespace, "custom-bootstrap")
	secret := getObject(t, client, secretV1, testNamespace, "custom-bootstrap-machine-plan")

	assert.Equal(t, []k8sv1.OwnerReference{{APIVersion: capiOwnerAPIVersion, Kind: "Cluster", Name: "custom", UID: "uid-custom"}}, machine.GetOwnerReferences())
	assert.Equal(t, []k8sv1.OwnerReference{{APIVersion: capiOwnerAPIVersion, Kind: "Machine", Name: "custom-machine", UID: "uid-custom-machine"}}, bootstrap.GetOwnerReferences())
	assert.Equal(t, []k8sv1.OwnerReference{{APIVersion: "rke.cattle.io/v1", Kind: "RKEBootstrap", Name: "custom-bootstrap", UID: "uid-custom-bootstrap"}}, secret.GetOwnerReferences())
}

func TestRestoreOwnerRefVersionMatchesBackup(t *testing.T) {
	h, client := newTestHandler(t, servedResources())
	restoreFromBackup(t, h, newBackup(capiChain("cluster.x-k8s.io/v1beta2", "cluster.x-k8s.io/v1beta2")...))
	assertChainRestored(t, client, "cluster.x-k8s.io/v1beta2")
}

func TestRestoreOwnerRefVersionDiffersFromBackup(t *testing.T) {
	h, client := newTestHandler(t, servedResources())
	restoreFromBackup(t, h, newBackup(capiChain("cluster.x-k8s.io/v1beta1", "cluster.x-k8s.io/v1beta1")...))
	assertChainRestored(t, client, "cluster.x-k8s.io/v1beta1")
}

func TestRestoreOwnerRefVersionNotServed(t *testing.T) {
	served := servedResources()
	delete(served, capiClusterV1beta1.GroupVersion().WithKind("Cluster"))
	delete(served, capiMachineV1beta1.GroupVersion().WithKind("Machine"))
	h, client := newTestHandler(t, served)
	restoreFromBackup(t, h, newBackup(capiChain("cluster.x-k8s.io/v1beta1", "cluster.x-k8s.io/v1beta1")...))
	assertChainRestored(t, client, "cluster.x-k8s.io/v1beta2")
}

func TestRestoreMultipleOwnersWithMixedVersions(t *testing.T) {
	h, client := newTestHandler(t, servedResources())
	restoreFromBackup(t, h, newBackup(
		testObject{gvr: capiClusterV1beta2, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: capiMachineV1beta2, kind: "Machine", namespace: testNamespace, name: "custom-machine"},
		testObject{gvr: secretV1, kind: "Secret", namespace: testNamespace, name: "shared", owners: []ownerRef{
			{apiVersion: "cluster.x-k8s.io/v1beta2", kind: "Cluster", name: "custom"},
			{apiVersion: "cluster.x-k8s.io/v1beta1", kind: "Machine", name: "custom-machine"},
		}},
	))
	secret := getObject(t, client, secretV1, testNamespace, "shared")
	assert.Equal(t, []k8sv1.OwnerReference{
		{APIVersion: "cluster.x-k8s.io/v1beta2", Kind: "Cluster", Name: "custom", UID: "uid-custom"},
		{APIVersion: "cluster.x-k8s.io/v1beta1", Kind: "Machine", Name: "custom-machine", UID: "uid-custom-machine"},
	}, secret.GetOwnerReferences())
}

func TestRestoreNamespacedDependentOfClusterScopedOwner(t *testing.T) {
	h, client := newTestHandler(t, servedResources())
	restoreFromBackup(t, h, newBackup(
		testObject{gvr: namespaceV1, kind: "Namespace", name: testNamespace},
		testObject{gvr: secretV1, kind: "Secret", namespace: testNamespace, name: "owned-by-namespace",
			owners: []ownerRef{{apiVersion: "v1", kind: "Namespace", name: testNamespace}}},
	))
	secret := getObject(t, client, secretV1, testNamespace, "owned-by-namespace")
	assert.Equal(t, []k8sv1.OwnerReference{{APIVersion: "v1", Kind: "Namespace", Name: testNamespace, UID: types.UID("uid-" + testNamespace)}}, secret.GetOwnerReferences())
}

func TestRestoreOwnerBackedUpAtMultipleVersionsReleasesDependentsOnce(t *testing.T) {
	h, client := newTestHandler(t, servedResources())
	restoreFromBackup(t, h, newBackup(
		testObject{gvr: capiClusterV1beta1, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: capiClusterV1beta2, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: secretV1, kind: "Secret", namespace: testNamespace, name: "shared", owners: []ownerRef{
			{apiVersion: "cluster.x-k8s.io/v1beta2", kind: "Cluster", name: "custom"},
			{apiVersion: "cluster.x-k8s.io/v1beta2", kind: "Machine", name: "missing-machine"},
		}},
	))
	getObject(t, client, capiClusterV1beta2, testNamespace, "custom")
	assertNotRestored(t, client, secretV1, testNamespace, "shared")
}

func TestRestoreServedOwnerRefVersionIsKept(t *testing.T) {
	capiClusterV1beta3 := capiClusterV1beta2.GroupResource().WithVersion("v1beta3")
	served := servedResources()
	delete(served, capiClusterV1beta1.GroupVersion().WithKind("Cluster"))
	served[capiClusterV1beta3.GroupVersion().WithKind("Cluster")] = servedResource{gvr: capiClusterV1beta3, namespaced: true}
	h, client := newTestHandler(t, served)
	restoreFromBackup(t, h, newBackup(
		testObject{gvr: capiClusterV1beta1, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: capiClusterV1beta2, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: secretV1, kind: "Secret", namespace: testNamespace, name: "owned-by-cluster",
			owners: []ownerRef{{apiVersion: "cluster.x-k8s.io/v1beta3", kind: "Cluster", name: "custom"}}},
	))
	secret := getObject(t, client, secretV1, testNamespace, "owned-by-cluster")
	assert.Equal(t, []k8sv1.OwnerReference{{APIVersion: "cluster.x-k8s.io/v1beta3", Kind: "Cluster", Name: "custom", UID: "uid-custom"}}, secret.GetOwnerReferences())
}

func TestRestoreUnservedOwnerRefUsesMostPreferredBackupVersion(t *testing.T) {
	served := servedResources()
	delete(served, capiClusterV1beta1.GroupVersion().WithKind("Cluster"))
	capiClusterV1alpha1 := capiClusterV1beta2.GroupResource().WithVersion("v1alpha1")
	served[capiClusterV1alpha1.GroupVersion().WithKind("Cluster")] = servedResource{gvr: capiClusterV1alpha1, namespaced: true}
	h, client := newTestHandler(t, served)
	restoreFromBackup(t, h, newBackup(
		testObject{gvr: capiClusterV1alpha1, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: capiClusterV1beta2, kind: "Cluster", namespace: testNamespace, name: "custom"},
		testObject{gvr: secretV1, kind: "Secret", namespace: testNamespace, name: "owned-by-cluster",
			owners: []ownerRef{{apiVersion: "cluster.x-k8s.io/v1beta1", kind: "Cluster", name: "custom"}}},
	))
	secret := getObject(t, client, secretV1, testNamespace, "owned-by-cluster")
	assert.Equal(t, []k8sv1.OwnerReference{{APIVersion: "cluster.x-k8s.io/v1beta2", Kind: "Cluster", Name: "custom", UID: "uid-custom"}}, secret.GetOwnerReferences())
}

func TestSortKubeVersions(t *testing.T) {
	versions := []string{"v1beta1", "v1", "v2alpha1", "v1beta2", "v10"}
	sortKubeVersions(versions)
	assert.Equal(t, []string{"v10", "v1", "v1beta2", "v1beta1", "v2alpha1"}, versions)
}

func TestRestoreWarnsAboutDependentsWithMissingOwners(t *testing.T) {
	hook := logrustest.NewGlobal()
	defer hook.Reset()

	h, client := newTestHandler(t, servedResources())
	chain := capiChain("cluster.x-k8s.io/v1beta1", "cluster.x-k8s.io/v1beta1")
	restoreFromBackup(t, h, newBackup(chain[1:]...)) // the CAPI Cluster is not in the backup

	assertNotRestored(t, client, capiMachineV1beta2, testNamespace, "custom-machine")
	assertNotRestored(t, client, rkeBootstrapV1, testNamespace, "custom-bootstrap")
	assertNotRestored(t, client, secretV1, testNamespace, "custom-bootstrap-machine-plan")

	var warnings []string
	for _, entry := range hook.AllEntries() {
		if entry.Level == logrus.WarnLevel && strings.HasPrefix(entry.Message, "Could not restore") {
			warnings = append(warnings, entry.Message)
		}
	}
	// The whole chain is reported, sorted by backup path: Machine, RKEBootstrap, Secret.
	require.Len(t, warnings, 3)
	assert.Contains(t, warnings[0], "custom-machine")
	assert.Contains(t, warnings[0], "clusters.cluster.x-k8s.io/fleet-default/custom")
}
