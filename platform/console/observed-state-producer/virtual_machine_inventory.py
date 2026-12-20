"""Namespaced read-only projection of KubeVirt virtual machines."""

from ipaddress import ip_address
import json
import re
from time import monotonic
from urllib.error import HTTPError

from workload_inventory import DNS_LABEL, bounded_items, dns_name, identity, object_data

SCHEMA = "openkubes.virtual-machine-inventory/v1"
HEADER = "X-OpenKubes-Virtual-Machine-Inventory"
MAX_ROWS = 100
MAX_NAMESPACES = 16
# CAPK (cluster-api-provider-kubevirt) sets no owner reference on the VirtualMachine it creates. It names the VM
# after its KubevirtMachine and records that KubevirtMachine in these labels; the relationship is verified only when
# the labelled KubevirtMachine exists in the VM's namespace.
CAPK_MACHINE_NAME = "capk.cluster.x-k8s.io/kubevirt-machine-name"
CAPK_MACHINE_NAMESPACE = "capk.cluster.x-k8s.io/kubevirt-machine-namespace"
PVC_NAME = re.compile(r"[a-z0-9](?:[-a-z0-9]*[a-z0-9])?(?:\.[a-z0-9](?:[-a-z0-9]*[a-z0-9])?)*")
QUANTITY = re.compile(r"[0-9]{1,14}(?:\.[0-9]{1,8})?(?:[eE][+-]?[0-9]{1,3}|[EPTGMK]i|[eEPTGMkmun])?")
CONDITION = re.compile(r"[A-Za-z][A-Za-z0-9]{0,62}")
PHASES = {"Running", "Stopped", "Starting", "Stopping", "Provisioning", "Migrating", "Paused"}
FAILURES = {"ErrorUnschedulable", "ErrImagePull", "ImagePullBackOff", "DataVolumeError", "PvcNotFound", "CrashLoopBackOff"}
IMAGES = {"Ubuntu2404AMD64": "Ubuntu 24.04 LTS", "Ubuntu2404ARM64": "Ubuntu 24.04 LTS"}


def configured_namespaces(raw, source_mode):
    if raw is None:
        return ()
    if len(raw) > 2048 or source_mode != "hosting-cluster":
        raise ValueError("VM inventory requires a bounded hosting-cluster scope.")
    names = json.loads(raw)
    if (not isinstance(names, list) or not 1 <= len(names) <= MAX_NAMESPACES
            or any(not isinstance(name, str) or not DNS_LABEL.fullmatch(name) for name in names)
            or len(set(names)) != len(names)):
        raise ValueError(f"VM inventory requires one to {MAX_NAMESPACES} unique namespace names.")
    return tuple(names)


class KubeVirtNotInstalled(Exception):
    """The cluster serves no kubevirt.io VirtualMachine API: there is no inventory to report."""


def pvc_name(value):
    """PVC metadata names follow Kubernetes' DNS subdomain check, with a total length limit."""
    return isinstance(value, str) and len(value) <= 253 and PVC_NAME.fullmatch(value) is not None


def resources(client, path, namespace, deadline, *, optional=False, truncate=False, name_validator=dns_name):
    """Index one namespaced collection. With truncate, a further page is reported instead of failing."""
    remaining = deadline - monotonic()
    if remaining <= 0:
        raise TimeoutError("VM inventory deadline exceeded.")
    try:
        payload = client.get_inventory_collection(path, MAX_ROWS, timeout=remaining)
    except HTTPError as error:
        if optional and error.code == 404:
            return ({}, False) if truncate else {}
        raise
    more = truncate and isinstance(payload.get("metadata"), dict) and bool(payload["metadata"].get("continue"))
    if more:
        payload = {**payload, "metadata": {**payload["metadata"], "continue": None}}
    by_name = {}
    for item in bounded_items(payload, MAX_ROWS):
        info = identity(item, namespace, name_validator=name_validator)
        if not info or info["name"] in by_name:
            raise ValueError("VM inventory resource has an invalid or duplicate identity.")
        by_name[info["name"]] = item
    return (by_name, more) if truncate else by_name


