package clients

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/crossplane-contrib/provider-confluent/apis/cluster/confluent/v1alpha1"
)

func newAdoptScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := v1alpha1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

func adoptCreds(url string) map[string]string {
	return map[string]string{"cloud_api_key": "k", "cloud_api_secret": "s", "endpoint": url}
}

func TestAdoptIdentityProviderByJWKS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/iam/v2/identity-providers" {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":[` +
			`{"id":"op-old","display_name":"mine","jwks_uri":"https://old/jwks","metadata":{"created_at":"2020-01-01T00:00:00Z"}},` +
			`{"id":"op-new","display_name":"mine","jwks_uri":"https://new/jwks","metadata":{"created_at":"2020-01-01T00:00:00Z"}}],"metadata":{"next":""}}`))
	}))
	defer srv.Close()

	ip := &v1alpha1.IdentityProvider{ObjectMeta: metav1.ObjectMeta{Name: "ip"}}
	ip.Spec.ForProvider.DisplayName = ptr("mine")
	ip.Spec.ForProvider.JwksURI = ptr("https://new/jwks")
	meta.SetExternalCreatePending(ip, time.Now().Add(-time.Second))
	kube := fake.NewClientBuilder().WithScheme(newAdoptScheme(t)).WithObjects(ip).Build()

	if err := adopt(context.Background(), logging.NewNopLogger(), kube, nil, ip, adoptCreds(srv.URL)); err != nil {
		t.Fatal(err)
	}
	if got := meta.GetExternalName(ip); got != "op-new" {
		t.Errorf("external name = %q, want op-new", got)
	}
}

func TestAdoptIdentityPool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/iam/v2/identity-providers/op-1/identity-pools" {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"pool-1","display_name":"mine","metadata":{"created_at":"` +
			time.Now().UTC().Format(time.RFC3339Nano) + `"}}],"metadata":{"next":""}}`))
	}))
	defer srv.Close()

	pool := &v1alpha1.IdentityPool{ObjectMeta: metav1.ObjectMeta{Name: "pool"}}
	pool.Spec.ForProvider.DisplayName = ptr("mine")
	pool.Spec.ForProvider.IdentityProvider = []v1alpha1.IdentityProviderParameters{{ID: ptr("op-1")}}
	meta.SetExternalCreatePending(pool, time.Now().Add(-time.Second))
	kube := fake.NewClientBuilder().WithScheme(newAdoptScheme(t)).WithObjects(pool).Build()

	if err := adopt(context.Background(), logging.NewNopLogger(), kube, nil, pool, adoptCreds(srv.URL)); err != nil {
		t.Fatal(err)
	}
	if got := meta.GetExternalName(pool); got != "pool-1" {
		t.Errorf("external name = %q, want pool-1", got)
	}
}

func TestAdoptCertificateAuthority(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/iam/v2/certificate-authorities" {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"ca-1","display_name":"mine","metadata":{"created_at":"2020-01-01T00:00:00Z"}}],"metadata":{"next":""}}`))
	}))
	defer srv.Close()

	ca := &v1alpha1.CertificateAuthority{ObjectMeta: metav1.ObjectMeta{Name: "ca"}}
	ca.Spec.ForProvider.DisplayName = ptr("mine")
	meta.SetExternalCreatePending(ca, time.Now().Add(-time.Second))
	kube := fake.NewClientBuilder().WithScheme(newAdoptScheme(t)).WithObjects(ca).Build()

	if err := adopt(context.Background(), logging.NewNopLogger(), kube, nil, ca, adoptCreds(srv.URL)); err != nil {
		t.Fatal(err)
	}
	if got := meta.GetExternalName(ca); got != "ca-1" {
		t.Errorf("external name = %q, want ca-1", got)
	}
}

func TestAdoptCertificatePool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/iam/v2/certificate-authorities/ca-1/identity-pools" {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"pool-1","display_name":"mine","metadata":{"created_at":"` +
			time.Now().UTC().Format(time.RFC3339Nano) + `"}}],"metadata":{"next":""}}`))
	}))
	defer srv.Close()

	pool := &v1alpha1.CertificatePool{ObjectMeta: metav1.ObjectMeta{Name: "pool"}}
	pool.Spec.ForProvider.DisplayName = ptr("mine")
	pool.Spec.ForProvider.CertificateAuthority = []v1alpha1.CertificatePoolCertificateAuthorityParameters{{ID: ptr("ca-1")}}
	meta.SetExternalCreatePending(pool, time.Now().Add(-time.Second))
	kube := fake.NewClientBuilder().WithScheme(newAdoptScheme(t)).WithObjects(pool).Build()

	if err := adopt(context.Background(), logging.NewNopLogger(), kube, nil, pool, adoptCreds(srv.URL)); err != nil {
		t.Fatal(err)
	}
	if got := meta.GetExternalName(pool); got != "pool-1" {
		t.Errorf("external name = %q, want pool-1", got)
	}
}

