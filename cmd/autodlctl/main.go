package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/fuergaosi233/terraform-provider-autodl/internal/autodl"
)

const (
	defaultEndpoint = "https://api.autodl.com"
	defaultTimeout  = 30 * time.Second
	defaultPoll     = 5 * time.Second
)

var version = "dev"

type app struct {
	out    io.Writer
	errOut io.Writer
	getenv func(string) string
}

type detailView struct {
	ID                 string `json:"id"`
	Status             string `json:"status"`
	Region             string `json:"region"`
	GPU                string `json:"gpu"`
	PaygPriceRaw       int64  `json:"payg_price_raw"`
	OriginPaygPriceRaw int64  `json:"origin_payg_price_raw"`
	SSHHost            string `json:"ssh_host,omitempty"`
	SSHPort            int64  `json:"ssh_port,omitempty"`
	Service6006        string `json:"service_6006_domain,omitempty"`
	Service6008        string `json:"service_6008_domain,omitempty"`
}

type balanceView struct {
	AssetsRaw         int64  `json:"assets_raw"`
	AssetsYuan        string `json:"assets_yuan"`
	VoucherRaw        int64  `json:"voucher_balance_raw"`
	VoucherYuan       string `json:"voucher_balance_yuan"`
	AccumulatedRaw    int64  `json:"accumulate_raw"`
	AccumulatedYuan   string `json:"accumulate_yuan"`
	RawUnitAssumption string `json:"raw_unit_assumption"`
}

func main() {
	os.Exit((&app{out: os.Stdout, errOut: os.Stderr, getenv: os.Getenv}).run(os.Args[1:]))
}

func (a *app) run(args []string) int {
	if len(args) == 0 {
		a.usage()
		return 2
	}
	command := args[0]
	if command == "help" || command == "-h" || command == "--help" {
		a.usage()
		return 0
	}
	if command == "version" {
		fmt.Fprintln(a.out, version)
		return 0
	}

	token, err := loadToken(a.getenv)
	if err != nil {
		fmt.Fprintln(a.errOut, "error:", err)
		return 2
	}
	endpoint := strings.TrimSpace(a.getenv("AUTODL_ENDPOINT"))
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	client := autodl.NewClient(endpoint, token, defaultTimeout, time.Second, 3)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := a.dispatch(ctx, client, command, args[1:]); err != nil {
		fmt.Fprintln(a.errOut, "error:", err)
		return 1
	}
	return 0
}

func (a *app) dispatch(ctx context.Context, client *autodl.Client, command string, args []string) error {
	switch command {
	case "list":
		return a.list(ctx, client, args)
	case "get":
		return a.get(ctx, client, args)
	case "status":
		return a.status(ctx, client, args)
	case "balance":
		return a.balance(ctx, client, args)
	case "images":
		return a.images(ctx, client, args)
	case "power-on":
		return a.power(ctx, client, args, true)
	case "power-off":
		return a.power(ctx, client, args, false)
	case "wait":
		return a.wait(ctx, client, args)
	case "ssh-command":
		return a.sshCommand(ctx, client, args)
	case "save-image":
		return a.saveImage(ctx, client, args)
	case "release":
		return a.release(ctx, client, args)
	default:
		return fmt.Errorf("unknown command %q; run autodlctl help", command)
	}
}

func (a *app) list(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	jsonOutput := flags.Bool("json", false, "print JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: autodlctl list [--json]")
	}
	items, err := client.ListInstances(ctx)
	if err != nil {
		return err
	}
	if *jsonOutput {
		return writeJSON(a.out, items)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	w := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tSTATUS\tGPU\tCOUNT\tREGION\tCHARGE")
	for _, item := range items {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%s\t%s\n", item.UUID, item.Name, item.Status, item.GPUSpecUUID, item.GPUAmount, item.RegionName, item.ChargeType)
	}
	return w.Flush()
}

