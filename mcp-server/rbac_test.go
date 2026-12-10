package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"
)

// TestClusterRoleIsReadOnly guards the deployed permissions, the real security boundary.
func TestClusterRoleIsReadOnly(t *testing.T) {
	raw, err := os.ReadFile("deploy/rbac.yaml")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		var role rbacv1.ClusterRole
		if err := yaml.Unmarshal([]byte(doc), &role); err != nil {
			t.Fatal(err)
		}
		if role.Kind != "ClusterRole" && role.Kind != "Role" {
			continue
		}
		found = true
		for _, r := range role.Rules {
			for _, v := range r.Verbs {
				if v != "get" && v != "list" {
					t.Errorf("verb %q on %v", v, r.Resources)
				}
			}
			for _, res := range r.Resources {
				if res == "*" || res == "secrets" || res == "configmaps" || strings.HasPrefix(res, "pods/") && res != "pods/log" {
					t.Errorf("resource %q not allowed", res)
				}
			}
			if len(r.NonResourceURLs) > 0 || slices.Contains(r.APIGroups, "*") {
				t.Errorf("rule too broad: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("no ClusterRole in deploy/rbac.yaml")
	}
}
