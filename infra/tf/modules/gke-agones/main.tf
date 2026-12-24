locals {
  # Agones の GKE の手順と同じタグ。ファイアウォールはこのタグのノードにだけ効く。
  # https://agones.dev/site/docs/installation/creating-cluster/gke/
  game_server_tag = "game-server"
}

# 既定の VPC は SSH や RDP を 0.0.0.0/0 に開いているので、専用の VPC を作る。
resource "google_compute_network" "this" {
  project                 = var.project_id
  name                    = var.cluster_name
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "this" {
  project       = var.project_id
  name          = var.cluster_name
  region        = var.region
  network       = google_compute_network.this.id
  ip_cidr_range = var.subnet_cidr

  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = var.pods_cidr
  }

  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = var.services_cidr
  }
}

# クライアントは GameServer のノードの外部 IP とポートに直接つなぐ。
resource "google_compute_firewall" "game_server" {
  project       = var.project_id
  name          = "${var.cluster_name}-game-server"
  network       = google_compute_network.this.name
  direction     = "INGRESS"
  source_ranges = var.source_ranges
  target_tags   = [local.game_server_tag]

  allow {
    protocol = "tcp"
    ports    = [var.game_port_range]
  }
}

resource "google_artifact_registry_repository" "this" {
  project       = var.project_id
  location      = var.region
  repository_id = var.repository_id
  format        = "DOCKER"
}

# 既定の Compute のサービスアカウントは、組織の設定によって権限がない場合があるので、ノード専用のものを作る。
# https://cloud.google.com/kubernetes-engine/docs/how-to/hardening-your-cluster
resource "google_service_account" "node" {
  project      = var.project_id
  account_id   = "${var.cluster_name}-node"
  display_name = "${var.cluster_name} GKE node"
}

resource "google_project_iam_member" "node" {
  project = var.project_id
  role    = "roles/container.defaultNodeServiceAccount"
  member  = "serviceAccount:${google_service_account.node.email}"
}

resource "google_artifact_registry_repository_iam_member" "node" {
  project    = var.project_id
  location   = google_artifact_registry_repository.this.location
  repository = google_artifact_registry_repository.this.name
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:${google_service_account.node.email}"
}

resource "google_container_cluster" "this" {
  project            = var.project_id
  name               = var.cluster_name
  location           = var.zone
  network            = google_compute_network.this.name
  subnetwork         = google_compute_subnetwork.this.name
  min_master_version = var.kubernetes_version

  # terraform destroy で消せるようにする。
  deletion_protection = false

  # ノードは google_container_node_pool で作る。remove_default_node_pool は provider で非推奨だが、
  # 代わりの方法（initial_node_count = 0）は GKE 1.36.4-gke.1469000 以降でしか使えないため、こちらを使う。
  remove_default_node_pool = true
  initial_node_count       = 1

  release_channel {
    channel = "REGULAR"
  }

  ip_allocation_policy {
    cluster_secondary_range_name  = "pods"
    services_secondary_range_name = "services"
  }
}

resource "google_container_node_pool" "this" {
  project    = var.project_id
  name       = "nodes"
  location   = var.zone
  cluster    = google_container_cluster.this.name
  node_count = var.node_count

  node_config {
    machine_type    = var.machine_type
    service_account = google_service_account.node.email
    oauth_scopes    = ["https://www.googleapis.com/auth/cloud-platform"]
    tags            = [local.game_server_tag]
  }

  # ノードが起動する前に、ログの書き込みとイメージの取得の権限を付けておく。
  depends_on = [
    google_project_iam_member.node,
    google_artifact_registry_repository_iam_member.node,
  ]
}