func (a *app) get(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("get", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	jsonOutput := flags.Bool("json", false, "print JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	id, err := exactlyOneID(flags.Args(), "get")
	if err != nil {
		return err
	}
	status, err := client.Status(ctx, id)
	if err != nil {
		return err
	}
	snapshot, err := client.Snapshot(ctx, id)
	if err != nil {
		return err
	}
	view := detailView{
		ID: id, Status: status, Region: snapshot.RegionSign, GPU: snapshot.GPUAliasName,
		PaygPriceRaw: snapshot.PaygPrice, OriginPaygPriceRaw: snapshot.OriginPayPrice,
		SSHHost: snapshot.ProxyHost, SSHPort: snapshot.SSHPort,
		Service6006: snapshot.Service6006Domain, Service6008: snapshot.Service6008Domain,
	}
	if *jsonOutput {
		return writeJSON(a.out, view)
	}
	w := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "ID\t%s\nSTATUS\t%s\nREGION\t%s\nGPU\t%s\nPAYG_RAW\t%d\nORIGIN_PAYG_RAW\t%d\nSSH\t%s:%d\nSERVICE_6006\t%s\nSERVICE_6008\t%s\n",
		view.ID, view.Status, view.Region, view.GPU, view.PaygPriceRaw, view.OriginPaygPriceRaw, view.SSHHost, view.SSHPort, view.Service6006, view.Service6008)
	return w.Flush()
}

func (a *app) status(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	jsonOutput := flags.Bool("json", false, "print JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	id, err := exactlyOneID(flags.Args(), "status")
	if err != nil {
		return err
	}
	status, err := client.Status(ctx, id)
	if err != nil {
		return err
	}
	if *jsonOutput {
		return writeJSON(a.out, map[string]string{"id": id, "status": status})
	}
	fmt.Fprintln(a.out, status)
	return nil
}

func (a *app) balance(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("balance", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	jsonOutput := flags.Bool("json", false, "print JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: autodlctl balance [--json]")
	}
	balance, err := client.Balance(ctx)
	if err != nil {
		return err
	}
	view := balanceView{
		AssetsRaw: balance.Assets, AssetsYuan: milliYuan(balance.Assets),
		VoucherRaw: balance.VoucherBalance, VoucherYuan: milliYuan(balance.VoucherBalance),
		AccumulatedRaw: balance.Accumulate, AccumulatedYuan: milliYuan(balance.Accumulate),
		RawUnitAssumption: "official wallet API: raw / 1000 = CNY",
	}
	if *jsonOutput {
		return writeJSON(a.out, view)
	}
	w := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "BALANCE\t¥%s\nVOUCHER\t¥%s\nACCUMULATED\t¥%s\n", view.AssetsYuan, view.VoucherYuan, view.AccumulatedYuan)
	return w.Flush()
}

func (a *app) images(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("images", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	jsonOutput := flags.Bool("json", false, "print JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: autodlctl images [--json]")
	}
	items, err := client.ListPrivateImages(ctx)
	if err != nil {
		return err
	}
	if *jsonOutput {
		return writeJSON(a.out, items)
	}
	w := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "IMAGE_ID\tNAME\tSTATUS\tSIZE_GIB\tCREATED")
	for _, image := range items {
		fmt.Fprintf(w, "%s\t%s\t%s\t%.2f\t%s\n", image.UUID, image.Name, image.Status, float64(image.SizeBytes)/(1<<30), image.CreatedAt)
	}
	return w.Flush()
}

