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
	"fmt"
	"time"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	platformv1alpha1 "github.com/Kaizoku-02/kube-autopilot/operator/api/v1alpha1"
)

const (
	// portName names the container and Service port that probes and the ServiceMonitor use.
	portName       = "http"
	finalizerName  = "platform.autopilot.dev/team-namespace"
	labelName      = "app.kubernetes.io/name"
	labelManagedBy = "app.kubernetes.io/managed-by"
	managedBy      = "kube-autopilot"
)

// BudgetReader reports how much of a service's 30-day error budget is left (1 = untouched,
// 0 = spent). ok is false when there is no data yet.
type BudgetReader interface {
	ErrorBudgetRemaining(ctx context.Context, namespace, service string) (remaining float64, ok bool, err error)
}

// PlatformServiceReconciler turns a PlatformService into the objects that run it.
type PlatformServiceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Budget BudgetReader // nil: status.errorBudgetRemaining is not reported
}

// The operator never deletes the objects it owns (the garbage collector does), so it gets
// no delete verb on them. It deletes only the team namespace, from the finalizer.
// configmaps get: Kubernetes only lets you grant permissions you hold yourself, and the
// per-service Role grants get on the service's own ConfigMap.
// +kubebuilder:rbac:groups=platform.autopilot.dev,resources=platformservices,verbs=get;list;watch;update
// +kubebuilder:rbac:groups=platform.autopilot.dev,resources=platformservices/status,verbs=get;update
// +kubebuilder:rbac:groups=platform.autopilot.dev,resources=platformservices/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;delete
// +kubebuilder:rbac:groups="",resources=services;serviceaccounts,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles;rolebindings,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=prometheusrules;servicemonitors,verbs=get;list;watch;create;update

// Reconcile makes the cluster match one PlatformService. It is called on every change to the
// PlatformService or to anything it owns, so every step must be safe to repeat.
func (r *PlatformServiceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	ps := &platformv1alpha1.PlatformService{}
	if err := r.Get(ctx, req.NamespacedName, ps); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err) // deleted: owned objects are garbage collected
	}

	if !ps.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.finalize(ctx, ps)
	}
	if controllerutil.AddFinalizer(ps, finalizerName) {
		if err := r.Update(ctx, ps); err != nil {
			return ctrl.Result{}, err
		}
	}

	if err := r.ensureNamespace(ctx, ps); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcileChildren(ctx, ps); err != nil {
		return ctrl.Result{}, err
	}
	return r.updateStatus(ctx, ps)
}

// ensureNamespace creates the team namespace if missing. An existing namespace is used as is
// and, lacking our label, is never deleted by the finalizer.
func (r *PlatformServiceReconciler) ensureNamespace(ctx context.Context, ps *platformv1alpha1.PlatformService) error {
	ns := &corev1.Namespace{}
	err := r.Get(ctx, client.ObjectKey{Name: ps.Spec.Team}, ns)
	if apierrors.IsNotFound(err) {
		ns.Name = ps.Spec.Team
		ns.Labels = map[string]string{labelManagedBy: managedBy}
		return r.Create(ctx, ns)
	}
	return err
}

// finalize runs once the PlatformService is marked for deletion. Owned objects are removed by
// the garbage collector; the shared team namespace needs a decision, so it is handled here.
func (r *PlatformServiceReconciler) finalize(ctx context.Context, ps *platformv1alpha1.PlatformService) error {
	if !controllerutil.ContainsFinalizer(ps, finalizerName) {
		return nil
	}
	all := &platformv1alpha1.PlatformServiceList{}
	if err := r.List(ctx, all); err != nil {
		return err
	}
	shared := false
	for _, other := range all.Items {
		if other.Name != ps.Name && other.Spec.Team == ps.Spec.Team && other.DeletionTimestamp.IsZero() {
			shared = true
		}
	}
	if !shared {
		ns := &corev1.Namespace{}
		err := r.Get(ctx, client.ObjectKey{Name: ps.Spec.Team}, ns)
		switch {
		case err == nil && ns.Labels[labelManagedBy] == managedBy:
			if err := r.Delete(ctx, ns); client.IgnoreNotFound(err) != nil {
				return err
			}
		case client.IgnoreNotFound(err) != nil:
			return err
		}
	}
	controllerutil.RemoveFinalizer(ps, finalizerName)
	return r.Update(ctx, ps)
}

