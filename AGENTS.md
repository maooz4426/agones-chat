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
- ルームとの接続は WebSocket（`ws://<addr>/ws`）。1つのテキストメッセージ = 1つの JSON。マッチングとの通信は HTTP。
  - ブラウザのクライアントと TLS（`wss://`）は範囲外。
- 2段階で進める。1段階目が終わるまで2段階目に進まない。手順は `README.md` に書く。
  1. Agones なしで、手元でチャットアプリを完成させる。
  2. Agones に載せる。2a は手元の minikube、2b は GKE。

### 運用のルール
- クラスタの作成とデプロイ（`make dev-up`、`make agones-deploy`、`make app-deploy`、`make gke-*`、`terraform apply` / `destroy` など）は、ユーザーが手で実行する。
- 費用がかかる操作は、実行する前にユーザーに確認する。GKE は試したら destroy する。
- 秘密情報（kubeconfig、認証情報）はリポジトリに入れない。

### ディレクトリ構成
依存の向き: `cmd` → `adapter` / `infrastructure` → `usecase` → `domain`。

```
.
├── cmd/                         組み立て。フラグで infrastructure の実装を選ぶ（既定値 local）
│   ├── server/                  チャットルーム（GameServer）。-lifecycle=local|agones
│   ├── api/                     マッチング API。-allocator=local|agones
│   └── client/                  chat コマンド（create / join / connect）
├── internal/
│   ├── domain/                  Room、Message、Lifecycle と Allocator のインターフェース。標準ライブラリだけに依存する
│   ├── usecase/                 chatroom_service.go（1プロセス = 1ルームの進行）、matching_service.go（ルームの作成と検索）
│   ├── adapter/
│   │   ├── ws/                  ルームとの WebSocket 接続
│   │   └── httpapi/             マッチング API
│   └── infrastructure/          Lifecycle と Allocator の実装。2段階目で差し替えるのはこの層と cmd だけ
│       ├── local/               Agones なし（local.Lifecycle、local.Allocator）
│       └── agones/              Agones SDK と k8s API（agones.Lifecycle、agones.Allocator）
├── infra/
│   ├── k8s/                     kustomize。ファイルは kind ごとに分ける（namespace.yaml、deployment.yaml など）
│   │   ├── bootstrap/<環境>/<名前>/  クラスタを作ったあとに1回だけ入れるもの
│   │   │   ├── minikube/agones/  install.yaml と patch
│   │   │   └── gke/agones/       Helm の values.yaml
│   │   └── app/                  アプリ。namespace は agones-chat
│   │       ├── base/
│   │       └── overlays/<環境>/
│   │           ├── minikube/     namespace と agones-sdk の権限もここで作る
│   │           └── gke/          Artifact Registry のイメージを使う。namespace は入れない
│   └── tf/modules/gke-agones/   GKE のリソース（VPC、クラスタ、Artifact Registry など）。別のリポジトリから呼び出す
└── .kube/gke.kubeconfig         GKE の kubeconfig（.gitignore 済み）。make gke-* が KUBECONFIG に使う
```

### 設計の判断
- `agones-sdk`（GameServer の Pod が使う ServiceAccount と RoleBinding）の作り方が環境で違う。
  - minikube: install.yaml は `default` にしか作らないので、overlay で `agones-chat` に作る。
  - GKE: Helm の `gameservers.namespaces` で Agones が作る。そのため、namespace は overlay に入れず、`make gke-agones-deploy` が Agones より先に作る。アプリを消しても namespace と `agones-sdk` は残る。
- `infrastructure` は技術ごとにパッケージを分け、型名に役割を付ける。`agones` パッケージに SDK と k8s client の両方が入るので、server のバイナリにも k8s client が入る（約17MB → 52MB）。学習用なので許容する。
- GKE はゾーンの Standard クラスタ（無料枠を使うため）。Agones は Helm で入れ、chat-api は `make gke-app-forward` で Mac に出す。Terraform の provider、backend、API の有効化は、module を呼び出す側に書く。
