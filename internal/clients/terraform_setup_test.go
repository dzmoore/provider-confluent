package clients

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"

	"github.com/crossplane-contrib/provider-confluent/apis/cluster/confluent/v1alpha1"
	clusterv1beta1 "github.com/crossplane-contrib/provider-confluent/apis/cluster/v1beta1"
)

// requireRedTests gates tests that pin behavior the current implementation
// does not have yet. They run only with RED_TESTS=1 so the normal suite stays
// green until the fix lands.
func requireRedTests(t *testing.T, reason string) {
	t.Helper()
	if os.Getenv("RED_TESTS") != "1" {
		t.Skip("red: " + reason + "; run with RED_TESTS=1")
	}
}

func TestTerraformSetupBuilderRejectsEndpointBeforeAdopt(t *testing.T) {
	requireRedTests(t, "the endpoint override is checked only after adopt contacts the endpoint")

	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"data":[],"metadata":{"next":""}}`))
	}))
	defer srv.Close()

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := clusterv1beta1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	creds, err := json.Marshal(map[string]string{
		"cloud_api_key":    "k",
		"cloud_api_secret": "s",
		"endpoint":         srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	pc := &clusterv1beta1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "default"}}
	pc.Spec.Credentials.Source = xpv2.CredentialsSourceSecret
	pc.Spec.Credentials.SecretRef = &xpv2.SecretKeySelector{
		SecretReference: xpv2.SecretReference{Name: "credentials", Namespace: "default"},
		Key:             "credentials",
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "credentials", Namespace: "default"},
		Data:       map[string][]byte{"credentials": creds},
	}
	env := &v1alpha1.Environment{
		TypeMeta:   metav1.TypeMeta{APIVersion: v1alpha1.CRDGroupVersion.String(), Kind: "Environment"},
		ObjectMeta: metav1.ObjectMeta{Name: "e", UID: types.UID("e-uid")},
	}
	env.Spec.ProviderConfigReference = &xpv2.Reference{Name: "default"}
	env.Spec.ForProvider.DisplayName = ptr("mine")
	meta.SetExternalCreatePending(env, time.Now().Add(-time.Second))

	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pc, secret, env).Build()
	setup := TerraformSetupBuilder("test", "test", NewEndpointPolicy(false, nil), logging.NewNopLogger(), nil)
	_, err = setup(context.Background(), kube, env)
	if err == nil || !strings.Contains(err.Error(), errEndpointOverride) {
		t.Fatalf("err = %v, want the endpoint override to be rejected", err)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("adopt contacted the endpoint %d time(s) before the endpoint override was rejected; want 0", n)
	}
}