def controller_ref(resource, api_version, kind):
    refs = object_data(resource.get("metadata")).get("ownerReferences")
    owners = [ref for ref in list_data(refs) if object_data(ref).get("controller") is True]
    if len(owners) != 1 or owners[0].get("kind") != kind or owners[0].get("apiVersion") != api_version:
        return None
    return owners[0]


def list_data(value):
    return value if isinstance(value, list) else []


def owns(ref, resource):
    metadata = object_data(resource.get("metadata"))
    return bool(ref and ref.get("name") == metadata.get("name") and ref.get("uid") == metadata.get("uid"))


def quantity(value):
    return value if isinstance(value, str) and QUANTITY.fullmatch(value) else None


def conditions(resource):
    status = object_data(resource.get("status"))
    by_type = {}
    for candidate in list_data(status.get("conditions")):
        condition = object_data(candidate)
        kind, state = condition.get("type"), condition.get("status")
        if isinstance(kind, str) and CONDITION.fullmatch(kind) and state in ("True", "False", "Unknown"):
            generation = object_data(resource.get("metadata")).get("generation")
            if "observedGeneration" in condition and condition["observedGeneration"] != generation:
                state = "Unknown"
            by_type[kind] = {"type": kind, "status": state}
    return sorted(by_type.values(), key=lambda item: item["type"])[:16]


def guest_ips(instance):
    addresses = set()
    for entry in list_data(object_data(instance.get("status")).get("interfaces")):
        interface = object_data(entry)
        for value in [interface.get("ipAddress"), *list_data(interface.get("ipAddresses"))]:
            if isinstance(value, str) and len(value) <= 45 and "%" not in value:
                try:
                    addresses.add(str(ip_address(value)))
                except ValueError:
                    pass
    return sorted(addresses)[:16]


def volumes(spec, claims):
    disks = {}
    for entry in list_data(spec.get("volumes")):
        volume = object_data(entry)
        name = object_data(volume.get("persistentVolumeClaim")).get("claimName")
        if name is None:
            name = object_data(volume.get("dataVolume")).get("name")
        # The v1 presentation consumer still requires DNS labels of at most 63 characters.
        # Omit an incompatible disk detail so the virtual machine remains visible.
        if dns_name(name):
            pvc = claims.get(name, {})
            storage = object_data(pvc.get("spec"))
            capacity = object_data(object_data(pvc.get("status")).get("capacity")).get("storage")
            request = object_data(object_data(storage.get("resources")).get("requests")).get("storage")
            storage_class = storage.get("storageClassName")
            disks[name] = {
                "claim": name,
                "size": quantity(capacity) or quantity(request),
                "storageClass": storage_class if dns_name(storage_class) else None,
            }
    return sorted(disks.values(), key=lambda disk: disk["claim"])[:16]


def capk_ownership(native, machines, namespace, name):
    """CAPK when the VM's CAPK labels name an existing KubevirtMachine of the same name in its namespace,
    Unverified when the labels point elsewhere or to no KubevirtMachine, None without CAPK labels."""
    labels = object_data(object_data(native.get("metadata")).get("labels"))
    if CAPK_MACHINE_NAME not in labels and CAPK_MACHINE_NAMESPACE not in labels:
        return None
    machine = machines.get(name)
    provider_id = object_data(machine.get("spec")).get("providerID") if machine else None
    verified = (labels.get(CAPK_MACHINE_NAME) == name and labels.get(CAPK_MACHINE_NAMESPACE) == namespace and machine is not None
                and provider_id in (None, f"kubevirt://{name}"))
    return "CAPK" if verified else "Unverified"


