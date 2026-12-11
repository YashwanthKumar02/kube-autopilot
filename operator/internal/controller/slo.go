package controller

import (
	"fmt"
	"strconv"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	platformv1alpha1 "github.com/Kaizoku-02/kube-autopilot/operator/api/v1alpha1"
)

// sloWindows are the rate windows the burn-rate alerts compare; 30d is the SLO period.
const annotationSummary = "summary" // read by Alertmanager notification templates

var sloWindows = []string{"5m", "30m", "1h", "2h", "6h", "1d", "3d", "30d"}

// sloRules builds the recording rules (SLIs) and multi-window, multi-burn-rate alerts from the
// Google SRE workbook, chapter "Alerting on SLOs". The app must export http_requests_total
// (with a code label) and the http_request_duration_seconds histogram.
func sloRules(ps *platformv1alpha1.PlatformService) monitoringv1.PrometheusRuleSpec {
	sel := fmt.Sprintf(`namespace=%q,service=%q`, ps.Spec.Team, ps.Name)
	target, _ := strconv.ParseFloat(ps.Spec.SLO.AvailabilityTarget, 64) // format enforced by the CRD pattern
	// "99.5" -> allowed error ratio "0.005". 6 significant digits drop float noise
	// (1 - 99.5/100 is 0.0050000000000000044 in binary floating point).
	budget := strconv.FormatFloat((100-target)/100, 'g', 6, 64)
	ids := map[string]string{"namespace": ps.Spec.Team, "service": ps.Name}

	var rules []monitoringv1.Rule
	for _, w := range sloWindows {
		rules = append(rules, monitoringv1.Rule{
			Record: "autopilot:sli_errors:ratio_rate" + w,
			// "or vector(0)": with no 5xx series at all the error rate is 0, not "no data".
			Expr: intstr.FromString(fmt.Sprintf(
				`(sum(rate(http_requests_total{%[1]s,code=~"5.."}[%[2]s])) or vector(0)) / sum(rate(http_requests_total{%[1]s}[%[2]s]))`,
				sel, w)),
			Labels: ids,
		})
	}
	burn := func(factor, long, short string) string {
		return fmt.Sprintf(`(autopilot:sli_errors:ratio_rate%[2]s{%[1]s} > (%[3]s * %[4]s) and autopilot:sli_errors:ratio_rate%[5]s{%[1]s} > (%[3]s * %[4]s))`,
			sel, long, factor, budget, short)
	}
	alertLabels := func(severity string) map[string]string {
		return map[string]string{"severity": severity, "team": ps.Spec.Team, "service": ps.Name}
	}

	rules = append(rules,
		// The targets as series, so dashboards can draw them and compute burn rates.
		monitoringv1.Rule{
			Record: "autopilot:slo_target:ratio",
			Expr:   intstr.FromString(fmt.Sprintf("vector(%s)", strconv.FormatFloat(target/100, 'g', 6, 64))),
			Labels: ids,
		},
		monitoringv1.Rule{
			Record: "autopilot:latency_target_seconds",
			Expr:   intstr.FromString(fmt.Sprintf("vector(%s)", strconv.FormatFloat(float64(ps.Spec.SLO.LatencyP99Ms)/1000, 'g', 6, 64))),
			Labels: ids,
		},
		monitoringv1.Rule{
			Record: "autopilot:error_budget_remaining:ratio",
			Expr:   intstr.FromString(fmt.Sprintf(`1 - autopilot:sli_errors:ratio_rate30d{%s} / %s`, sel, budget)),
			Labels: ids,
		},
		monitoringv1.Rule{
			Record: "autopilot:latency_p99_seconds:rate5m",
			Expr: intstr.FromString(fmt.Sprintf(
				`histogram_quantile(0.99, sum by (le) (rate(http_request_duration_seconds_bucket{%s}[5m])))`, sel)),
			Labels: ids,
		},
		// Page: at 14.4x the whole 30d budget is gone in ~2 days (2% of it per hour); at 6x in 5 days.
		monitoringv1.Rule{
			Alert:  "ErrorBudgetBurnFast",
			Expr:   intstr.FromString(burn("14.4", "1h", "5m") + " or " + burn("6", "6h", "30m")),
			For:    new(monitoringv1.Duration("2m")),
			Labels: alertLabels("page"),
			Annotations: map[string]string{
				annotationSummary: fmt.Sprintf("%s is burning its error budget fast (SLO %s%%)", ps.Name, ps.Spec.SLO.AvailabilityTarget),
			},
		},
		// Ticket: slower burns that would still spend the budget before the 30 days end.
		monitoringv1.Rule{
			Alert:  "ErrorBudgetBurnSlow",
			Expr:   intstr.FromString(burn("3", "1d", "2h") + " or " + burn("1", "3d", "6h")),
			For:    new(monitoringv1.Duration("15m")),
			Labels: alertLabels("ticket"),
			Annotations: map[string]string{
				annotationSummary: fmt.Sprintf("%s is slowly burning its error budget (SLO %s%%)", ps.Name, ps.Spec.SLO.AvailabilityTarget),
			},
		},
		monitoringv1.Rule{
			Alert: "LatencyP99High",
			Expr: intstr.FromString(fmt.Sprintf(`autopilot:latency_p99_seconds:rate5m{%s} > %s`,
				sel, strconv.FormatFloat(float64(ps.Spec.SLO.LatencyP99Ms)/1000, 'f', -1, 64))),
			For:    new(monitoringv1.Duration("5m")),
			Labels: alertLabels("ticket"),
			Annotations: map[string]string{
				annotationSummary: fmt.Sprintf("%s p99 latency is above %dms", ps.Name, ps.Spec.SLO.LatencyP99Ms),
			},
		},
		// Pod health from kube-state-metrics. The stock kube-prometheus alerts for this wait 15m;
		// these fire in minutes. Pods of a Deployment are <name>-<replicaset hash>-<suffix>, so
		// the regex can't match a service whose name merely starts with this one.
		monitoringv1.Rule{
			Alert: "PodsUnavailable",
			Expr: intstr.FromString(fmt.Sprintf(`kube_deployment_status_replicas_unavailable{namespace=%q,deployment=%q} > 0`,
				ps.Spec.Team, ps.Name)),
			For:    new(monitoringv1.Duration("2m")),
			Labels: alertLabels("ticket"),
			Annotations: map[string]string{
				annotationSummary: fmt.Sprintf("%s has pods that are not available (image pull, failing readiness or crashing)", ps.Name),
			},
		},
		monitoringv1.Rule{
			Alert: "ContainerRestarting",
			Expr: intstr.FromString(fmt.Sprintf(`sum(increase(kube_pod_container_status_restarts_total{namespace=%q,pod=~"%s-[a-z0-9]+-[a-z0-9]+"}[5m])) > 1`,
				ps.Spec.Team, ps.Name)),
			For:    new(monitoringv1.Duration("1m")),
			Labels: alertLabels("ticket"),
			Annotations: map[string]string{
				annotationSummary: fmt.Sprintf("%s containers are restarting (crash or OOMKilled)", ps.Name),
			},
		},
	)
	return monitoringv1.PrometheusRuleSpec{Groups: []monitoringv1.RuleGroup{{Name: "slo-" + ps.Name, Rules: rules}}}
}
