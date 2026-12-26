package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/admission"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/portal"
	"github.com/asabla/paradise/internal/project"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func main() {
	issuer := flag.String("issuer", "", "trusted Keycloak realm issuer")
	audience := flag.String("audience", "", "required access-token audience")
	listen := flag.String("listen", "127.0.0.1:3100", "HTTP listen address")
	enablePortal := flag.Bool("portal", false, "serve the project portal with the project API")
	policyFile := flag.String("project-policy", "", "administrator-controlled project assignments file")
	kubeconfig := flag.String("kubeconfig", "", "explicit kubeconfig for project reads (default: in-cluster credentials)")
	deploymentProject := flag.String("deployment-project", "", "enable signed source Agent writes for this named project")
	rollbackDB := flag.String("rollback-database-file", "", "dedicated project rollback connection file")
	promotionDB := flag.String("promotion-database-file", "", "dedicated project promotion connection file")
	gateReviews := flag.Bool("portal-gate-reviews", false, "advertise site-configured gate review gateway")
	trustPolicy := flag.String("deployment-trust-policy", "", "repository and signer policy for this project")
	trustDirectory := flag.String("deployment-trust-dir", "", "Notation public trust directory for this project")
	enableRetirement := flag.Bool("enable-retirement", false, "enable audited, project-scoped Agent retirement")
	workspaces := flag.Bool("enable-workspaces", false, "enable audited project workspace requests")
	auditDSN := flag.String("audit-dsn-file", "", "operator-controlled lifecycle audit database configuration")
	cert := flag.String("tls-cert-file", "", "PEM server certificate and chain")
	key := flag.String("tls-key-file", "", "PEM server key")
	portalOrigin := flag.String("portal-origin", "", "public origin for browser deployment reviews")
	reviewKey := flag.String("portal-review-key-file", "", "shared 32-byte review signing key")
	runProject := flag.String("portal-run-project", "", "project whose run explorer is enabled")
	runDB := flag.String("portal-run-reader", "", "private run explorer database login file")
	checkpointProject := flag.String("portal-checkpoint-project", "", "project with runtime checkpoint history")
	checkpointDB := flag.String("portal-checkpoint-reader", "", "private runtime checkpoint history database login file")
	workbenchMap := flag.String("portal-workbench-map", "", "site-configured same-origin runtime gateway Agent map")
	flag.Parse()
	if (*checkpointProject != "" || *checkpointDB != "") && (!*enablePortal || *checkpointProject == "" || *checkpointDB == "") {
		log.Fatal("checkpoint history requires --portal, a project and a reader")
	}
	if *workbenchMap != "" && !*enablePortal {
		log.Fatal("workbench map requires --portal")
	}
	if (*runProject != "" || *runDB != "") && (!*enablePortal || *runProject == "" || *runDB == "") {
		log.Fatal("run explorer requires --portal, a project and a reader")
	}
	if (*portalOrigin != "" || *reviewKey != "") && (!*enablePortal || *deploymentProject == "" || *portalOrigin == "" || *reviewKey == "") {
		log.Fatal("portal publishing requires --portal, deployment configuration, a public origin and review key")
	}
	if *promotionDB != "" && (!*enablePortal || *deploymentProject == "" || *portalOrigin == "" || *reviewKey == "") {
		log.Fatal("promotion requires portal deployment and browser origin configuration")
	}
	if *gateReviews && *promotionDB == "" {
		log.Fatal("gate reviews require promotion configuration")
	}
	if *rollbackDB != "" && *deploymentProject == "" {
		log.Fatal("rollback requires the signed deployment project and trust configuration")
	}
	if (*cert == "") != (*key == "") {
		log.Fatal("configure both API TLS files")
	}
	var store *audit.Store
	if (*deploymentProject != "" || *trustPolicy != "" || *trustDirectory != "") && (*deploymentProject == "" || *trustPolicy == "" || *trustDirectory == "") {
		log.Fatal("deployments require a project, repository policy and public trust directory")
	}
	if *enableRetirement || *workspaces || *deploymentProject != "" {
		if *policyFile == "" || *auditDSN == "" {
			log.Fatal("mutations require --project-policy and --audit-dsn-file")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var err error
		store, err = audit.Open(ctx, *auditDSN)
		cancel()
		if err != nil {
			log.Fatal(err)
		}
		defer store.Close()
		go store.Maintain(context.Background(), func(err error) { log.Print(err) })
	}
	verifier, err := identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.Handle("/v1/identity", verifier.Handler())
	if *enablePortal && *policyFile == "" {
		log.Fatal("--portal requires --project-policy")
	}
	if *policyFile != "" {
		handler, reads, err := projectHandler(*issuer, *policyFile, *kubeconfig, store, *enableRetirement, *workspaces, *deploymentProject, *rollbackDB, *promotionDB, *portalOrigin, admission.Trust{PolicyFile: *trustPolicy, TrustDirectory: *trustDirectory})
		if err != nil {
			log.Fatal(err)
		}
		mux.Handle("/v1/projects/", verifier.Authenticated(handler))
		if *enablePortal {
			var publish *portal.Publish
			if *portalOrigin != "" {
				publish, err = portal.OpenPublish(*deploymentProject, *portalOrigin, *reviewKey, handler)
				if err != nil {
					log.Fatal(err)
				}
			}
			if *runProject != "" {
				if _, err := reads.Policy.ProvisioningNamespace(*runProject); err != nil {
					log.Fatal(err)
				}
				view := portal.RunExplorer{Project: *runProject, Database: *runDB, Policy: reads.Policy, Workspaces: *workspaces}
				explorer := verifier.Authenticated(view)
				view.EvaluationOnly = true
				mux.Handle("GET /v1/projects/{project}/runs/{run}/evaluation", verifier.Authenticated(view))
				mux.Handle("GET /projects/{project}/runs", explorer)
				mux.Handle("GET /projects/{project}/runs/{run}", explorer)
			}
			var benches *portal.Workbenches
			if *workbenchMap != "" {
				benches, err = portal.OpenWorkbenches(*workbenchMap)
				if err != nil {
					log.Fatal(err)
				}
			}
			promotionProject := ""
			if *promotionDB != "" {
				promotionProject = *deploymentProject
			}
			history := project.CheckpointHistory{Project: *checkpointProject, Database: *checkpointDB, Policy: reads.Policy}
			if history.Project != "" {
				if _, err := reads.Policy.ProvisioningNamespace(history.Project); err != nil {
					log.Fatal(err)
				}
			}
			mux.Handle("/", portal.WithProjects(reads, verifier, publish, *runProject, *runDB, *workspaces, benches, promotionProject, *gateReviews, history))
		}
	}
	server := http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	if *cert != "" {
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		log.Fatal(server.ListenAndServeTLS(*cert, *key))
	}
	log.Fatal(server.ListenAndServe())
}

func projectHandler(issuer, path, kubeconfig string, store *audit.Store, retire, workspaces bool, deployments, rollbackDB, promotionDB, portalOrigin string, trust admission.Trust) (http.Handler, project.Agents, error) {
	policy, err := project.OpenPolicy(path, issuer)
	if err != nil {
		return nil, project.Agents{}, fmt.Errorf("load project policy: %w", err)
	}
	var config *rest.Config
	if kubeconfig == "" {
		config, err = rest.InClusterConfig()
	} else {
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	if err != nil {
		return nil, project.Agents{}, err
	}
	scheme := runtime.NewScheme()
	if err := agents.AddToScheme(scheme); err != nil {
		return nil, project.Agents{}, err
	}
	if err := appsv1.AddToScheme(scheme); err != nil {
		return nil, project.Agents{}, err
	}
	reader, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, project.Agents{}, err
	}
	service := project.Agents{Policy: policy, Reader: reader}
	reads := service.Handler()
	if store == nil {
		return reads, service, nil
	}
	mux := http.NewServeMux()
	if deployments != "" {
		if _, err := policy.ProvisioningNamespace(deployments); err != nil {
			return nil, project.Agents{}, err
		}
		(project.Deployments{Project: deployments, Policy: policy, Client: reader, Audit: store, Trust: trust}).Register(mux)
	}
	if rollbackDB != "" {
		service := project.Rollbacks{Project: deployments, Database: rollbackDB, Policy: policy, Reader: reader, Audit: store, Trust: trust}
		service.Register(mux)
	}
	if promotionDB != "" {
		service := project.Rollbacks{Project: deployments, Database: promotionDB, Policy: policy, Reader: reader, Audit: store, Trust: trust, Promotion: true, Origin: portalOrigin}
		service.Register(mux)
	}
	if retire {
		(project.Retirements{Policy: policy, Client: reader, Audit: store}).Register(mux)
	}
	if workspaces {
		(project.Workspaces{Policy: policy, Client: reader, Audit: store}).Register(mux)
	}
	mux.Handle("/", reads)
	return mux, service, nil
}