func (a *app) power(ctx context.Context, client *autodl.Client, args []string, on bool) error {
	name := "power-off"
	target := "stopped"
	if on {
		name = "power-on"
		target = "running"
	}
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	yes := flags.Bool("yes", false, "confirm the state-changing operation")
	wait := flags.Bool("wait", false, "wait for the target state")
	timeout := flags.Duration("timeout", 30*time.Minute, "maximum wait time")
	startCommand := flags.String("start-command", "", "power-on bootstrap command; overrides the instance default")
	if err := flags.Parse(args); err != nil {
		return err
	}
	ids := flags.Args()
	if len(ids) == 0 {
		return fmt.Errorf("usage: autodlctl %s --yes [--wait] INSTANCE_ID [INSTANCE_ID...]", name)
	}
	if !*yes {
		return fmt.Errorf("%s changes live instance state; review the IDs and pass --yes", name)
	}
	if !on && *startCommand != "" {
		return errors.New("--start-command is valid only for power-on")
	}
	for _, id := range ids {
		if err := validateInstanceID(id); err != nil {
			return err
		}
		if on {
			if err := client.PowerOn(ctx, id, *startCommand); err != nil {
				return fmt.Errorf("power on %s: %w", id, err)
			}
		} else if err := client.PowerOff(ctx, id); err != nil {
			return fmt.Errorf("power off %s: %w", id, err)
		}
		fmt.Fprintf(a.out, "%s requested for %s\n", name, id)
		if *wait {
			waitCtx, cancel := context.WithTimeout(ctx, *timeout)
			err := waitForState(waitCtx, client, id, target, defaultPoll)
			cancel()
			if err != nil {
				return err
			}
			fmt.Fprintf(a.out, "%s reached %s\n", id, target)
		}
	}
	return nil
}

