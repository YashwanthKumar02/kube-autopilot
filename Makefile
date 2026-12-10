# kube-autopilot: run every target from WSL2 Ubuntu (see docs/tools.md).
SHELL := /bin/bash
.PHONY: up down deploy-operator demo-break demo-fix test
TF := terraform -chdir=infra

up: ## kind cluster + kube-prometheus-stack via Terraform
	$(TF) init -input=false
	$(TF) apply -auto-approve -input=false

down: ## destroy everything `up` created
	$(TF) destroy -auto-approve -input=false

deploy-operator: ## build operator image, load into kind, install CRD + controller
	@echo "deploy-operator: lands in M2"; exit 1

demo-break: ## inject a failure scenario (SCENARIO=...)
	@echo "demo-break: lands in M5"; exit 1

demo-fix: ## undo the injected failure
	@echo "demo-fix: lands in M5"; exit 1

test: ## everything testable so far; each milestone appends its tests here
	bash scripts/check-tools.sh
	$(TF) fmt -check -recursive
	$(TF) init -backend=false -input=false >/dev/null
	$(TF) validate
