resource "autodl_pro_instance" "inference" {
  name                 = "inference-pro6000"
  data_centers         = ["westDC3"]
  gpu_spec_uuid        = "pro6000-p"
  gpu_count            = 2
  image_uuid           = var.image_uuid
  cuda_version_min     = 128
  system_disk_extra_gb = 0

  desired_state  = var.desired_state
  max_payg_price = var.max_payg_price

  # Keep startup commands short and idempotent. AutoDL does not fail instance
  # startup when this command fails.
  start_command = var.start_command

  lifecycle {
    # Remove only in a reviewed change when release is intentional.
    prevent_destroy = true
  }
}
