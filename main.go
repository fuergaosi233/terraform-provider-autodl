package main

import (
	"context"
	"log"

	providerimpl "github.com/fuergaosi233/terraform-provider-autodl/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

var version = "dev"

func main() {
	err := providerserver.Serve(
		context.Background(),
		providerimpl.New(version),
		providerserver.ServeOpts{Address: "registry.terraform.io/fuergaosi233/autodl"},
	)
	if err != nil {
		log.Fatal(err)
	}
}
