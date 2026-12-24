## AGENTS.md
AGENTS.mdを読み込んだら「AGENTS.mdを読み込みました」と報告するようにしてください

### コードの規約
- 基本的にコメントは書かない
    - トレードオフした箇所や仕様上気にしておく必要があると判断したものは記述する
- コメントは日本語で書く

### Go の規約
- インターフェースを実装する型には、コンパイル時の interface guard を書く。
  - 型定義の直後に置く: `var _ domain.Member = (*conn)(nil)`
  - 値レシーバで実装する型は `var _ domain.Lifecycle = nopLifecycle{}` と書く。
  - テスト用の fake にも書く。
- 1つのパッケージに複数の概念を入れるときは、ファイル名と型名に概念の名前を付ける（`chatroom_service.go` と `ChatroomService`）。
- テストはテーブル駆動で書く（`[]struct{ name string; ... }` + `t.Run`）。
  - ケース名（`name`）は接頭辞で始める。正常系は `正常: <内容>`、異常系は `異常: <内容>`。
  - 境界値などの特殊なケースにも、`正常:` か `異常:` のどちらかを付ける。
  - 手順がケースごとに大きく違う場合（ネットワークを使うテストなど）は、`run func(t *testing.T, ...)` をフィールドに持たせる。
### コミット規約

- コミットメッセージは Conventional Commits の形式にし、説明は日本語で書く（例: `feat: ホームに Writing セクションを追加する`）。

### プロジェクトの前提
- Agones の学習用プロジェクト。本番運用は目的にしない。
- 1チャットルーム = 1 GameServer（1プロセス、1コンテナ）。
  - 待機中の空きルーム = Ready、ルーム作成 = Allocation、会話中 = Allocated、全員退出 = `Shutdown()`。
- サーバーのライフサイクルは次の順番を守る。
  1. `Listen` が成功してから `Ready()` を呼ぶ。
  2. 一定間隔で `Health()` を呼ぶ。
  3. 最後の1人が抜けたら `Shutdown()` を呼び、プロセスを終了する。
  4. 割り当てられて（Allocated）から一定時間だれも入室しなかったら `Shutdown()` を呼び、プロセスを終了する。
     - Ready から数えない。Agones では Ready のまま割り当てを待つので、待機中のサーバーが終了してしまうため。
- 2段階で進める。1段階目が終わるまで2段階目に進まない。
  1. Agones なしで、手元でチャットアプリを完成させる。
  2. GKE に Agones を入れてデプロイする。
     - 2a. 手元の minikube に Agones を入れて試す（`make dev-up` → `make agones-deploy` → `make app-image` → `make app-deploy`）。
     - 2b. GKE にデプロイする（`make gke-credentials` → `make gke-agones-deploy` → `make gke-image` → `make gke-app-deploy`）。
       - GKE の kubeconfig は `.kube/gke.kubeconfig`（.gitignore 済み）に置く。`gke-*` のターゲットは `KUBECONFIG` をこのファイルにする。
       - クラスタはゾーンの Standard（無料枠を使うため）。Agones は Helm で入れる。chat-api は `make gke-app-forward` で Mac に出す。
       - クラスタ、VPC、ファイアウォール、Artifact Registry は Terraform の module（`infra/tf/modules/gke-agones`）で作る。module は別のリポジトリから呼び出し、provider、backend、API の有効化はそちらに書く。
       - `terraform apply` と `terraform destroy` は費用がかかるので、ユーザーが実行する。試したら destroy する。
       - Mac は arm64、GKE のノードは amd64。Dockerfile はクロスコンパイルで対象のアーキテクチャのバイナリを作る。
- k8s のマニフェストは `infra/k8s/` に置き、kustomize で組み立てる。ファイルは kind ごとに分ける（`namespace.yaml`、`deployment.yaml` など）。
  - クラスタを作ったあとに1回だけ入れるもの（Agones 本体など）は `infra/k8s/bootstrap/<環境>/<名前>/` に置く（例: `bootstrap/minikube/agones/`）。
  - アプリは `infra/k8s/app/base/` と `infra/k8s/app/overlays/<環境>/` に置く。
  - アプリは namespace `agones-chat` に置く。
    - Agones の install.yaml は、GameServer の Pod が使う権限（ServiceAccount `agones-sdk` と RoleBinding）を `default` にしか作らない。そのため、minikube の overlay で `agones-chat` に作る。
    - GKE では Helm の `gameservers.namespaces` で Agones が作る。そのため、namespace はアプリの overlay ではなく `bootstrap/gke/agones/namespace.yaml` に置き、Agones より先に作る（`make gke-agones-deploy`）。アプリを消しても namespace と `agones-sdk` は残る。
- minikube のインストールと、クラスタへのデプロイ（`make dev-up`、`make agones-deploy`、`make app-deploy`、`make gke-*` など）はユーザーが手で実行する。
- ルームとの接続は WebSocket（`ws://<addr>/ws`）。1つのテキストメッセージ = 1つの JSON。マッチングとの通信は HTTP。
  - ブラウザのクライアントと TLS（`wss://`）は範囲外。
- 費用がかかる操作（`gcloud` でのクラスタ作成など）は、実行する前にユーザーに確認する。
- 秘密情報（kubeconfig、認証情報）はリポジトリに入れない。

### 層の構成
- `internal/domain`（`package domain`）: Room、Message、Lifecycle と Allocator のインターフェース。標準ライブラリ以外に依存しない。
- `internal/usecase`（`package usecase`）: `chatroom_service.go`（1プロセス = 1ルームの進行）、`matching_service.go`（ルームの作成と検索）。
- `internal/adapter`: `ws`（ルームとの WebSocket 接続）、`httpapi`（マッチング API）。
- `internal/infrastructure`: Lifecycle と Allocator の実装。2段階目で差し替えるのはこの層と `cmd` の組み立てだけにする。
  - 技術ごとにパッケージを分け、型名に役割を付ける。`local`（Agones なし: `local.Lifecycle`、`local.Allocator`）、`agones`（Agones SDK と k8s API: `agones.Lifecycle`、`agones.Allocator`）。
  - `cmd` はフラグで実装を選ぶ（server は `-lifecycle`、api は `-allocator`）。既定値は `local`。
  - `agones` パッケージに SDK と k8s client の両方が入るので、server のバイナリにも k8s client が入る（約17MB → 52MB）。学習用なので許容する。
- 依存の向き: `cmd` → `adapter` / `infrastructure` → `usecase` → `domain`。

