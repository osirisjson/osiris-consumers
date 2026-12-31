// Paths, relative to testdata/, of the OSIRIS JSON Producer golden
// documents the facade tests share. testdata/osiris/ is the reference
// for what every OSIRIS JSON Producer emits.

package consumer

const (
	awsFixture        = "osiris/hyperscalers/aws/core-vpc/purpose/golden_audit.json"
	azureHubFixture   = "osiris/hyperscalers/azure/hub-spoke/hub/purpose/golden_audit.json"
	azureSpokeFixture = "osiris/hyperscalers/azure/hub-spoke/spoke/purpose/golden_audit.json"
	apicFixture       = "osiris/network/cisco/apic/lab_fabric/purpose/golden_audit.json"
	iosxeFixture      = "osiris/network/cisco/iosxe/c8000v/purpose/golden_audit.json"
	nxosFixture       = "osiris/network/cisco/nxos/n9k_c9300v/purpose/golden_audit.json"
	sdwanFixture      = "osiris/network/cisco/catalyst-sd-wan-manager/lab_cross_site/purpose/branch_00_golden_audit.json"
)
