variable "project_id" {
  type = string
}

variable "region" {
  description = "サブネットと Artifact Registry の場所（例: asia-northeast1）。"
  type        = string
}

variable "zone" {
  description = "クラスタの場所（例: asia-northeast1-a）。region の中のゾーンにする。"
  type        = string
}

variable "source_ranges" {
  description = "GameServer のポートに接続できる IP の範囲。"
  type        = list(string)

  # 0.0.0.0/0 を既定値にしないため、必須にする。
  validation {
    condition     = length(var.source_ranges) > 0
    error_message = "source_ranges に1つ以上の範囲を指定する。"
  }
}

variable "cluster_name" {
  description = "クラスタの名前。VPC などの名前にも使う。Makefile の GKE_CLUSTER と合わせる。"
  type        = string
  default     = "agones-chat"
}

variable "repository_id" {
  description = "Artifact Registry のリポジトリ。Makefile の GKE_REGISTRY と合わせる。"
  type        = string
  default     = "agones-chat"
}

variable "kubernetes_version" {
  description = "Agones 1.63 は 1.35、1.36、1.37 に対応する。"
  type        = string
  default     = "1.36"
}

variable "node_count" {
  type    = number
  default = 2
}

variable "machine_type" {
  type    = string
  default = "e2-standard-2"
}

variable "game_port_range" {
  description = "Agones の Helm チャートの gameservers.minPort / maxPort と合わせる。"
  type        = string
  default     = "7000-8000"
}

variable "subnet_cidr" {
  description = "ノードの IP の範囲。"
  type        = string
  default     = "10.0.0.0/24"
}

variable "pods_cidr" {
  description = "Pod の IP の範囲（サブネットのセカンダリ範囲）。"
  type        = string
  default     = "10.1.0.0/16"
}

variable "services_cidr" {
  description = "Service の ClusterIP の範囲（サブネットのセカンダリ範囲）。"
  type        = string
  default     = "10.2.0.0/20"
}
