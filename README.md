## Agones Chat

Agonesを使ったチャットアプリ

1つのチャットルームを、Agones の GameServer 1つ（1プロセス）で動かします。

- マッチング API（`chat-api`）が GameServerAllocation を作り、待機中（Ready）の GameServer を部屋に割り当てます。
- クライアント（`chat`）は、返ってきた GameServer のアドレスに WebSocket で直接つなぎます。
- 全員が退室すると、GameServer は `Shutdown()` を呼んで終了し、Fleet が新しい GameServer を補充します。

## チャットの使い方

クライアント（`chat`）をビルドします。

```sh
make build   # bin/chat ができる
```

| コマンド | 説明 |
|---|---|
| `./bin/chat create --name <名前>` | 部屋を作って入室する。部屋の ID（room_id）が表示される |
| `./bin/chat join <room_id> --name <名前>` | 作られた部屋に入室する |
| `./bin/chat connect <addr か ws:// の URL> --name <名前>` | マッチング API を通さずに、GameServer に直接つなぐ（確認用） |

マッチング API の URL は、`--api`、環境変数 `CHAT_API`、`http://127.0.0.1:8080` の順に使います。minikube と GKE では、`make app-forward`（GKE は `make gke-app-forward`）で `127.0.0.1:8080` に出すので、指定はいりません。

## minikube で動かす

### 必要なツール

```sh
brew install go minikube kubectl colima docker
```

- minikube は docker ドライバで動かします。docker のランタイムは colima を使います（Docker Desktop でも動きます）。
- Go は `go.mod` のバージョン（1.27.4）以上にします。

### 手順

```sh
# docker のランタイムを起動する（minikube の --memory=6g より大きくする）
colima start --cpu 4 --memory 8

make dev-up          # minikube（プロファイル agones）を作る
make agones-deploy   # Agones 1.63.0 を入れる
make app-image       # minikube の中でイメージをビルドする
make app-deploy      # Fleet、FleetAutoscaler、chat-api をデプロイする
```

別のターミナルで、マッチング API を `127.0.0.1:8080` に出します。

```sh
make app-forward
```

`make build` を実行し、「チャットの使い方」のとおりに `create` と `join` を試します。

### 片付け

```sh
make app-delete
make agones-delete
make dev-down     # 止める。消すときは make dev-delete
```

## GKE にデプロイする


### 必要なツール

```sh
brew install --cask gcloud-cli
brew install helm
brew install hashicorp/tap/terraform
gcloud auth login
gcloud components install gke-gcloud-auth-plugin
gcloud auth configure-docker asia-northeast1-docker.pkg.dev
```

- `gke-gcloud-auth-plugin` は PATH の通っていない場所に入ります。シェルの設定に次の行を足してください。
  ```sh
  export PATH="/opt/homebrew/share/google-cloud-sdk/bin:$PATH"
  ```
- イメージは `docker buildx` で amd64 向けにビルドします。colima を使う場合は `brew install docker-buildx` で入れてください（Docker Desktop には含まれています）。

### Terraform でリソースを作る

`infra/tf/modules/gke-agones` は、GKE で Agones を動かすための GCP のリソースを作る module です。

- VPC とサブネット（Pod 用と Service 用のセカンダリ範囲）
- ゲーム用ポート（TCP 7000-8000）のファイアウォール
- Artifact Registry のリポジトリ
- ノード用サービスアカウント（ログの書き込みと、Artifact Registry の読み取りだけ）
- ゾーンクラスタとノードプール

provider、backend、API の有効化は module に含めません。呼び出す側に書きます。

#### 呼び出し方

```hcl
provider "google" {
  project = "<project_id>"
}

resource "google_project_service" "this" {
  for_each = toset([
    "compute.googleapis.com",
    "container.googleapis.com",
    "artifactregistry.googleapis.com",
    "iam.googleapis.com",
  ])
  service            = each.value
  disable_on_destroy = false
}

module "agones_chat" {
  source = "git::ssh://git@github.com/maooz4426/agones-chat.git//infra/tf/modules/gke-agones?ref=<コミットかタグ>"

  project_id    = "<project_id>"
  region        = "asia-northeast1"
  zone          = "asia-northeast1-a"
  source_ranges = ["<自分のグローバル IP>/32"]

  depends_on = [google_project_service.this]
}
```

- `?ref=` でコミットかタグを固定してください。固定しないと、このリポジトリの main の変更で plan が変わります。
- このリポジトリは private です。`terraform init` を実行する環境に、このリポジトリを読む権限（SSH の鍵など）が必要です。
- `source_ranges` には、ゲーム用ポートに接続できる IP の範囲を入れます。自分のグローバル IP は `curl -s https://checkip.amazonaws.com` で調べられます。IP をコミットしたくない場合は、`TF_VAR_source_ranges` などで渡してください。

#### 入力

| 変数 | 既定値 | 説明 |
|---|---|---|
| `project_id` | （必須） | GCP のプロジェクト |
| `region` | （必須） | サブネットと Artifact Registry の場所 |
| `zone` | （必須） | クラスタの場所 |
| `source_ranges` | （必須） | ゲーム用ポートに接続できる IP の範囲 |
| `cluster_name` | `agones-chat` | クラスタの名前。Makefile の `GKE_CLUSTER` と合わせる |
| `repository_id` | `agones-chat` | Artifact Registry のリポジトリ |
| `kubernetes_version` | `1.36` | Agones 1.63 は 1.35〜1.37 に対応する |
| `node_count` | `2` | ノードの数 |
| `machine_type` | `e2-standard-2` | ノードのマシンタイプ |
| `game_port_range` | `7000-8000` | Agones の Helm チャートの既定値と合わせる |
| `subnet_cidr` | `10.0.0.0/24` | ノードの IP の範囲 |
| `pods_cidr` | `10.1.0.0/16` | Pod の IP の範囲 |
| `services_cidr` | `10.2.0.0/20` | Service の IP の範囲 |

#### 出力

| 出力 | 説明 |
|---|---|
| `cluster_name` | クラスタの名前 |
| `zone` | クラスタの場所 |
| `network_name` | VPC の名前 |
| `registry_url` | イメージの push 先 |
| `get_credentials_command` | kubeconfig を取得するコマンド（このリポジトリでは `make gke-credentials` を使う） |


### 手順


```sh
make gke-credentials     # kubeconfig を .kube/gke.kubeconfig に作る（~/.kube/config は変えない）
make gke-agones-deploy   # namespace を作り、Helm で Agones 1.63.0 を入れる
make gke-image           # amd64 のイメージを Artifact Registry に push する
make gke-app-deploy      # Fleet、FleetAutoscaler、chat-api をデプロイする
make gke-app-forward     # 別のターミナルで。マッチング API を 127.0.0.1:8080 に出す
```

チャットの試し方は minikube と同じです。

手で `kubectl` を使うときは、kubeconfig を指定します。

```sh
export KUBECONFIG=$PWD/.kube/gke.kubeconfig
kubectl -n agones-chat get fleet,gs -L agones-chat/room-id
```

### 別のプロジェクトで使う場合

- `make` の変数を上書きします: `make gke-image GKE_PROJECT=<project_id> GKE_ZONE=<zone> GKE_CLUSTER=<cluster_name>`
- `infra/k8s/app/overlays/gke/kustomization.yaml` の `images` の `newName` に、プロジェクト ID が書かれています。この値も変えてください。

### 片付け

```sh
make gke-app-delete
rm .kube/gke.kubeconfig
```
