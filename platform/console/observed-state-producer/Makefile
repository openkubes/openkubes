.PHONY: verify test compile manifest-check publication-check

verify: test compile manifest-check publication-check

test:
	python3 -m unittest discover -s . -p 'test_*.py'

compile:
	python3 -m py_compile app.py workload_inventory.py resource_inventory.py test_resource_inventory.py resource_usage.py test_resource_usage.py virtual_machine_inventory.py test_virtual_machine_inventory.py test_app.py test_mtls.py test_workload_inventory.py

manifest-check:
	ruby manifest_test.rb

publication-check:
	ruby publication_test.rb
