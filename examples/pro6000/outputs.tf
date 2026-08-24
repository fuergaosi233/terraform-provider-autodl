output "instance_id" {
  value = autodl_pro_instance.inference.instance_id
}

output "status" {
  value = autodl_pro_instance.inference.status
}

output "ssh_host" {
  value = autodl_pro_instance.inference.ssh_host
}

output "ssh_port" {
  value = autodl_pro_instance.inference.ssh_port
}

output "payg_price" {
  description = "Discounted price in the raw units returned by AutoDL."
  value       = autodl_pro_instance.inference.payg_price
}

output "service_6006_domain" {
  description = "Public AutoDL custom-service endpoint mapped to port 6006."
  value       = autodl_pro_instance.inference.service_6006_domain
}

output "service_6008_domain" {
  description = "Public AutoDL custom-service endpoint reserved for a second service."
  value       = autodl_pro_instance.inference.service_6008_domain
}
