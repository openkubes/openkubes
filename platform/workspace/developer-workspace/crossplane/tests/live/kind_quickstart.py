#!/usr/bin/env python3
"""Start, stop, or verify DeveloperWorkspace on a disposable kind cluster."""
import argparse
import ipaddress
import json
import os
from pathlib import Path
import re
import shlex
import subprocess
import sys

import yaml

import reconcile_proof as proof


CLUSTER = 'ok234-workspace'
CONTEXT = f'kind-{CLUSTER}'
NODE = f'{CLUSTER}-control-plane'
KIND_NODE = 'kindest/node:v1.34.11@sha256:44e222ee2132dab25ff87301682f89eb82c7880ea3a1bf543bfe9708fd08d67d'
NODE_BASE = 'node@sha256:36ae19f59c91f3303c7a648f07493fe14c4bd91320ac8d898416327bacf1bbfa'
KIND = os.environ.get('KIND', 'kind')
DOCKER = os.environ.get('DOCKER', 'docker')
VERIFY = ['sh', 'verify.sh']


def command(*args, capture=False):
    print(f'+ {shlex.join(args)}', flush=True)
    return subprocess.run(args, text=True, check=True, capture_output=capture).stdout


def load_image(name, source):
    repository = f'docker.io/library/openkubes-ok234-{name}'
    tag = f'{repository}:local'
    command(DOCKER, 'build', '--build-arg', f'NODE_IMAGE={NODE_BASE}', '-t', tag, str(source))
    command(KIND, 'load', 'docker-image', '--name', CLUSTER, tag)
    ctr = (DOCKER, 'exec', NODE, 'ctr', '--namespace=k8s.io', 'images')
    rows = command(*ctr, 'list', f'name=={tag}', capture=True).splitlines()
    proof.expect(len(rows) == 2, f'expected one containerd image for {tag}')
    ref, _, digest, *_ = rows[1].split()
    proof.expect(ref == tag and re.fullmatch(r'sha256:[0-9a-f]{64}', digest),
                 f'could not read the imported digest for {tag}')
    pinned = f'{repository}@{digest}'
    command(*ctr, 'tag', tag, pinned)
    return pinned


def prepare_profile(output, model, host, port):
    if not host:
        addresses = command(DOCKER, 'exec', NODE, 'getent', 'ahostsv4', 'host.docker.internal',
                            capture=True)
        proof.expect(addresses.strip(), 'host.docker.internal did not resolve; set KIND_WORKSPACE_INFERENCE_IP')
        host = addresses.split()[0]
    address = str(ipaddress.IPv4Address(host))
    profile = yaml.safe_load((proof.CAPABILITY / 'profiles/namespace-profile-local-path.yaml').read_text())
    profile['spec']['capabilities']['capabilityref:inference-shared']['destination'] = {
        'cidr': f'{address}/32', 'port': port,
    }
    opencode = profile['spec']['runtimeProfiles']['opencode']
    opencode['envTemplate'] = {**opencode['envTemplate'], 'model': model}
    path = output / 'profile.yaml'
    path.write_text(yaml.safe_dump(profile))
    os.environ['OK176_PROFILE_FILE'] = str(path)
    return address


