variable "image_uuid" {
  description = "Reviewed AutoDL public/private image UUID."
  type        = string
}

variable "desired_state" {
  description = "Keep stopped for cost safety; change to running for an active inference session."
  type        = string
  default     = "stopped"

  validation {
    condition     = contains(["running", "stopped"], var.desired_state)
    error_message = "desired_state must be running or stopped."
  }
}

variable "max_payg_price" {
  description = "Required create-time ceiling in raw AutoDL snapshot payg_price units."
  type        = number
}

variable "start_command" {
  description = "Optional short, idempotent command executed after power-on."
  type        = string
  default     = ""
}
