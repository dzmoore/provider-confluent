package clients

import (
	"context"
	"testing"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clusterv1alpha1 "github.com/crossplane-contrib/provider-confluent/apis/cluster/confluent/v1alpha1"
	namespacedv1alpha1 "github.com/crossplane-contrib/provider-confluent/apis/namespaced/confluent/v1alpha1"
	namespacedv1beta1 "github.com/crossplane-contrib/provider-confluent/apis/namespaced/v1beta1"
)

func TestProviderConfigIDScopes(t *testing.T) {
	legacy := &clusterv1alpha1.Environment{ObjectMeta: metav1.ObjectMeta{Name: "e"}}
	legacy.Spec.ProviderConfigReference = &xpv2.Reference{Name: "pc"}
	if got := providerConfigID(legacy); got != "cluster/pc" {
		t.Errorf("legacy cluster-scoped id = %q, want cluster/pc", got)
	}

	namespaced := &namespacedv1alpha1.Environment{ObjectMeta: metav1.ObjectMeta{Name: "e", Namespace: "team-a"}}
	namespaced.Spec.ProviderConfigReference = &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "pc"}
	if got := providerConfigID(namespaced); got != "ProviderConfig/team-a/pc" {
		t.Errorf("namespaced id = %q, want ProviderConfig/team-a/pc", got)
	}

	namespaced.Spec.ProviderConfigReference = &xpv2.ProviderConfigReference{Kind: "ClusterProviderConfig", Name: "shared"}
	if got := providerConfigID(namespaced); got != "ClusterProviderConfig/shared" {
		t.Errorf("shared id = %q, want ClusterProviderConfig/shared", got)
	}
}

func TestResolveModernProviderConfigs(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := namespacedv1beta1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := namespacedv1alpha1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	newEnv := func(kind, name string) *namespacedv1alpha1.Environment {
		e := &namespacedv1alpha1.Environment{
			TypeMeta:   metav1.TypeMeta{APIVersion: namespacedv1alpha1.CRDGroupVersion.String(), Kind: "Environment"},
			ObjectMeta: metav1.ObjectMeta{Name: "e", Namespace: "team-a", UID: "e-uid"},
		}
		e.Spec.ProviderConfigReference = &xpv2.ProviderConfigReference{Kind: kind, Name: name}
		return e
	}
	credentials := func(namespace string) namespacedv1beta1.ProviderCredentials {
		return namespacedv1beta1.ProviderCredentials{
			Source: xpv2.CredentialsSourceSecret,
			CommonCredentialSelectors: xpv2.CommonCredentialSelectors{
				SecretRef: &xpv2.SecretKeySelector{
					SecretReference: xpv2.SecretReference{Name: "credentials", Namespace: namespace},
					Key:             "credentials",
				},
			},
		}
	}

	t.Run("namespaced secret is in the resource namespace", func(t *testing.T) {
		pc := &namespacedv1beta1.ProviderConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "pc", Namespace: "team-a"},
			Spec:       namespacedv1beta1.ProviderConfigSpec{Credentials: credentials("elsewhere")},
		}
		env := newEnv("ProviderConfig", "pc")
		kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pc, env).Build()
		got, err := resolveModern(ctx, kube, env)
		if err != nil {
			t.Fatal(err)
		}
		if got.Credentials.SecretRef.Namespace != "team-a" {
			t.Errorf("secretRef namespace = %q, want team-a", got.Credentials.SecretRef.Namespace)
		}
	})

	t.Run("cluster provider config secret keeps its namespace", func(t *testing.T) {
		// The fake client keys cluster-scoped objects by namespace, unlike the
		// real client, so store it under the caller's namespace to reach it.
		pc := &namespacedv1beta1.ClusterProviderConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: "team-a"},
			Spec:       namespacedv1beta1.ProviderConfigSpec{Credentials: credentials("crossplane-system")},
		}
		env := newEnv("ClusterProviderConfig", "default")
		kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pc, env).Build()
		got, err := resolveModern(ctx, kube, env)
		if err != nil {
			t.Fatal(err)
		}
		if got.Credentials.SecretRef.Namespace != "crossplane-system" {
			t.Errorf("secretRef namespace = %q, want crossplane-system", got.Credentials.SecretRef.Namespace)
		}
	})
}
