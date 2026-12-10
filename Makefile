# kube-autopilot: run every target from WSL2 Ubuntu (see docs/tools.md).
SHELL := /bin/bash
.PHONY: up down deploy-operator demo-break demo-fix test
TF := terraform -chdir=infra
CLUSTER ?= kube-autopilot
# Not :latest: Kubernetes always pulls :latest images, and this one only exists inside kind.
OPERATOR_IMG ?= kube-autopilot-operator:dev

up: ## kind cluster + kube-prometheus-stack via Terraform
	$(TF) init -input=false
	$(TF) apply -auto-approve -input=false

down: ## destroy everything `up` created
	$(TF) destroy -auto-approve -input=false

deploy-operator: ## build operator image, load into kind, install CRD + controller
	$(MAKE) -C operator docker-build IMG=$(OPERATOR_IMG)
	kind load docker-image $(OPERATOR_IMG) --name $(CLUSTER)
	$(MAKE) -C operator deploy IMG=$(OPERATOR_IMG)
	kubectl -n kube-autopilot-operator-system rollout restart deploy/kube-autopilot-operator-controller-manager
	kubectl -n kube-autopilot-operator-system rollout status deploy/kube-autopilot-operator-controller-manager --timeout=180s

demo-break: ## inject a failure scenario (SCENARIO=...)
	@echo "demo-break: lands in M5"; exit 1

demo-fix: ## undo the injected failure
	@echo "demo-fix: lands in M5"; exit 1

test: ## everything testable so far; each milestone appends its tests here
	bash scripts/check-tools.sh
	$(TF) fmt -check -recursive
	$(TF) init -backend=false -input=false >/dev/null
	$(TF) validate
	$(MAKE) -C operator test
