// Command admission-plan checks homogeneous cluster budgets offline. It
// deliberately neither loads application secrets nor writes deployment config.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/Wei-Shaw/sub2api/internal/admissionplan"
)

func main() {
	var i admissionplan.Input
	flag.IntVar(&i.Total, "total", 400000, "combined in-flight target")
	flag.IntVar(&i.Hot, "hot", 60000, "single hot user target included in total")
	flag.IntVar(&i.Replicas, "replicas", 0, "steady replica count")
	flag.IntVar(&i.Unavailable, "loss", 1, "replicas unavailable under failure")
	flag.IntVar(&i.Surge, "surge", 1, "additional grants during rollout")
	flag.IntVar(&i.Instance, "instance", 0, "validated total slots per instance")
	flag.IntVar(&i.OrdinaryUser, "ordinary-user", 0, "ordinary per-user ceiling and burst classification threshold")
	flag.IntVar(&i.Site, "site", 0, "site regular grant budget")
	flag.IntVar(&i.WriterBudget, "writer-budget", 0, "usable writer connections after reserves and other clients")
	flag.IntVar(&i.WriterPerReplica, "writer-per-replica", 0, "writer connections including advisory and background pools")
	flag.IntVar(&i.BodyMiB, "body-mib", 0, "request body memory budget per instance in MiB")
	flag.IntVar(&i.DispatchMax, "dispatch-max", 0, "optional dispatch_max_outstanding")
	flag.IntVar(&i.Burst, "burst", 0, "fixed burst slots per replica; set both burst flags to 0 for automatic allocation")
	flag.IntVar(&i.BurstUser, "burst-user", 0, "fixed per-user limit within the burst lane")
	flag.IntVar(&i.HotQuota, "hot-quota", 0, "global hot user entitlement (0 = unverified)")
	flag.IntVar(&i.HeadroomPct, "headroom-pct", 0, "percent of each per-replica lane and hot limit kept free (0..90)")
	flag.IntVar(&i.TestedPerReplica, "tested-per-replica", 0, "per-replica load-test ceiling for this traffic mix (0 = unverified)")
	flag.IntVar(&i.DispatchWaitMS, "dispatch-wait-ms", 0, "front queue wait in ms (0 = default)")
	flag.IntVar(&i.QueueBudgetMS, "queue-budget-ms", 0, "shared queue budget in ms (0 = default)")
	flag.Parse()
	p, err := i.Plan()
	if flag.NArg() != 0 {
		err = errors.New("unexpected positional arguments")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if outErr := enc.Encode(p); outErr != nil {
		err = errors.Join(err, outErr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
