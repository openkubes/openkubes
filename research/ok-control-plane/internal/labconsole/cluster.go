// Package labconsole implements the host operator's lab workflows. The
// executor and witness remain the authorities for repair and approval.
package labconsole

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	apps "k8s.io/api/apps/v1"
	core "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/client-go/transport/spdy"
)

const (
	labNamespace     = "kagent-lab"
	execNamespace    = "kagent-execution"
	labContext       = "kind-ok-hitl-hotl-lab"
	observerIdentity = "system:serviceaccount:kagent-lab:lab-ops-observer"
	repairCron       = "lab-repair-check"
)

type cluster struct {
	config *rest.Config
	host   kubernetes.Interface
	reader kubernetes.Interface
	uid    string
}

func readPrivate(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > limit {
		return nil, errors.New("invalid private lab file")
	}
	return os.ReadFile(path)
}

func openCluster(dir string) (*cluster, error) {
	var owner struct {
		Server string `json:"server"`
		UID    string `json:"cluster_uid"`
	}
	data, err := readPrivate(filepath.Join(dir, "owner.json"), 4096)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &owner); err != nil || owner.UID == "" {
		return nil, errors.New("invalid lab ownership record")
	}
	data, err = readPrivate(filepath.Join(dir, "kubeconfig"), 1<<20)
	if err != nil {
		return nil, err
	}
	raw, err := clientcmd.Load(data)
	if err != nil {
		return nil, err
	}
	selected := raw.Contexts[labContext]
	if raw.CurrentContext != labContext || selected == nil {
		return nil, errors.New("unexpected lab context")
	}
	endpoint := raw.Clusters[selected.Cluster]
	auth := raw.AuthInfos[selected.AuthInfo]
	if auth == nil || auth.Exec != nil || auth.AuthProvider != nil || auth.TokenFile != "" ||
		auth.ClientCertificate != "" || auth.ClientKey != "" || auth.Impersonate != "" ||
		endpoint == nil || endpoint.Server != owner.Server || endpoint.InsecureSkipTLSVerify ||
		endpoint.CertificateAuthority != "" || len(endpoint.CertificateAuthorityData) == 0 || endpoint.ProxyURL != "" {
		return nil, errors.New("unexpected lab credentials or endpoint")
	}
	u, err := url.Parse(endpoint.Server)
	if err != nil || u.Scheme != "https" || u.Hostname() != "127.0.0.1" || u.Port() == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("lab Kubernetes endpoint must be HTTPS loopback")
	}
	config, err := clientcmd.NewNonInteractiveClientConfig(*raw, labContext, &clientcmd.ConfigOverrides{}, nil).ClientConfig()
	if err != nil {
		return nil, err
	}
	config.Proxy = func(*http.Request) (*url.URL, error) { return nil, nil }
	host, err := kubeClient(config)
	if err != nil {
		return nil, err
	}
	readConfig := rest.CopyConfig(config)
	readConfig.Impersonate = rest.ImpersonationConfig{UserName: observerIdentity}
	reader, err := kubeClient(readConfig)
	if err != nil {
		return nil, err
	}
	return &cluster{config: config, host: host, reader: reader, uid: owner.UID}, nil
}

func kubeClient(cfg *rest.Config) (kubernetes.Interface, error) {
	transport, err := rest.TransportFor(cfg)
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfigAndClient(cfg, &http.Client{Transport: transport, CheckRedirect: rejectRedirect})
}

func (c *cluster) owned(ctx context.Context) error {
	ns, err := c.host.CoreV1().Namespaces().Get(ctx, "kube-system", metav1.GetOptions{})
	if err != nil {
		return err
	}
	if ns.Name != "kube-system" || string(ns.UID) != c.uid {
		return errors.New("lab ownership check failed")
	}
	return nil
}

type destination struct {
	namespace string
	name      string
	port      int
	service   bool
}

var (
	nativeUI      = destination{"kagent", "kagent-ui", 8080, true}
	controller    = destination{"kagent", "kagent-controller", 8083, true}
	hitlAdmin     = destination{execNamespace, "lab-executor", 9090, false}
	hitlWitness   = destination{execNamespace, "lab-verifier", 9090, false}
	hitlDiagnosis = destination{execNamespace, "lab-executor", 8080, false}
	hotlAdmin     = destination{execNamespace, "lab-repair-executor", 9090, false}
	hotlWitness   = destination{execNamespace, "lab-repair-verifier", 9090, false}
)

var (
	errNoReadyPod       = errors.New("lab endpoint has no ready owned pod")
	errTunnelNotReady   = errors.New("lab tunnel could not be established")
	errEndpointStarting = errors.New("lab endpoint health check is not ready")
)