def verify_workspace(output, evidence):
    namespace = proof.hands_on_namespace()
    pod = proof.workspace_pod(namespace)

    def runtime(args, timeout=120, check=True):
        print(f'+ workspace {shlex.join(args)}', flush=True)
        return proof.kubectl(['exec', '-n', namespace, pod, '-c', 'runtime', '--', *args],
                             timeout=timeout, check=check)

    xr = proof.get_json(['get', f'developerworkspace/{proof.HANDS_ON[0]}'])
    revision = xr['spec']['source']['revision']
    actual = runtime(['git', 'rev-parse', 'HEAD']).stdout.strip()
    proof.expect(actual == revision, 'workspace HEAD differs from the requested fixture revision')
    proof.expect(not runtime(['git', 'status', '--porcelain']).stdout, 'fixture checkout is not clean')
    proof.expect(runtime(VERIFY, check=False).returncode == 1, 'unedited fixture must fail verification with exit 1')

    pod_spec = proof.get_json(['get', 'pod', pod, '-n', namespace])['spec']
    proof.expect(pod_spec['hostUsers'] is True and pod_spec['serviceAccountName'] == 'workspace',
                 'workspace Pod does not match the local-path identity settings')
    runtime(['test', '!', '-e', '/var/run/secrets/kubernetes.io/serviceaccount/token'])
    identity = f'system:serviceaccount:{namespace}:workspace'
    proof.assert_can_i(identity, 'get', 'secrets', False, namespace=namespace)
    proof.assert_can_i(identity, 'list', 'namespaces', False)
    # The fixture Pod is outside the workspace policies and can reach the same API Service.
    api_request = ['curl', '-ksS', '--connect-timeout', '3', '--max-time', '5',
                   '-o', '/dev/null', '-w', '%{http_code}', proof.KUBE_API]
    control = proof.kubectl(['exec', '-n', proof.PROOF_NS, 'deployment/git-fixture', '--', *api_request])
    proof.expect(control.stdout in ('200', '401', '403'), 'fixture control did not reach the Kubernetes API')
    api = runtime(api_request, check=False)
    proof.expect(proof.spike.denied_egress(api.returncode, api.stderr), 'workspace Kubernetes API egress was not denied')

    agent = runtime(proof.spike.runtime_command('opencode', VERIFY), timeout=600, check=False)
    (output / 'opencode.jsonl').write_text(agent.stdout)
    (output / 'opencode.stderr.log').write_text(agent.stderr)
    proof.expect(agent.returncode == 0, f'OpenCode exited {agent.returncode}; see the run logs')
    evidence['openCode'] = proof.spike.validate_agent_events('opencode', agent.stdout, VERIFY)
    runtime(VERIFY)
    proof.expect(runtime(['git', 'status', '--porcelain']).stdout == ' M README.md\n',
                 'the fixture must have exactly one modified README.md')
    patch = runtime(['git', 'diff', '--binary', 'HEAD', '--', 'README.md']).stdout
    proof.expect(bool(patch), 'Git produced an empty patch')
    (output / 'workspace.patch').write_text(patch)
    evidence.update(checkout=revision, testBefore=1, testAfter=0, patchSha256=proof.sha(patch),
                    hostUsers=True, serviceAccountTokenMounted=False,
                    sampledRbacDenials=['get secrets', 'list namespaces'],
                    apiEgressControlHttpCode=int(control.stdout), apiEgressCurlExit=api.returncode)


def run(output, model, host, port, keep_running):
    existing = command(KIND, 'get', 'clusters', capture=True).splitlines()
    proof.expect(CLUSTER not in existing, f'kind cluster {CLUSTER} already exists; reconnect using its kubeconfig')
    output.mkdir(mode=0o700, parents=True)
    kubeconfig = str(output / 'kubeconfig')
    os.environ.update(KUBECONFIG=kubeconfig, TARGET_CONTEXT=CONTEXT,
                      OK180_STATE_FILE=str(output / 'workspace-state.json'))
    # Use the local images even if the invoking shell has settings for a registry-backed run.
    os.environ.pop('OK175_REGISTRY_USERNAME', None)
    command(KIND, 'create', 'cluster', '--name', CLUSTER, '--image', KIND_NODE,
            '--kubeconfig', kubeconfig, '--wait', '120s')
    uid = proof.get_json(['get', 'namespace', 'kube-system'])['metadata']['uid']
    uid_hash = proof.sha(uid)
    os.environ['OK175_TARGET_UID_SHA256'] = uid_hash
    (output / 'cluster-uid.sha256').write_text(uid_hash + '\n')
    evidence = {'startedAt': proof.now(), 'implementation': proof.implementation(False),
                'target': proof.target(), 'kind': command(KIND, 'version', capture=True).strip(),
                'kindNodeImage': KIND_NODE, 'crossplane': proof.CROSSPLANE_CHART[2],
                'model': model, 'inferencePort': port}
    kindnet = proof.get_json(['get', 'daemonset/kindnet', '-n', 'kube-system'])
    evidence['kindnetImage'] = kindnet['spec']['template']['spec']['containers'][0]['image']
    evidence['inferenceHost'] = prepare_profile(output, model, host, port)
    storage = proof.get_json(['get', 'storageclass', 'standard'])
    storage['metadata'] = {'name': 'local-path'}
    proof.apply([storage])
    runtime = load_image('opencode', proof.LIVE / 'runtime/opencode')
    fixture = load_image('fixture', proof.LIVE / 'fixtures')
    os.environ.update(OK175_RUNTIME_IMAGE=runtime, OK175_FIXTURE_IMAGE=fixture)
    evidence['images'] = {'opencode': runtime, 'fixture': fixture}

    proof.install(None)
    proof.up(None, print_fixture_command=not keep_running)
    if keep_running:
        print(f'Workspace is running. Keep the kubeconfig and ownership ledger in {output}')
        print(shlex.join(['kubectl', '--kubeconfig', kubeconfig, '-n', proof.hands_on_namespace(),
                          'exec', '-it', 'deploy/workspace', '-c', 'runtime', '--', 'opencode']), flush=True)
        return
    verify_workspace(output, evidence)
    proof.down(None)
    proof.expect(not proof.get_json(['get', 'developerworkspaces'])['items'], 'DeveloperWorkspaces remain')
    proof.expect(not proof.get_json(['get', 'objects.kubernetes.crossplane.io'])['items'], 'provider Objects remain')
    proof.expect(not proof.get_json(['get', 'pv'])['items'], 'PersistentVolumes remain')
    delete_cluster(kubeconfig)
    evidence.update(cleanupBeforeClusterDeletion='passed', clusterDeleted=True, finishedAt=proof.now())
    (output / 'result.json').write_text(json.dumps(evidence, indent=2) + '\n')
    print(f'PASS kind workspace lifecycle. Evidence and patch: {output}', flush=True)


