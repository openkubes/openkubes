import json
import tempfile
import unittest
from unittest.mock import Mock
from urllib.error import HTTPError

import app
from app import ObservedStateProducer, ProducerConfig, fit_vm_inventory, serialized_size
from test_ownership import tenant_map
from test_workload_inventory import NOW, hosting_observation
from virtual_machine_inventory import MAX_ROWS, configured_namespaces, observe_virtual_machines

NS = "vm-lab"


def for_resource(name, uid, owner=None, **fields):
    metadata = {"name": name, "namespace": NS, "uid": uid, "resourceVersion": "1", "generation": 2}
    if owner:
        kind, api_version, owner_name, owner_uid = owner
        metadata["ownerReferences"] = [
            {"controller": True, "kind": kind, "apiVersion": api_version, "name": owner_name, "uid": owner_uid}
        ]
    return {"metadata": metadata, **fields}


class VirtualMachineInventoryTests(unittest.TestCase):
    def setUp(self):
        domain = {"cpu": {"cores": 2}, "memory": {"guest": "2Gi"}}
        volumes = [{"name": "rootdisk", "dataVolume": {"name": "ubuntu-demo-root"}}]
        native_spec = {"template": {"spec": {"domain": domain, "volumes": volumes}}}
        vm_owner = ("OpenKubesVM", "vm.openkubes.io/v1alpha1", "ubuntu-demo", "intent-uid")
        self.vms = [
            for_resource("ubuntu-demo", "vm-uid", vm_owner, spec=native_spec, status={"printableStatus": "Running"}),
            for_resource("native-vm", "native-uid", status={"printableStatus": "Stopped"}),
        ]
        self.parents = [for_resource(
            "ubuntu-demo", "intent-uid",
            spec={"image": "Ubuntu2404AMD64", "ssh": {"publicKeys": ["private-test-marker"]}},
            status={"virtualMachineUID": "vm-uid", "conditions": [
                {"type": "Ready", "status": "True", "observedGeneration": 1, "message": "private-test-marker"},
            ]},
        )]
        vmi_owner = ("VirtualMachine", "kubevirt.io/v1", "ubuntu-demo", "vm-uid")
        self.instances = [
            for_resource("ubuntu-demo", "vmi-uid", vmi_owner, status={"interfaces": [
                {"ipAddress": "192.0.2.10", "ipAddresses": ["192.0.2.10", "not-an-address"]},
            ]}),
        ]
        self.claims = [for_resource(
            "ubuntu-demo-root", "pvc-uid", spec={"storageClassName": "fast-csi", "resources": {"requests": {"storage": "20Gi"}}},
        )]
        self.items = {
            "virtualmachines": self.vms,
            "virtualmachineinstances": self.instances,
            "openkubesvms": self.parents,
            "persistentvolumeclaims": self.claims,
            "kubevirtmachines": [],
        }
        self.client = Mock()
        self.client.read_hosting_cluster.return_value = hosting_observation()
        self.client.get_inventory_collection.side_effect = self.read

    def read(self, path, limit, *, timeout):
        self.assertIn(f"/namespaces/{NS}/", path)
        self.assertEqual(limit, 100)
        self.assertTrue(0 < timeout <= 3)
        return {"metadata": {}, "items": self.items[path.split("/")[-1]]}

    def test_uid_join_classifies_managed_and_native_vms_and_removes_raw_objects(self):
        rows = {row["name"]: row for row in observe_virtual_machines(self.client, (NS,))[0]}
        self.assertEqual(rows["native-vm"]["management"], "KubeVirt")
        managed = rows["ubuntu-demo"]
        self.assertEqual(managed["management"], "OpenKubes")
        self.assertEqual(managed["ipAddresses"], ["192.0.2.10"])
        self.assertEqual(managed["operatingSystem"], "Ubuntu 24.04 LTS")
        self.assertEqual(managed["storage"], [{"claim": "ubuntu-demo-root", "size": "20Gi", "storageClass": "fast-csi"}])
        self.assertEqual(managed["vcpu"], 2)
        self.assertEqual(managed["memory"], "2Gi")
        self.assertEqual(managed["conditions"], [{"type": "Ready", "status": "Unknown"}])
        self.assertNotIn("private-test-marker", json.dumps(rows))

        self.parents[0]["status"]["virtualMachineUID"] = "previous-native-uid"
        self.instances[0]["metadata"]["ownerReferences"][0]["uid"] = "previous-native-uid"
        rows = {row["name"]: row for row in observe_virtual_machines(self.client, (NS,))[0]}
        self.assertEqual(rows["ubuntu-demo"]["management"], "Unverified")
        self.assertEqual(rows["ubuntu-demo"]["ipAddresses"], [])

    def test_absent_openkubes_api_can_still_observe_native_vms(self):
        self.vms.pop(0)
        def read_without_openkubes(path, limit, *, timeout):
            if path.endswith("/openkubesvms"):
                raise HTTPError(path, 404, "api group unavailable", {}, None)
            return self.read(path, limit, timeout=timeout)
        self.client.get_inventory_collection.side_effect = read_without_openkubes
        rows, truncated = observe_virtual_machines(self.client, (NS,))
        self.assertEqual(rows[0]["management"], "KubeVirt")
        self.assertFalse(truncated)

    def test_long_kubernetes_pvc_names_do_not_hide_virtual_machines(self):
        long_names = ["disk-" + "x" * 69, "disk-" + "x" * 248]
        for index, name in enumerate(long_names):
            self.claims.append(for_resource(name, f"long-pvc-{index}"))
            self.vms[0]["spec"]["template"]["spec"]["volumes"].append(
                {"name": f"extra-disk-{index}", "persistentVolumeClaim": {"claimName": name}}
            )

        inventory = self.producer().snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]
        self.assertEqual(inventory["status"], "observed")
        rows = {row["name"]: row for row in inventory["virtualMachines"]}
        self.assertEqual(set(rows), {"ubuntu-demo", "native-vm"})
        self.assertEqual(rows["ubuntu-demo"]["storage"], [
            {"claim": "ubuntu-demo-root", "size": "20Gi", "storageClass": "fast-csi"}
        ])

    def test_long_pvc_names_still_require_valid_identity_and_unique_names(self):
        name = "disk-" + "x" * 69
        metadata_overrides = (
            {"namespace": "other-namespace"},
            {"uid": ""},
            {"resourceVersion": ""},
            {"name": name + ".-bad"},
            {"name": "x" * 254},
        )
        for overrides in metadata_overrides:
            with self.subTest(overrides=overrides):
                claim = for_resource(name, "long-pvc")
                claim["metadata"].update(overrides)
                self.claims[1:] = [claim]
                with self.assertRaisesRegex(ValueError, "invalid or duplicate identity"):
                    observe_virtual_machines(self.client, (NS,))

        self.claims[1:] = [for_resource(name, "first-pvc"), for_resource(name, "second-pvc")]
        with self.assertRaisesRegex(ValueError, "invalid or duplicate identity"):
            observe_virtual_machines(self.client, (NS,))

    def test_long_single_label_vm_names_are_still_rejected(self):
        self.vms.append(for_resource("v" * 74, "long-vm"))
        with self.assertRaisesRegex(ValueError, "invalid or duplicate identity"):
            observe_virtual_machines(self.client, (NS,))

    def test_negotiates_an_inventory_owned_by_the_hosting_cluster(self):
        with tempfile.TemporaryDirectory() as directory:
            config = ProducerConfig(source_mode="hosting-cluster", vm_inventory_namespaces=(NS,),
                                    ownership_file=tenant_map(directory, {
                                        "management/ok-mgmt": "platform", "hosting/ok-shared": "team-a",
                                    }))
            producer = ObservedStateProducer(self.client, config, now=lambda: NOW)
            legacy = producer.snapshot_v2()["data"]
            self.assertNotIn("virtualMachineInventory", legacy)
            self.client.get_inventory_collection.assert_not_called()
            observed = producer.snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]
            self.assertEqual(observed["clusterId"], "cluster-ok-shared")
            self.assertEqual(len(observed["virtualMachines"]), 2)
            self.client.get_inventory_collection.return_value = None
            self.client.get_inventory_collection.side_effect = TimeoutError()
            unavailable = producer.snapshot_v2(include_vm_inventory=True)["data"]
            self.assertEqual(unavailable.pop("virtualMachineInventory"), {
                "schema": "openkubes.virtual-machine-inventory/v1", "clusterId": "cluster-ok-shared", "status": "unavailable",
            })
            self.assertEqual(unavailable, legacy)

    def producer(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        ownership = tenant_map(directory.name, {"management/ok-mgmt": "platform", "hosting/ok-shared": "team-a"})
        config = ProducerConfig(source_mode="hosting-cluster", vm_inventory_namespaces=(NS,), ownership_file=ownership)
        return ObservedStateProducer(self.client, config, now=lambda: NOW)

    def test_an_installed_cluster_without_vms_reports_an_empty_observed_inventory(self):
        self.items["virtualmachines"] = []
        inventory = self.producer().snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]
        self.assertEqual((inventory["status"], inventory["virtualMachines"]), ("observed", []))
        self.assertNotIn("truncated", inventory)

    def test_a_cluster_without_kubevirt_reports_no_inventory_and_rbac_denials_stay_failures(self):
        def read(code):
            def reader(path, limit, *, timeout):
                if path.endswith("/virtualmachines"):
                    raise HTTPError(path, code, "unavailable", {}, None)
                return self.read(path, limit, timeout=timeout)
            return reader
        self.client.get_inventory_collection.side_effect = read(404)
        self.assertNotIn("virtualMachineInventory", self.producer().snapshot_v2(include_vm_inventory=True)["data"])
        self.client.get_inventory_collection.side_effect = read(403)
        self.assertEqual(self.producer().snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]["status"], "unavailable")

    def test_reports_truncation_explicitly_instead_of_dropping_the_inventory(self):
        self.items["virtualmachines"] = [for_resource(f"vm-{index:03}", f"uid-{index}", status={"printableStatus": "Stopped"})
                                         for index in range(MAX_ROWS)]
        def read_with_more(path, limit, *, timeout):
            payload = self.read(path, limit, timeout=timeout)
            return {**payload, "metadata": {"continue": "opaque"}} if path.endswith("/virtualmachines") else payload
        self.client.get_inventory_collection.side_effect = read_with_more
        inventory = self.producer().snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]
        self.assertEqual(inventory["status"], "observed")
        self.assertEqual(len(inventory["virtualMachines"]), MAX_ROWS)
        self.assertIs(inventory["truncated"], True)
        # Rows beyond the bound across namespaces are cut in namespace/name order and also reported.
        rows, truncated = observe_virtual_machines(self.client, (NS, NS))
        self.assertEqual((len(rows), truncated), (MAX_ROWS, True))
        # A further page of a supporting collection is not truncation: the inventory is unavailable.
        def read_more_claims(path, limit, *, timeout):
            payload = self.read(path, limit, timeout=timeout)
            return {**payload, "metadata": {"continue": "opaque"}} if path.endswith("/persistentvolumeclaims") else payload
        self.client.get_inventory_collection.side_effect = read_more_claims
        self.assertEqual(self.producer().snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]["status"], "unavailable")

    def test_classifies_capk_machines_only_through_an_existing_kubevirtmachine(self):
        labels = {"capk.cluster.x-k8s.io/kubevirt-machine-name": "workers-abc12",
                  "capk.cluster.x-k8s.io/kubevirt-machine-namespace": NS, "cluster.x-k8s.io/cluster-name": "tenant-a"}
        capk = for_resource("workers-abc12", "capk-vm-uid", status={"printableStatus": "Running"})
        capk["metadata"]["labels"] = labels
        self.vms.append(capk)
        self.items["kubevirtmachines"] = [for_resource("workers-abc12", "kvm-uid", spec={"providerID": "kubevirt://workers-abc12"})]
        rows, _ = observe_virtual_machines(self.client, (NS,))
        by_name = {row["name"]: row["management"] for row in rows}
        self.assertEqual(by_name, {"ubuntu-demo": "OpenKubes", "native-vm": "KubeVirt", "workers-abc12": "CAPK"})
        self.assertEqual(len(rows), len({(row["namespace"], row["name"]) for row in rows}))

        for label, value, machines in (
            ("capk.cluster.x-k8s.io/kubevirt-machine-name", "workers-abc12", []),                 # no KubevirtMachine
            ("capk.cluster.x-k8s.io/kubevirt-machine-namespace", "elsewhere", None),                # foreign namespace
            ("capk.cluster.x-k8s.io/kubevirt-machine-name", "another-machine", None),               # label names another machine
        ):
            with self.subTest(label=label, value=value):
                capk["metadata"]["labels"] = {**labels, label: value}
                if machines is not None:
                    self.items["kubevirtmachines"] = machines
                rows, _ = observe_virtual_machines(self.client, (NS,))
                self.assertEqual({row["name"]: row["management"] for row in rows}["workers-abc12"], "Unverified")
                self.items["kubevirtmachines"] = [for_resource("workers-abc12", "kvm-uid", spec={"providerID": "kubevirt://workers-abc12"})]
        capk["metadata"]["labels"] = labels
        self.items["kubevirtmachines"][0]["spec"]["providerID"] = "kubevirt://someone-else"
        self.assertEqual({row["name"]: row["management"] for row in observe_virtual_machines(self.client, (NS,))[0]}["workers-abc12"], "Unverified")

    def test_absent_cluster_api_does_not_affect_native_and_openkubes_rows(self):
        def read_without_capk(path, limit, *, timeout):
            if path.endswith("/kubevirtmachines"):
                raise HTTPError(path, 404, "api group unavailable", {}, None)
            return self.read(path, limit, timeout=timeout)
        self.client.get_inventory_collection.side_effect = read_without_capk
        rows, _ = observe_virtual_machines(self.client, (NS,))
        self.assertEqual(sorted(row["management"] for row in rows), ["KubeVirt", "OpenKubes"])

    def test_budgets_the_complete_serialized_observation_deterministically(self):
        def snapshot():
            rows = [{"name": f"vm-{index:03}", "namespace": NS, "management": "KubeVirt", "status": "Running",
                     "conditions": [], "vcpu": 2, "memory": "2Gi", "operatingSystem": None,
                     "storage": [{"claim": f"disk-{index:03}-{slot:02}-" + "x" * 40, "size": "20Gi", "storageClass": "fast-csi"}
                                 for slot in range(16)],
                     "ipAddresses": [f"2001:db8::{index:x}:{slot:x}" for slot in range(16)]} for index in range(100)]
            return {"apiVersion": "v", "kind": "k", "metadata": {}, "data": {
                "workloadInventory": {"padding": "w" * 900_000},
                "virtualMachineInventory": {"schema": "s", "clusterId": "cluster-a", "status": "observed",
                                            "observedAt": "2026-08-21T18:30:00Z", "virtualMachines": rows}}}
        first, second = snapshot(), snapshot()
        self.assertGreater(serialized_size(first), app.SNAPSHOT_BUDGET_BYTES)
        fit_vm_inventory(first)
        fit_vm_inventory(second)
        self.assertLessEqual(serialized_size(first), app.SNAPSHOT_BUDGET_BYTES)
        self.assertEqual(first, second)
        kept = first["data"]["virtualMachineInventory"]
        self.assertIs(kept["truncated"], True)
        self.assertTrue(0 < len(kept["virtualMachines"]) < 100)
        self.assertEqual([row["name"] for row in kept["virtualMachines"]],
                         [f"vm-{index:03}" for index in range(len(kept["virtualMachines"]))])
        # The largest prefix is kept: one more row would exceed the budget.
        regrown = snapshot()
        regrown["data"]["virtualMachineInventory"]["virtualMachines"] = regrown["data"]["virtualMachineInventory"]["virtualMachines"][:len(kept["virtualMachines"]) + 1]
        regrown["data"]["virtualMachineInventory"]["truncated"] = True
        self.assertGreater(serialized_size(regrown), app.SNAPSHOT_BUDGET_BYTES)
        # An observation within the budget is untouched, and unavailable inventories carry no rows to drop.
        small = snapshot()
        small["data"]["workloadInventory"] = {}
        small["data"]["virtualMachineInventory"]["virtualMachines"] = small["data"]["virtualMachineInventory"]["virtualMachines"][:3]
        before = json.dumps(small)
        fit_vm_inventory(small)
        self.assertEqual(json.dumps(small), before)

    def test_outbound_snapshot_with_vms_stays_within_the_receiver_limit(self):
        producer = self.producer()
        original = app.SNAPSHOT_BUDGET_BYTES
        app.SNAPSHOT_BUDGET_BYTES = serialized_size(producer.snapshot_v2(include_vm_inventory=True)) - 1
        try:
            inventory = producer.snapshot_v2(include_vm_inventory=True)["data"]["virtualMachineInventory"]
        finally:
            app.SNAPSHOT_BUDGET_BYTES = original
        self.assertIs(inventory["truncated"], True)
        self.assertEqual(len(inventory["virtualMachines"]), 1)

    def test_scope_accepts_only_explicit_same_cluster_namespaces(self):
        self.assertEqual(configured_namespaces(None, "hosting-cluster"), ())
        self.assertEqual(configured_namespaces('["vm-lab"]', "hosting-cluster"), ("vm-lab",))
        sixteen = json.dumps([f"vm-{index}" for index in range(16)])
        self.assertEqual(len(configured_namespaces(sixteen, "hosting-cluster")), 16)
        for configuration in ('[]', '["vm-lab", "vm-lab"]', '["/all"]', '"vm-lab"', json.dumps([f"vm-{index}" for index in range(17)])):
            with self.subTest(configuration=configuration), self.assertRaises(ValueError):
                configured_namespaces(configuration, "hosting-cluster")
        with self.assertRaises(ValueError):
            configured_namespaces('["vm-lab"]', "kubevirt-claims")