// reconcileChildren creates or updates every owned object. Each mutate function sets only the
// fields this operator decides; fields set by the API server or by others (such as replicas,
// set by the HPA) are left alone, so a repeat run sends no update.
func (r *PlatformServiceReconciler) reconcileChildren(ctx context.Context, ps *platformv1alpha1.PlatformService) error {
	ns, name, port := ps.Spec.Team, ps.Name, ps.Spec.Port
	objMeta := metav1.ObjectMeta{Name: name, Namespace: ns}
	selector := map[string]string{labelName: name}

	dep := &appsv1.Deployment{ObjectMeta: objMeta}
	svc := &corev1.Service{ObjectMeta: objMeta}
	hpa := &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: objMeta}
	netpol := &networkingv1.NetworkPolicy{ObjectMeta: objMeta}
	sa := &corev1.ServiceAccount{ObjectMeta: objMeta}
	role := &rbacv1.Role{ObjectMeta: objMeta}
	binding := &rbacv1.RoleBinding{ObjectMeta: objMeta}
	monitor := &monitoringv1.ServiceMonitor{ObjectMeta: objMeta}
	rule := &monitoringv1.PrometheusRule{ObjectMeta: objMeta}

	children := []struct {
		obj    client.Object
		mutate func()
	}{
		{sa, func() {}},
		{role, func() {
			role.Rules = []rbacv1.PolicyRule{{
				APIGroups: []string{""}, Resources: []string{"configmaps"},
				ResourceNames: []string{name}, Verbs: []string{"get"},
			}}
		}},
		{binding, func() {
			binding.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name}
			binding.Subjects = []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: name, Namespace: ns}}
		}},
		{dep, func() {
			if dep.CreationTimestamp.IsZero() {
				dep.Spec.Replicas = new(ps.Spec.Replicas) // only at creation; afterwards the HPA owns it
			}
			dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: selector}
			dep.Spec.Template.Labels = selector
			pod := &dep.Spec.Template.Spec
			pod.ServiceAccountName = name
			if len(pod.Containers) != 1 {
				pod.Containers = []corev1.Container{{}}
			}
			c := &pod.Containers[0]
			c.Name = "app"
			c.Image = ps.Spec.Image
			c.Ports = []corev1.ContainerPort{{Name: portName, ContainerPort: port, Protocol: corev1.ProtocolTCP}}
			c.Resources = ps.Spec.Resources
			c.LivenessProbe = httpProbe("/healthz")
			c.ReadinessProbe = httpProbe("/readyz")
		}},
		{svc, func() {
			svc.Spec.Selector = selector
			svc.Spec.Ports = []corev1.ServicePort{{
				Name: portName, Port: port, TargetPort: intstr.FromString(portName), Protocol: corev1.ProtocolTCP,
			}}
		}},
		{hpa, func() {
			hpa.Spec.ScaleTargetRef = autoscalingv2.CrossVersionObjectReference{APIVersion: "apps/v1", Kind: "Deployment", Name: name}
			hpa.Spec.MinReplicas = new(ps.Spec.Replicas)
			hpa.Spec.MaxReplicas = 3 * ps.Spec.Replicas
			hpa.Spec.Metrics = []autoscalingv2.MetricSpec{{
				Type: autoscalingv2.ResourceMetricSourceType,
				Resource: &autoscalingv2.ResourceMetricSource{
					Name:   corev1.ResourceCPU,
					Target: autoscalingv2.MetricTarget{Type: autoscalingv2.UtilizationMetricType, AverageUtilization: ptr.To[int32](80)},
				},
			}}
		}},
		{netpol, func() {
			// Any policy selecting a pod denies all ingress it doesn't allow: so this is
			// "default deny, except TCP on the service port" (which also carries /metrics).
			netpol.Spec.PodSelector = metav1.LabelSelector{MatchLabels: selector}
			netpol.Spec.PolicyTypes = []networkingv1.PolicyType{networkingv1.PolicyTypeIngress}
			netpol.Spec.Ingress = []networkingv1.NetworkPolicyIngressRule{{
				Ports: []networkingv1.NetworkPolicyPort{{Protocol: new(corev1.ProtocolTCP), Port: new(intstr.FromInt32(port))}},
			}}
		}},
		{monitor, func() {
			monitor.Spec.Selector = metav1.LabelSelector{MatchLabels: selector}
			monitor.Spec.Endpoints = []monitoringv1.Endpoint{{Port: portName, Path: "/metrics", Interval: "15s"}}
		}},
		{rule, func() { rule.Spec = sloRules(ps) }},
	}

	for _, child := range children {
		_, err := controllerutil.CreateOrUpdate(ctx, r.Client, child.obj, func() error {
			labels := child.obj.GetLabels()
			if labels == nil {
				labels = map[string]string{}
			}
			labels[labelName] = name
			labels[labelManagedBy] = managedBy
			child.obj.SetLabels(labels)
			child.mutate()
			return controllerutil.SetControllerReference(ps, child.obj, r.Scheme)
		})
		if err != nil {
			return fmt.Errorf("reconciling %T %s/%s: %w", child.obj, ns, name, err)
		}
	}
	return nil
}

