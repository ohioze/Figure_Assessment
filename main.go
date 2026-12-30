// Command redeploy performs a graceful rollout restart of every workload that
// owns a pod whose name contains a given word ("database" by default).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	kubeconfig := flag.String("kubeconfig", "", "path to a kubeconfig file (default: KUBECONFIG, then ~/.kube/config)")
	namespace := flag.String("namespace", "", "limit the restart to one namespace (default: all namespaces)")
	match := flag.String("match", "database", "restart workloads that own a pod whose name contains this text")
	dryRun := flag.Bool("dry-run", false, "list what would be restarted without changing anything")
	flag.Parse()

	if *match == "" {
		fail(fmt.Errorf("-match must not be empty"))
	}

	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = *kubeconfig
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		fail(fmt.Errorf("loading kubeconfig: %w", err))
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		fail(fmt.Errorf("creating Kubernetes client: %w", err))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	restarted, err := RestartMatching(ctx, client, *namespace, *match, *dryRun)
	verb := "restarted"
	if *dryRun {
		verb = "would restart"
	}
	for _, w := range restarted {
		fmt.Printf("%s %s\n", verb, w)
	}
	if err != nil {
		fail(err)
	}
	if len(restarted) == 0 {
		fmt.Printf("no workload owns a pod with %q in its name\n", *match)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