func (c *cluster) endpointPod(ctx context.Context, target destination) (string, error) {
	var selector labels.Selector
	var deployment *apps.Deployment
	if target.service {
		svc, err := c.host.CoreV1().Services(target.namespace).Get(ctx, target.name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		selector = labels.SelectorFromSet(svc.Spec.Selector)
	} else {
		d, err := c.host.AppsV1().Deployments(target.namespace).Get(ctx, target.name, metav1.GetOptions{})
		if err != nil {
			return "", err
		}
		selector, err = metav1.LabelSelectorAsSelector(d.Spec.Selector)
		if err != nil {
			return "", err
		}
		deployment = d
	}
	if selector.Empty() {
		return "", errors.New("lab endpoint has no pod selector")
	}
	pods, err := c.host.CoreV1().Pods(target.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return "", err
	}
	for _, p := range pods.Items {
		if p.Namespace != target.namespace || p.DeletionTimestamp != nil || p.Status.Phase != core.PodRunning ||
			!selector.Matches(labels.Set(p.Labels)) || !podReady(p) {
			continue
		}
		if deployment != nil {
			ref := metav1.GetControllerOf(&p)
			if ref == nil || ref.Kind != "ReplicaSet" || p.Spec.ServiceAccountName != target.name {
				continue
			}
			rs, err := c.host.AppsV1().ReplicaSets(target.namespace).Get(ctx, ref.Name, metav1.GetOptions{})
			if err != nil {
				return "", err
			}
			owner := metav1.GetControllerOf(rs)
			if ref.UID != rs.UID || owner == nil || owner.Kind != "Deployment" || owner.UID != deployment.UID {
				continue
			}
		}
		return p.Name, nil
	}
	return "", errNoReadyPod
}

type tunnelTransport struct {
	ctx context.Context
	http.RoundTripper
}

func (t tunnelTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return t.RoundTripper.RoundTrip(r.WithContext(t.ctx))
}

// forward opens an ephemeral local tunnel to a fixed pod endpoint. No
// operator credential is sent before checking the cluster namespace UID.
func (c *cluster) forward(ctx context.Context, target destination) (string, func(), error) {
	return c.forwardWithSetup(ctx, ctx, target)
}

func (c *cluster) forwardWithSetup(ctx, setup context.Context, target destination) (string, func(), error) {
	check, cancelCheck := context.WithTimeout(setup, 8*time.Second)
	defer cancelCheck()
	if err := c.owned(check); err != nil {
		return "", nil, err
	}
	name, err := c.endpointPod(check, target)
	if err != nil {
		return "", nil, err
	}
	endpoint := c.host.CoreV1().RESTClient().Post().Namespace(target.namespace).Resource("pods").Name(name).SubResource("portforward").URL()
	transport, upgrader, err := spdy.RoundTripperFor(c.config)
	if err != nil {
		return "", nil, err
	}
	lifetime, cancel := context.WithCancel(ctx)
	dialer := spdy.NewDialer(upgrader, &http.Client{Transport: tunnelTransport{lifetime, transport}, CheckRedirect: rejectRedirect}, http.MethodPost, endpoint)
	stop, ready := make(chan struct{}), make(chan struct{})
	closeTunnel := func() {
		close(stop)
		cancel()
	}
	pf, err := portforward.NewOnAddresses(dialer, []string{"127.0.0.1"}, []string{":" + strconv.Itoa(target.port)}, stop, ready, io.Discard, io.Discard)
	if err != nil {
		closeTunnel()
		return "", nil, err
	}
	errs := make(chan error, 1)
	go func() { errs <- pf.ForwardPorts() }()
	select {
	case <-ready:
	case err := <-errs:
		closeTunnel()
		return "", nil, fmt.Errorf("%w: %w", errTunnelNotReady, err)
	case <-check.Done():
		closeTunnel()
		return "", nil, check.Err()
	}
	ports, err := pf.GetPorts()
	if err != nil || len(ports) != 1 {
		closeTunnel()
		return "", nil, errors.New("lab tunnel has no local port")
	}
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(int(ports[0].Local))), closeTunnel, nil
}

func probeEndpoint(ctx context.Context, base string) error {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(probe, http.MethodGet, base+"/health", nil)
	if err != nil {
		return err
	}
	transport := &http.Transport{DisableKeepAlives: true}
	response, err := (&http.Client{Transport: transport, CheckRedirect: rejectRedirect}).Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", errEndpointStarting, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", errEndpointStarting, response.StatusCode)
	}
	return nil
}

// waitForNativeUI only retries startup reads and health probes. A successful
// UI tunnel belongs to lifetime and survives the startup deadline.
func waitForNativeUI(lifetime, startup context.Context, interval time.Duration,
	open func(context.Context, context.Context, destination) (string, func(), error),
) (string, func(), error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := startup.Err(); err != nil {
			return "", nil, err
		}
		var last error
		for _, target := range []destination{controller, nativeUI} {
			base, closeTunnel, err := open(lifetime, startup, target)
			if err == nil {
				err = probeEndpoint(startup, base)
				if err == nil && target == nativeUI {
					return base, closeTunnel, nil
				}
				closeTunnel()
			}
			if err != nil {
				last = fmt.Errorf("%s: %w", target.name, err)
				break
			}
		}
		var connection *net.OpError
		if !errors.Is(last, errNoReadyPod) && !errors.Is(last, errEndpointStarting) &&
			!errors.Is(last, errTunnelNotReady) && !errors.Is(last, context.DeadlineExceeded) &&
			!errors.As(last, &connection) && !apierrors.IsNotFound(last) && !apierrors.IsServiceUnavailable(last) {
			return "", nil, last
		}
		select {
		case <-startup.Done():
			return "", nil, fmt.Errorf("waiting for the lab console endpoints: %w (last check: %v)", startup.Err(), last)
		case <-ticker.C:
		}
	}
}

func rejectRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

func (c *cluster) injectFault(ctx context.Context, name string) error {
	if err := c.owned(ctx); err != nil {
		return err
	}
	endpoint := c.host.CoreV1().RESTClient().Post().Namespace(labNamespace).Resource("pods").Name(name).SubResource("exec").
		VersionedParams(&core.PodExecOptions{Container: "worker", Command: []string{"touch", "/lab/fault"}, Stdout: true, Stderr: true}, scheme.ParameterCodec).URL()
	transport, upgrader, err := spdy.RoundTripperFor(c.config)
	if err != nil {
		return err
	}
	executor, err := remotecommand.NewSPDYExecutorRejectRedirects(transport, upgrader, http.MethodPost, endpoint)
	if err != nil {
		return err
	}
	return executor.StreamWithContext(ctx, remotecommand.StreamOptions{Stdout: io.Discard, Stderr: io.Discard})
}