// httpProbe spells out every field, including the API server's defaults, so the stored
// object equals what we send and an unchanged spec never triggers an update.
func httpProbe(path string) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
			Path: path, Port: intstr.FromString(portName), Scheme: corev1.URISchemeHTTP,
		}},
		TimeoutSeconds: 1, PeriodSeconds: 10, SuccessThreshold: 1, FailureThreshold: 3,
	}
}

// updateStatus records what was observed: rollout state from the Deployment and, when a
// BudgetReader is configured, the remaining error budget.
func (r *PlatformServiceReconciler) updateStatus(ctx context.Context, ps *platformv1alpha1.PlatformService) (ctrl.Result, error) {
	dep := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ps.Spec.Team, Name: ps.Name}, dep); err != nil {
		return ctrl.Result{}, err
	}
	want := ptr.Deref(dep.Spec.Replicas, 1)
	rolledOut := dep.Status.ObservedGeneration >= dep.Generation &&
		dep.Status.UpdatedReplicas == want && dep.Status.AvailableReplicas == want

	ready := metav1.Condition{Type: "Ready", Status: metav1.ConditionTrue, Reason: "RolledOut",
		Message: fmt.Sprintf("%d/%d pods available", dep.Status.AvailableReplicas, want)}
	degraded := metav1.Condition{Type: "Degraded", Status: metav1.ConditionFalse, Reason: "Healthy", Message: ready.Message}
	if !rolledOut {
		ready.Status, ready.Reason = metav1.ConditionFalse, "PodsNotReady"
	}
	if dep.Status.AvailableReplicas < want {
		degraded.Status, degraded.Reason = metav1.ConditionTrue, "PodsUnavailable"
	}

	result := ctrl.Result{}
	if r.Budget != nil {
		result.RequeueAfter = time.Minute // the budget changes without any object changing
		remaining, ok, err := r.Budget.ErrorBudgetRemaining(ctx, ps.Spec.Team, ps.Name)
		switch {
		case err != nil:
			logf.FromContext(ctx).Error(err, "reading error budget") // status is still worth writing
		case ok:
			ps.Status.ErrorBudgetRemaining = fmt.Sprintf("%.1f%%", remaining*100)
			if remaining <= 0 {
				degraded.Status, degraded.Reason = metav1.ConditionTrue, "ErrorBudgetExhausted"
				degraded.Message = "error budget for the 30d window is spent"
			}
		}
	}

	ps.Status.ObservedGeneration = ps.Generation
	ready.ObservedGeneration, degraded.ObservedGeneration = ps.Generation, ps.Generation
	meta.SetStatusCondition(&ps.Status.Conditions, ready)
	meta.SetStatusCondition(&ps.Status.Conditions, degraded)
	if err := r.Status().Update(ctx, ps); err != nil {
		if apierrors.IsConflict(err) {
			// We read a cached copy older than the latest write (often our own); retry
			// shortly with a fresh one instead of logging an error.
			return ctrl.Result{RequeueAfter: time.Second}, nil
		}
		return ctrl.Result{}, err
	}
	return result, nil
}

// SetupWithManager watches PlatformServices and everything they own: a change to an owned
// object (for example a hand edit of the Deployment) re-runs Reconcile for its owner.
func (r *PlatformServiceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.PlatformService{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&autoscalingv2.HorizontalPodAutoscaler{}).
		Owns(&networkingv1.NetworkPolicy{}).
		Owns(&corev1.ServiceAccount{}).
		Owns(&rbacv1.Role{}).
		Owns(&rbacv1.RoleBinding{}).
		Owns(&monitoringv1.ServiceMonitor{}).
		Owns(&monitoringv1.PrometheusRule{}).
		Named("platformservice").
		Complete(r)
}
