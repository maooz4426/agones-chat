output "cluster_name" {
  value = google_container_cluster.this.name
}

output "zone" {
  value = google_container_cluster.this.location
}

output "network_name" {
  value = google_compute_network.this.name
}

output "registry_url" {
  description = "make gke-image が push する場所。"
  value       = "${google_artifact_registry_repository.this.location}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.this.repository_id}"
}

output "get_credentials_command" {
  value = "gcloud container clusters get-credentials ${google_container_cluster.this.name} --zone=${google_container_cluster.this.location} --project=${var.project_id}"
}