def vm_row(native, instance, managed, claims, namespace, name, machines=None):
    metadata = object_data(native.get("metadata"))
    parent_ref = controller_ref(native, "vm.openkubes.io/v1alpha1", "OpenKubesVM")
    managed_status = object_data(managed.get("status"))
    managed_spec = object_data(managed.get("spec"))
    under_management = owns(parent_ref, managed) and managed_status.get("virtualMachineUID") == metadata.get("uid")
    capk = None if parent_ref else capk_ownership(native, machines or {}, namespace, name)
    ownership = "OpenKubes" if under_management else "Unverified" if parent_ref else capk or "KubeVirt"
    native_status = object_data(native.get("status"))
    printable = native_status.get("printableStatus")
    power = printable if printable in PHASES else "Warning" if printable in FAILURES else "Unknown"
    if not owns(controller_ref(instance, "kubevirt.io/v1", "VirtualMachine"), native):
        instance = {}
    template = object_data(object_data(native.get("spec")).get("template"))
    template_spec = object_data(template.get("spec"))
    domain = object_data(template_spec.get("domain"))
    cpu = object_data(domain.get("cpu"))
    topology = [cpu.get(field, 1) for field in ("cores", "sockets", "threads")]
    cores, sockets, threads = topology
    vcpu = cores * sockets * threads if cpu and all(type(value) is int and 1 <= value <= 4096 for value in topology) else None
    if vcpu and vcpu > 4096:
        vcpu = None
    requests = object_data(object_data(domain.get("resources")).get("requests"))
    memory = quantity(object_data(domain.get("memory")).get("guest")) or quantity(requests.get("memory"))
    os_name = IMAGES.get(managed_spec.get("image")) if under_management else None
    if not os_name:
        identifier = object_data(object_data(instance.get("status")).get("guestOSInfo")).get("id")
        os_name = identifier if isinstance(identifier, str) and DNS_LABEL.fullmatch(identifier) else None
    return {
        "name": name, "namespace": namespace, "management": ownership, "status": power,
        "conditions": conditions(managed if under_management else native),
        "vcpu": vcpu, "memory": memory, "operatingSystem": os_name,
        "storage": volumes(template_spec, claims), "ipAddresses": guest_ips(instance),
    }


def observe_virtual_machines(client, namespaces):
    """Return (rows, truncated). At most MAX_ROWS rows, ordered by namespace and name; truncated
    reports that more VirtualMachines exist than the bounded inventory shows."""
    # Up to six bounded lists per namespace that holds VMs; namespaces without VMs cost one list.
    deadline = monotonic() + 3.0
    rows = []
    truncated = False
    for namespace in namespaces:
        namespaced_virt = f"/apis/kubevirt.io/v1/namespaces/{namespace}"
        try:
            natives, more = resources(client, f"{namespaced_virt}/virtualmachines", namespace, deadline, truncate=True)
        except HTTPError as error:
            # A namespaced list of an unknown resource type is 404; RBAC denials are 403 and stay failures.
            if error.code == 404:
                raise KubeVirtNotInstalled() from error
            raise
        truncated = truncated or more
        if not natives:
            continue
        instances = resources(client, f"{namespaced_virt}/virtualmachineinstances", namespace, deadline)
        parents = resources(client, f"/apis/vm.openkubes.io/v1alpha1/namespaces/{namespace}/openkubesvms", namespace, deadline, optional=True)
        claims = resources(client, f"/api/v1/namespaces/{namespace}/persistentvolumeclaims", namespace, deadline,
                           name_validator=pvc_name)
        machines = resources(client, f"/apis/infrastructure.cluster.x-k8s.io/v1alpha1/namespaces/{namespace}/kubevirtmachines",
                             namespace, deadline, optional=True)
        for name, native in sorted(natives.items()):
            if len(rows) >= MAX_ROWS:
                truncated = True
                break
            owner = controller_ref(native, "vm.openkubes.io/v1alpha1", "OpenKubesVM")
            parent = parents.get(owner.get("name"), {}) if owner and dns_name(owner.get("name")) else {}
            rows.append(vm_row(native, instances.get(name, {}), parent, claims, namespace, name, machines))
    return rows, truncated