func TestAdoptCluster(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cmk/v2/clusters" || r.URL.Query().Get("environment") != "env-1" {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"lkc-1","spec":{"display_name":"mine"},"metadata":{"created_at":"` +
			time.Now().UTC().Format(time.RFC3339Nano) + `"}}],"metadata":{"next":""}}`))
	}))
	defer srv.Close()

	cluster := &v1alpha1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}}
	cluster.Spec.ForProvider.DisplayName = ptr("mine")
	cluster.Spec.ForProvider.Environment = []v1alpha1.ClusterEnvironmentParameters{{ID: ptr("env-1")}}
	meta.SetExternalCreatePending(cluster, time.Now().Add(-time.Second))
	kube := fake.NewClientBuilder().WithScheme(newAdoptScheme(t)).WithObjects(cluster).Build()

	if err := adopt(context.Background(), logging.NewNopLogger(), kube, nil, cluster, adoptCreds(srv.URL)); err != nil {
		t.Fatal(err)
	}
	if got := meta.GetExternalName(cluster); got != "lkc-1" {
		t.Errorf("external name = %q, want lkc-1", got)
	}
}

func TestAdoptSkipsWhenOperationRunning(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	k := &v1alpha1.APIKey{ObjectMeta: metav1.ObjectMeta{Name: "k", UID: "k-uid"}}
	k.Spec.ForProvider.DisplayName = ptr("k")
	k.Spec.ForProvider.Owner = []v1alpha1.OwnerParameters{{ID: ptr("sa-1"), APIVersion: ptr("iam/v2")}}
	meta.SetExternalCreatePending(k, time.Now().Add(-time.Minute))

	ops := tjcontroller.NewOperationStore(logging.NewNopLogger())
	if !ops.Tracker(k).LastOperation.MarkStart("create") {
		t.Fatal("could not mark the create as running")
	}

	kube := fake.NewClientBuilder().WithScheme(newAdoptScheme(t)).WithObjects(k).Build()
	if err := adopt(context.Background(), logging.NewNopLogger(), kube, ops, k, adoptCreds(srv.URL)); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("adopt made %d request(s) while an operation is running; want 0", got)
	}
	if got := meta.GetExternalName(k); got != "" {
		t.Errorf("external name = %q while an operation is running; want empty", got)
	}
}

func TestListAllPagination(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch r.URL.Query().Get("page") {
		case "":
			// Another host: listAll must keep the page path and query but use its own base.
			_, _ = w.Write([]byte(`{"data":[{"id":"env-1","display_name":"one"}],"metadata":{"next":"http://127.0.0.1:1/org/v2/environments?page=2"}}`))
		case "2":
			_, _ = w.Write([]byte(`{"data":[{"id":"env-2","display_name":"two"}],"metadata":{"next":""}}`))
		default:
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	items, err := listAll(context.Background(), srv.Client(), srv.URL, "/org/v2/environments", "k", "s")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "env-1" || items[1].ID != "env-2" {
		t.Errorf("items = %v, want env-1 and env-2", items)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(paths) != 2 || paths[0] != "/org/v2/environments?page_size=100" || paths[1] != "/org/v2/environments?page=2" {
		t.Errorf("requested paths = %v, want both pages", paths)
	}
}

func TestDeleteItemStatus(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		mu.Unlock()
		if r.Method != http.MethodDelete {
			http.Error(w, "unexpected "+r.Method, http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/error":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	if err := deleteItem(context.Background(), srv.Client(), srv.URL, "/missing", "k", "s"); err != nil {
		t.Errorf("DELETE 404 = %v, want nil", err)
	}
	if err := deleteItem(context.Background(), srv.Client(), srv.URL, "/error", "k", "s"); err == nil {
		t.Error("DELETE 500 = nil, want an error")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(methods) != 2 || methods[0] != http.MethodDelete || methods[1] != http.MethodDelete {
		t.Errorf("methods = %v, want both requests to use DELETE", methods)
	}
}