def delete_cluster(kubeconfig):
    proof.uninstall(None)
    proof.kubectl(['delete', 'storageclass/local-path', '--ignore-not-found', '--wait=true'])
    proof.expect(proof.is_not_found(proof.kubectl(['get', 'namespace/crossplane-system'], check=False)),
                 'Crossplane Namespace absence was not confirmed')
    command(KIND, 'delete', 'cluster', '--name', CLUSTER, '--kubeconfig', kubeconfig)
    proof.expect(CLUSTER not in command(KIND, 'get', 'clusters', capture=True).splitlines(),
                 'kind cluster remains')


def down(output):
    kubeconfig = output / 'kubeconfig'
    uid_file = output / 'cluster-uid.sha256'
    ledger = output / 'workspace-state.json'
    existing = command(KIND, 'get', 'clusters', capture=True).splitlines()
    if CLUSTER in existing:
        proof.expect(kubeconfig.is_file() and uid_file.is_file(),
                     f'missing cluster state in {output}; use the directory from kind-up')
        saved = yaml.safe_load(kubeconfig.read_text())
        current = yaml.safe_load(command(KIND, 'get', 'kubeconfig', '--name', CLUSTER, capture=True))
        proof.expect(isinstance(saved, dict) and isinstance(current, dict) and
                     saved.get('clusters') and saved['clusters'] == current.get('clusters'),
                     'saved kubeconfig does not match the current kind cluster')
        os.environ.update(KUBECONFIG=str(kubeconfig), TARGET_CONTEXT=CONTEXT,
                          OK175_TARGET_UID_SHA256=uid_file.read_text().strip(),
                          OK180_STATE_FILE=str(ledger))
        proof.target()
        if ledger.exists():
            proof.down(None)
        delete_cluster(str(kubeconfig))
    else:
        proof.expect(not ledger.exists(), f'kind cluster is absent; workspace state remains in {output}')
        if not uid_file.is_file():
            print(f'kind cluster {CLUSTER} is already absent.')
            return
        proof.expect(re.fullmatch(r'[0-9a-f]{64}', uid_file.read_text().strip()),
                     f'invalid cluster UID hash in {uid_file}')

    for path in (kubeconfig, output / 'profile.yaml', uid_file):
        path.unlink(missing_ok=True)
    if not any(output.iterdir()):
        output.rmdir()
    print(f'Workspace and kind cluster {CLUSTER} removed.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group()
    action.add_argument('--keep-running', action='store_true',
                        help='start a workspace and leave the cluster running')
    action.add_argument('--down', action='store_true', help='remove the workspace and its kind cluster')
    args = parser.parse_args()
    label = 'kind-down' if args.down else 'kind-up' if args.keep_running else 'kind quickstart'
    persistent = args.keep_running or args.down
    try:
        os.environ['KIND_EXPERIMENTAL_PROVIDER'] = 'docker'
        default_directory = str(Path.home() / '.local/state/openkubes-kind') if persistent else ''
        directory_var = 'KIND_WORKSPACE_STATE_DIR' if persistent else 'KIND_WORKSPACE_OUT'
        directory = os.environ.get(directory_var) or default_directory
        if args.down:
            down(Path(directory).expanduser().resolve())
            return 0
        default_model = 'ok234-quickstart-qwen:16k' if args.keep_running else ''
        model = os.environ.get('KIND_WORKSPACE_MODEL') or default_model
        host = os.environ.get('KIND_WORKSPACE_INFERENCE_IP', '')
        port = int(os.environ.get('KIND_WORKSPACE_INFERENCE_PORT', '11434'))
        proof.expect(directory and model, 'set KIND_WORKSPACE_OUT and KIND_WORKSPACE_MODEL')
        proof.expect(re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.:/-]*', model), 'invalid model name')
        proof.expect(1 <= port <= 65535, 'inference port must be between 1 and 65535')
        if host:
            ipaddress.IPv4Address(host)
        run(Path(directory).expanduser().resolve(), model, host, port, args.keep_running)
    except (proof.ProofError, proof.spike.ProofError, OSError, ValueError, subprocess.SubprocessError, yaml.YAMLError) as error:
        print(f'FAIL {label}: {error}', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
