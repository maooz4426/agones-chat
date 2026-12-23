.PHONY: build test vet clean dev-up dev-down dev-delete agones-deploy agones-delete agones-check agones-check-clean

MINIKUBE_PROFILE ?= agones
K8S_VERSION ?= v1.36.5
# infra/k8s/bootstrap/minikube/agones/patches/deployment.yaml の MIN_PORT / MAX_PORT と合わせる。
GAMESERVER_PORTS ?= 7000-7100
AGONES_EXAMPLE ?= https://raw.githubusercontent.com/googleforgames/agones/release-1.63.0/examples/simple-game-server
AGONES_MANIFEST := infra/k8s/bootstrap/minikube/agones
KUBECTL := kubectl --context $(MINIKUBE_PROFILE)

build:
	go build -o bin/server ./cmd/server
	go build -o bin/api ./cmd/api
	go build -o bin/chat ./cmd/client

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin

# colima が止まっているときは 4CPU / 8GiB で起動する。この設定は colima の default プロファイルに残る。
# --ports はクラスタを作るときだけ効く。変えるときは dev-delete してから作り直す。
dev-up:
	colima status >/dev/null 2>&1 || colima start --cpu 4 --memory 8
	minikube start -p $(MINIKUBE_PROFILE) --driver=docker --kubernetes-version=$(K8S_VERSION) \
		--cpus=4 --memory=6g --ports=$(GAMESERVER_PORTS):$(GAMESERVER_PORTS)

dev-down:
	minikube stop -p $(MINIKUBE_PROFILE)

dev-delete:
	minikube delete -p $(MINIKUBE_PROFILE)

agones-deploy:
	$(KUBECTL) apply --server-side -k $(AGONES_MANIFEST)
	$(KUBECTL) -n agones-system wait --for=condition=Available deployment --all --timeout=5m

agones-delete:
	-$(KUBECTL) delete fleets --all --all-namespaces
	-$(KUBECTL) delete gameservers --all --all-namespaces
	$(KUBECTL) delete -k $(AGONES_MANIFEST) --ignore-not-found

agones-check:
	$(KUBECTL) apply -f $(AGONES_EXAMPLE)/fleet-tcp.yaml
	$(KUBECTL) wait --for=jsonpath='{.status.readyReplicas}'=2 fleet/simple-game-server --timeout=3m
	$(KUBECTL) create -f $(AGONES_EXAMPLE)/gameserverallocation.yaml \
		-o jsonpath='{.status.state} {.status.gameServerName} port={.status.ports[0].port}{"\n"}'

agones-check-clean:
	$(KUBECTL) delete -f $(AGONES_EXAMPLE)/fleet-tcp.yaml --ignore-not-found
