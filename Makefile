.PHONY: build test vet clean dev-up dev-down dev-delete agones-deploy agones-delete app-image app-deploy app-delete app-forward

MINIKUBE_PROFILE ?= agones
K8S_VERSION ?= v1.36.5
# infra/k8s/bootstrap/minikube/agones/patches/deployment.yaml の MIN_PORT / MAX_PORT と合わせる。
GAMESERVER_PORTS ?= 7000-7100
AGONES_MANIFEST := infra/k8s/bootstrap/minikube/agones
# infra/k8s/app/overlays/minikube/kustomization.yaml の images の newTag と合わせる。
APP_TAG := dev
APP_MANIFEST := infra/k8s/app/overlays/minikube
# infra/k8s/app/base/kustomization.yaml の namespace と合わせる。
APP_NAMESPACE := agones-chat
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

# minikube のノードの中でビルドする。-f のパスはビルドコンテキスト（.）からの相対パス。
app-image:
	minikube -p $(MINIKUBE_PROFILE) image build -t agones-chat/server:$(APP_TAG) -f cmd/server/Dockerfile .
	minikube -p $(MINIKUBE_PROFILE) image build -t agones-chat/api:$(APP_TAG) -f cmd/api/Dockerfile .

# タグを使い回すので、イメージを作り直したあとは app-delete してから app-deploy する。
app-deploy:
	$(KUBECTL) apply -k $(APP_MANIFEST)
	$(KUBECTL) -n $(APP_NAMESPACE) wait --for=jsonpath='{.status.readyReplicas}'=1 fleet/chat-server --timeout=3m
	$(KUBECTL) -n $(APP_NAMESPACE) rollout status deployment/chat-api --timeout=3m

# namespace ごと消す。
app-delete:
	$(KUBECTL) delete -k $(APP_MANIFEST) --ignore-not-found

# マッチング API を Mac の 127.0.0.1:8080 に出す。Ctrl-C で止める。
app-forward:
	$(KUBECTL) -n $(APP_NAMESPACE) port-forward service/chat-api 8080:8080