func (a *app) wait(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("wait", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	target := flags.String("for", "running", "target state")
	timeout := flags.Duration("timeout", 30*time.Minute, "maximum wait time")
	poll := flags.Duration("poll", defaultPoll, "poll interval")
	if err := flags.Parse(args); err != nil {
		return err
	}
	id, err := exactlyOneID(flags.Args(), "wait")
	if err != nil {
		return err
	}
	waitCtx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	if err := waitForState(waitCtx, client, id, *target, *poll); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s reached %s\n", id, *target)
	return nil
}

func (a *app) sshCommand(ctx context.Context, client *autodl.Client, args []string) error {
	id, err := exactlyOneID(args, "ssh-command")
	if err != nil {
		return err
	}
	snapshot, err := client.Snapshot(ctx, id)
	if err != nil {
		return err
	}
	if snapshot.ProxyHost == "" || snapshot.SSHPort == 0 {
		return fmt.Errorf("instance %s does not currently expose an SSH endpoint", id)
	}
	fmt.Fprintf(a.out, "ssh -p %d root@%s\n", snapshot.SSHPort, snapshot.ProxyHost)
	return nil
}

func (a *app) saveImage(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("save-image", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	name := flags.String("name", "", "private image name")
	yes := flags.Bool("yes", false, "confirm image creation and storage charges")
	wait := flags.Bool("wait", false, "wait until image status is finished")
	timeout := flags.Duration("timeout", 2*time.Hour, "maximum image wait time")
	if err := flags.Parse(args); err != nil {
		return err
	}
	id, err := exactlyOneID(flags.Args(), "save-image")
	if err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return errors.New("save-image requires --name")
	}
	if !*yes {
		return errors.New("saving an image creates billable stored data; review the name and pass --yes")
	}
	status, err := client.Status(ctx, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(status, "stopped") {
		return fmt.Errorf("instance %s is %s; AutoDL requires it to be stopped before saving an image", id, status)
	}
	imageID, err := client.SaveImage(ctx, id, strings.TrimSpace(*name))
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "image save requested: %s\n", imageID)
	if !*wait {
		return nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	for {
		images, err := client.ListPrivateImages(waitCtx)
		if err != nil {
			return err
		}
		for _, image := range images {
			if image.UUID == imageID {
				if strings.EqualFold(image.Status, "finished") {
					fmt.Fprintf(a.out, "%s finished (%.2f GiB)\n", imageID, float64(image.SizeBytes)/(1<<30))
					return nil
				}
				if strings.Contains(strings.ToLower(image.Status), "fail") {
					return fmt.Errorf("image %s entered status %s", imageID, image.Status)
				}
			}
		}
		select {
		case <-waitCtx.Done():
			return fmt.Errorf("wait for image %s: %w", imageID, waitCtx.Err())
		case <-time.After(defaultPoll):
		}
	}
}

func (a *app) release(ctx context.Context, client *autodl.Client, args []string) error {
	flags := flag.NewFlagSet("release", flag.ContinueOnError)
	flags.SetOutput(a.errOut)
	confirm := flags.String("confirm", "", "must exactly equal the instance ID")
	if err := flags.Parse(args); err != nil {
		return err
	}
	id, err := exactlyOneID(flags.Args(), "release")
	if err != nil {
		return err
	}
	if *confirm != id {
		return fmt.Errorf("release is irreversible; pass --confirm %s", id)
	}
	status, err := client.Status(ctx, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(status, "stopped") {
		return fmt.Errorf("instance %s is %s; power it off and verify stopped before release", id, status)
	}
	if err := client.Release(ctx, id); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "released %s\n", id)
	return nil
}

func loadToken(getenv func(string) string) (string, error) {
	if token := strings.TrimSpace(getenv("AUTODL_TOKEN")); token != "" {
		return token, nil
	}
	path := strings.TrimSpace(getenv("AUTODL_TOKEN_FILE"))
	if path == "" {
		return "", errors.New("set AUTODL_TOKEN or AUTODL_TOKEN_FILE; the CLI intentionally has no --token flag")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("stat AUTODL_TOKEN_FILE: %w", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("AUTODL_TOKEN_FILE permissions are %04o; require 0600 or stricter", info.Mode().Perm())
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read AUTODL_TOKEN_FILE: %w", err)
	}
	token := strings.TrimSpace(string(payload))
	if token == "" {
		return "", errors.New("AUTODL_TOKEN_FILE is empty")
	}
	return token, nil
}

func exactlyOneID(args []string, command string) (string, error) {
	if len(args) != 1 {
		return "", fmt.Errorf("usage: autodlctl %s [flags] INSTANCE_ID", command)
	}
	if err := validateInstanceID(args[0]); err != nil {
		return "", err
	}
	return args[0], nil
}

func validateInstanceID(id string) error {
	if !strings.HasPrefix(id, "pro-") || len(id) < len("pro-")+6 || strings.ContainsAny(id, " \t\r\n") {
		return fmt.Errorf("invalid AutoDL Pro instance ID %q", id)
	}
	return nil
}

func waitForState(ctx context.Context, client *autodl.Client, id, target string, poll time.Duration) error {
	if poll <= 0 {
		return errors.New("poll interval must be positive")
	}
	for {
		status, err := client.Status(ctx, id)
		if err != nil {
			return err
		}
		if strings.EqualFold(status, target) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for %s to become %s: %w", id, target, ctx.Err())
		case <-time.After(poll):
		}
	}
}

func milliYuan(value int64) string {
	return fmt.Sprintf("%d.%03d", value/1000, abs(value%1000))
}

func abs(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

func writeJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func (a *app) usage() {
	fmt.Fprintln(a.errOut, `autodlctl manages AutoDL Pro instances without printing credentials.

Authentication:
  AUTODL_TOKEN       developer token (preferred for ephemeral shells)
  AUTODL_TOKEN_FILE  path to a 0600 token file
  AUTODL_ENDPOINT    API base URL (default https://api.autodl.com)

Commands:
  list [--json]                                      list instances
  get [--json] INSTANCE_ID                          safe instance details
  status [--json] INSTANCE_ID                       current state
  balance [--json]                                  wallet balance
  images [--json]                                   private images
  power-on --yes [--wait] INSTANCE_ID [...]         start billing GPU instances
  power-off --yes [--wait] INSTANCE_ID [...]        stop GPU instances
  wait --for STATE [--timeout 30m] INSTANCE_ID       wait for a state
  ssh-command INSTANCE_ID                           print a safe SSH command
  save-image --name NAME --yes [--wait] INSTANCE_ID save a stopped system disk
  release --confirm INSTANCE_ID INSTANCE_ID          irreversibly release a stopped instance
  version                                             print CLI version

Paid instance creation remains in Terraform because AutoDL create has no
idempotency key and needs a reviewed price ceiling.`)
}
