.PHONY: build test vet clean dev-up dev-down dev-delete agones-deploy agones-delete app-image app-deploy app-delete app-forward \
	gke-credentials gke-agones-deploy gke-image gke-app-deploy gke-app-delete gke-app-forward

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

# infra/tf/modules/gke-agones を呼び出したときの値（project_id、zone、cluster_name）と合わせる。
GKE_PROJECT ?= maoz-sandbox
GKE_ZONE ?= asia-northeast1-a
GKE_CLUSTER ?= agones-chat
# gcloud container clusters get-credentials が作る context の名前。
GKE_CONTEXT := gke_$(GKE_PROJECT)_$(GKE_ZONE)_$(GKE_CLUSTER)
# GKE の kubeconfig はリポジトリの中に置き、~/.kube/config を変えない（.gitignore 済み）。
# クラスタを消したら、このファイルも消してよい。
GKE_KUBECONFIG ?= $(CURDIR)/.kube/gke.kubeconfig
GKE_KUBECTL := kubectl --context $(GKE_CONTEXT)
# infra/k8s/app/overlays/gke/kustomization.yaml の images の newName と合わせる。
GKE_REGISTRY := asia-northeast1-docker.pkg.dev/$(GKE_PROJECT)/agones-chat
GKE_APP_MANIFEST := infra/k8s/app/overlays/gke
# helm repo add をせずに、チャートの URL を直接使う。
AGONES_CHART := https://agones.dev/chart/stable/agones-1.63.0.tgz
AGONES_VALUES := infra/k8s/bootstrap/gke/agones/values.yaml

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

# gke-* のターゲットでは、KUBECONFIG を GKE_KUBECONFIG にする。
gke-%: export KUBECONFIG = $(GKE_KUBECONFIG)

# terraform apply のあとに1回実行する。
gke-credentials:
	mkdir -p $(dir $(GKE_KUBECONFIG))
	gcloud container clusters get-credentials $(GKE_CLUSTER) --zone=$(GKE_ZONE) --project=$(GKE_PROJECT)

# GameServer を置く namespace を先に作る。Agones がそこに agones-sdk の ServiceAccount と RoleBinding を作るため。
# values.yaml の gameservers.namespaces と合わせる。2回目以降も失敗しないように apply で作る。
gke-agones-deploy:
	$(GKE_KUBECTL) create namespace $(APP_NAMESPACE) --dry-run=client -o yaml | $(GKE_KUBECTL) apply -f -
	helm --kube-context $(GKE_CONTEXT) upgrade --install agones $(AGONES_CHART) \
		--namespace agones-system --create-namespace -f $(AGONES_VALUES)
	$(GKE_KUBECTL) -n agones-system wait --for=condition=Available deployment --all --timeout=5m

# 事前に gcloud auth configure-docker asia-northeast1-docker.pkg.dev を実行しておく。
gke-image:
	docker buildx build --platform linux/amd64 -t $(GKE_REGISTRY)/server:$(APP_TAG) -f cmd/server/Dockerfile --push .
	docker buildx build --platform linux/amd64 -t $(GKE_REGISTRY)/api:$(APP_TAG) -f cmd/api/Dockerfile --push .

# タグを使い回すので、イメージを作り直したあとは gke-app-delete してから gke-app-deploy する。
gke-app-deploy:
	$(GKE_KUBECTL) apply -k $(GKE_APP_MANIFEST)
	$(GKE_KUBECTL) -n $(APP_NAMESPACE) wait --for=jsonpath='{.status.readyReplicas}'=1 fleet/chat-server --timeout=3m
	$(GKE_KUBECTL) -n $(APP_NAMESPACE) rollout status deployment/chat-api --timeout=3m

# namespace は消さない（gke-agones-deploy が作ったもの）。
gke-app-delete:
	$(GKE_KUBECTL) delete -k $(GKE_APP_MANIFEST) --ignore-not-found

# マッチング API を Mac の 127.0.0.1:8080 に出す。Ctrl-C で止める。
gke-app-forward:
	$(GKE_KUBECTL) -n $(APP_NAMESPACE) port-forward service/chat-api 8080:8080
