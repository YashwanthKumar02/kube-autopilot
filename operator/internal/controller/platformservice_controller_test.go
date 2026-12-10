/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	platformv1alpha1 "github.com/Kaizoku-02/kube-autopilot/operator/api/v1alpha1"
)

// envtest runs a real API server and etcd but no other controllers: no Deployment
// controller (so pods never start), no garbage collector and no namespace controller.
// The tests therefore call Reconcile directly and check owner references and finalizer
// behaviour rather than waiting for objects to disappear.

type fakeBudget struct{ remaining float64 }

func (f fakeBudget) ErrorBudgetRemaining(context.Context, string, string) (float64, bool, error) {
	return f.remaining, true, nil
}

func newPlatformService(name, team string) *platformv1alpha1.PlatformService {
	return &platformv1alpha1.PlatformService{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       platformv1alpha1.PlatformServiceSpec{Image: "nginx:1.27", Team: team},
	}
}

var _ = Describe("PlatformService controller", Ordered, func() {
	const name, team = "checkout", "payments"
	key := types.NamespacedName{Namespace: team, Name: name}
	var r *PlatformServiceReconciler

	reconcileOnce := func(name string) {
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())
	}
	getPS := func(name string) *platformv1alpha1.PlatformService {
		ps := &platformv1alpha1.PlatformService{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, ps)).To(Succeed())
		return ps
	}
	getOwned := func(obj client.Object) {
		Expect(k8sClient.Get(ctx, key, obj)).To(Succeed())
		Expect(metav1.IsControlledBy(obj, getPS(name))).To(BeTrue(), "%T must be controlled by the PlatformService", obj)
	}

	BeforeAll(func() {
		r = &PlatformServiceReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
		Expect(k8sClient.Create(ctx, newPlatformService(name, team))).To(Succeed())
	})

	It("fills in defaults from the CRD schema", func() {
		ps := getPS(name)
		Expect(ps.Spec.Replicas).To(Equal(int32(2)))
		Expect(ps.Spec.Port).To(Equal(int32(8080)))
		Expect(ps.Spec.SLO.AvailabilityTarget).To(Equal("99.5"))
		Expect(ps.Spec.SLO.LatencyP99Ms).To(Equal(int32(300)))
		Expect(ps.Spec.Resources.Requests.Cpu().String()).To(Equal("50m"))
	})

	It("creates the team namespace and every owned object", func() {
		reconcileOnce(name)

		ps := getPS(name)
		Expect(ps.Finalizers).To(ContainElement(finalizerName))
		ns := &corev1.Namespace{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: team}, ns)).To(Succeed())
		Expect(ns.Labels).To(HaveKeyWithValue(labelManagedBy, managedBy))

		dep := &appsv1.Deployment{}
		getOwned(dep)
		Expect(*dep.Spec.Replicas).To(Equal(int32(2)))
		pod := dep.Spec.Template.Spec
		Expect(pod.ServiceAccountName).To(Equal(name))
		Expect(pod.Containers).To(HaveLen(1))
		Expect(pod.Containers[0].Image).To(Equal("nginx:1.27"))
		Expect(pod.Containers[0].Ports[0].ContainerPort).To(Equal(int32(8080)))
		Expect(pod.Containers[0].LivenessProbe.HTTPGet.Path).To(Equal("/healthz"))
		Expect(pod.Containers[0].ReadinessProbe.HTTPGet.Path).To(Equal("/readyz"))

		svc := &corev1.Service{}
		getOwned(svc)
		Expect(svc.Spec.Ports[0].Port).To(Equal(int32(8080)))

		hpa := &autoscalingv2.HorizontalPodAutoscaler{}
		getOwned(hpa)
		Expect(*hpa.Spec.MinReplicas).To(Equal(int32(2)))
		Expect(hpa.Spec.MaxReplicas).To(Equal(int32(6)))

		netpol := &networkingv1.NetworkPolicy{}
		getOwned(netpol)
		Expect(netpol.Spec.PolicyTypes).To(Equal([]networkingv1.PolicyType{networkingv1.PolicyTypeIngress}))
		Expect(netpol.Spec.Ingress[0].Ports[0].Port.IntValue()).To(Equal(8080))

		getOwned(&corev1.ServiceAccount{})
		role := &rbacv1.Role{}
		getOwned(role)
		Expect(role.Rules).To(Equal([]rbacv1.PolicyRule{{
			APIGroups: []string{""}, Resources: []string{"configmaps"}, ResourceNames: []string{name}, Verbs: []string{"get"},
		}}))
		binding := &rbacv1.RoleBinding{}
		getOwned(binding)
		Expect(binding.Subjects[0].Name).To(Equal(name))

		monitor := &monitoringv1.ServiceMonitor{}
		getOwned(monitor)
		Expect(monitor.Spec.Endpoints[0].Port).To(Equal("http"))

		rule := &monitoringv1.PrometheusRule{}
		getOwned(rule)
		var alerts []string
		for _, rl := range rule.Spec.Groups[0].Rules {
			if rl.Alert != "" {
				alerts = append(alerts, rl.Alert)
			}
		}
		Expect(alerts).To(ConsistOf("ErrorBudgetBurnFast", "ErrorBudgetBurnSlow", "LatencyP99High", "PodsUnavailable", "ContainerRestarting"))
		Expect(rule.Spec.Groups[0].Rules).To(ContainElement(HaveField("Expr.StrVal", ContainSubstring(`pod=~"checkout-[a-z0-9]+-[a-z0-9]+"`))))
		Expect(rule.Spec.Groups[0].Rules).To(ContainElement(HaveField("Expr.StrVal", ContainSubstring("(14.4 * 0.005)"))))
		Expect(rule.Spec.Groups[0].Rules).To(ContainElement(HaveField("Expr.StrVal", Equal("vector(0.995)"))))
		Expect(rule.Spec.Groups[0].Rules).To(HaveLen(17))

		ps = getPS(name)
		Expect(ps.Status.ObservedGeneration).To(Equal(ps.Generation))
		Expect(meta.IsStatusConditionFalse(ps.Status.Conditions, "Ready")).To(BeTrue(), "no pods run in envtest")
	})

	It("is idempotent: a second reconcile changes nothing", func() {
		objs := []client.Object{&appsv1.Deployment{}, &corev1.Service{}, &autoscalingv2.HorizontalPodAutoscaler{},
			&networkingv1.NetworkPolicy{}, &rbacv1.Role{}, &rbacv1.RoleBinding{},
			&monitoringv1.ServiceMonitor{}, &monitoringv1.PrometheusRule{}}
		before := map[int]string{}
		for i, obj := range objs {
			Expect(k8sClient.Get(ctx, key, obj)).To(Succeed())
			before[i] = obj.GetResourceVersion()
		}
		reconcileOnce(name)
		for i, obj := range objs {
			Expect(k8sClient.Get(ctx, key, obj)).To(Succeed())
			Expect(obj.GetResourceVersion()).To(Equal(before[i]), "%T was updated", obj)
		}
	})

	It("applies spec changes to the owned objects", func() {
		ps := getPS(name)
		ps.Spec.Image = "nginx:1.28"
		ps.Spec.Port = 9090
		Expect(k8sClient.Update(ctx, ps)).To(Succeed())
		reconcileOnce(name)

		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:1.28"))
		Expect(dep.Spec.Template.Spec.Containers[0].Ports[0].ContainerPort).To(Equal(int32(9090)))
		svc := &corev1.Service{}
		Expect(k8sClient.Get(ctx, key, svc)).To(Succeed())
		Expect(svc.Spec.Ports[0].Port).To(Equal(int32(9090)))
		netpol := &networkingv1.NetworkPolicy{}
		Expect(k8sClient.Get(ctx, key, netpol)).To(Succeed())
		Expect(netpol.Spec.Ingress[0].Ports[0].Port.IntValue()).To(Equal(9090))
	})

	It("reverts drift: a hand-edited Deployment and a deleted Service come back", func() {
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		dep.Spec.Template.Spec.Containers[0].Image = "someone/edited:by-hand"
		Expect(k8sClient.Update(ctx, dep)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: team}})).To(Succeed())

		reconcileOnce(name)

		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:1.28"))
		Expect(k8sClient.Get(ctx, key, &corev1.Service{})).To(Succeed())
	})

	It("leaves the replica count to the HPA after creation", func() {
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		dep.Spec.Replicas = ptr.To[int32](5) // what the HPA does when it scales up
		Expect(k8sClient.Update(ctx, dep)).To(Succeed())

		reconcileOnce(name)

		Expect(k8sClient.Get(ctx, key, dep)).To(Succeed())
		Expect(*dep.Spec.Replicas).To(Equal(int32(5)))
	})

	It("reports the error budget and marks an exhausted budget as Degraded", func() {
		withBudget := &PlatformServiceReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Budget: fakeBudget{remaining: 0}}
		res, err := withBudget.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).NotTo(BeZero(), "budget must be re-read periodically")

		ps := getPS(name)
		Expect(ps.Status.ErrorBudgetRemaining).To(Equal("0.0%"))
		degraded := meta.FindStatusCondition(ps.Status.Conditions, "Degraded")
		Expect(degraded).NotTo(BeNil())
		Expect(degraded.Status).To(Equal(metav1.ConditionTrue))
		Expect(degraded.Reason).To(Equal("ErrorBudgetExhausted"))
	})

	It("rejects invalid specs at the API server", func() {
		bad := newPlatformService("bad-target", "payments")
		bad.Spec.SLO.AvailabilityTarget = "150"
		Expect(apierrors.IsInvalid(k8sClient.Create(ctx, bad))).To(BeTrue())

		ps := getPS(name)
		ps.Spec.Team = "another-team"
		err := k8sClient.Update(ctx, ps)
		Expect(apierrors.IsInvalid(err)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring("team is immutable"))
	})

	It("deletes the team namespace only when the team's last service is gone", func() {
		Expect(k8sClient.Create(ctx, newPlatformService("refunds", team))).To(Succeed())
		reconcileOnce("refunds")

		Expect(k8sClient.Delete(ctx, getPS(name))).To(Succeed())
		reconcileOnce(name)
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{Name: name}, &platformv1alpha1.PlatformService{}))).
			To(BeTrue(), "finalizer must be removed so the object can go")
		ns := &corev1.Namespace{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: team}, ns)).To(Succeed())
		Expect(ns.DeletionTimestamp).To(BeNil(), "refunds still uses the namespace")

		Expect(k8sClient.Delete(ctx, getPS("refunds"))).To(Succeed())
		reconcileOnce("refunds")
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: team}, ns)).To(Succeed())
		Expect(ns.DeletionTimestamp).NotTo(BeNil(), "last service gone: namespace is being deleted")
	})

	It("never deletes a namespace it did not create", func() {
		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "legacy"}})).To(Succeed())
		Expect(k8sClient.Create(ctx, newPlatformService("old-app", "legacy"))).To(Succeed())
		reconcileOnce("old-app")

		Expect(k8sClient.Delete(ctx, getPS("old-app"))).To(Succeed())
		reconcileOnce("old-app")

		ns := &corev1.Namespace{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "legacy"}, ns)).To(Succeed())
		Expect(ns.DeletionTimestamp).To(BeNil())
	})
})
