#!/usr/bin/env bash
# test-vm.sh: creates, shows, stops, starts and deletes the Google Cloud VM
# that runs scripts/sandbox-check.sh, and fetches its reports. The Test VM
# workflow (.github/workflows/test-vm.yml) runs it; it also works from Cloud
# Shell.
#
#   test-vm.sh up        create the VM and install the check as agid-sandbox-check
#   test-vm.sh status    list the test VMs and when each deletes itself
#   test-vm.sh report    print the check's report (/root/agid-sandbox-report.txt)
#   test-vm.sh recheck   run the check's next-day recheck and print its report
#   test-vm.sh stop      stop the VM: its disk stays billed until down
#   test-vm.sh start     start it again
#   test-vm.sh down      delete the VM and its disk
#
#   VM=agid-test  ZONE=europe-west4-a  MACHINE=n2-highmem-8  DISK_GB=150  HOURS=12
#
# The sandboxes are VMs inside this VM, so it needs nested virtualization,
# which Google offers on Intel machines such as N2 (not E2, and not most AMD
# ones). A running VM deletes itself HOURS after its latest start, so one
# left running can't use up the credit. A stopped VM never deletes itself:
# it stays, with its disk billed, until down. The Claude, ChatGPT and Docker
# sign-ins inside the check stay manual: open the VM with the SSH button in
# the console and run `sudo agid-sandbox-check` there.
#
# One-time setup, as the project's owner, in Cloud Shell (PROJECT is the
# project ID). The workflow signs in with no stored key: GitHub vouches that
# the run is the Test VM workflow, started by hand or through the API, from
# main of this repository (checked by its numeric IDs, which a renamed or
# re-created repository can't take over), and Google lends it a service
# account that may only manage VMs, for an hour.
#
#   gcloud config set project PROJECT
#   gcloud services enable compute.googleapis.com iamcredentials.googleapis.com sts.googleapis.com
#   gcloud iam service-accounts create agid-test-vms --display-name="AgenticID test VMs"
#   gcloud projects add-iam-policy-binding PROJECT --condition=None \
#     --member="serviceAccount:agid-test-vms@PROJECT.iam.gserviceaccount.com" \
#     --role=roles/compute.instanceAdmin.v1
#   gcloud iam workload-identity-pools create github --location=global
#   gcloud iam workload-identity-pools providers create-oidc agenticid \
#     --location=global --workload-identity-pool=github \
#     --issuer-uri=https://token.actions.githubusercontent.com \
#     --attribute-mapping=google.subject=assertion.sub,attribute.repository_id=assertion.repository_id,attribute.ref=assertion.ref,attribute.workflow_ref=assertion.workflow_ref \
#     --attribute-condition="assertion.repository_owner_id == '222079908' && assertion.repository_id == '1475066091' && assertion.ref == 'refs/heads/main' && assertion.workflow_ref == 'Lab47x/AgenticID/.github/workflows/test-vm.yml@refs/heads/main' && assertion.event_name == 'workflow_dispatch'"
#   gcloud iam service-accounts add-iam-policy-binding \
#     agid-test-vms@PROJECT.iam.gserviceaccount.com --role=roles/iam.workloadIdentityUser \
#     --member="principalSet://iam.googleapis.com/projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/github/attribute.repository_id/1475066091"
#
# Then set the repository's Actions variables GCP_PROJECT_ID,
# GCP_SERVICE_ACCOUNT (the email above) and GCP_WIF_PROVIDER
# (projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/github/providers/agenticid).
set -euo pipefail

VM="${VM:-agid-test}"
ZONE="${ZONE:-europe-west4-a}"
MACHINE="${MACHINE:-n2-highmem-8}"
DISK_GB="${DISK_GB:-150}"
HOURS="${HOURS:-12}"
LABEL=agid-sandbox-test
HERE=$(cd "$(dirname "$0")" && pwd)

die() { echo "test-vm: $*" >&2; exit 1; }
[[ "$VM" =~ ^[a-z]([-a-z0-9]{0,61}[a-z0-9])?$ ]] || die "VM must be a lowercase Compute Engine name, not '$VM'"
[[ "$ZONE" =~ ^[a-z]+-[a-z]+[0-9]+-[a-z]$ ]] || die "ZONE looks wrong: '$ZONE'"
[[ "$MACHINE" =~ ^n2-(standard|highmem|highcpu)-[0-9]+$ ]] ||
	die "MACHINE must be an Intel N2 type (nested virtualization), not '$MACHINE'"
[[ "$DISK_GB" =~ ^[0-9]+$ ]] && [ "$DISK_GB" -ge 50 ] || die "DISK_GB must be a number, 50 or more"
[[ "$HOURS" =~ ^[0-9]+$ ]] && [ "$HOURS" -ge 1 ] && [ "$HOURS" -le 72 ] || die "HOURS must be 1 to 72"

exists() { gcloud compute instances describe "$VM" --zone "$ZONE" --format='value(name)' >/dev/null 2>&1; }
# on_vm CMD: run CMD on the VM over SSH. Keys gcloud adds for this expire
# after an hour, so runs don't pile them up in the VM's metadata.
on_vm() {
	gcloud compute ssh "$VM" --zone "$ZONE" --quiet --ssh-key-expire-after=1h \
		--strict-host-key-checking=no --command "$1"
}
status() {
	gcloud compute instances list --filter="labels.purpose=$LABEL" \
		--format="table(name, zone.basename(), machineType.basename(), status, networkInterfaces[0].accessConfigs[0].natIP:label=EXTERNAL_IP, resourceStatus.scheduling.terminationTimestamp:label=DELETES_AT)"
}
console_link() {
	echo "https://console.cloud.google.com/compute/instancesDetail/zones/$ZONE/instances/$VM?project=$(gcloud config get-value project 2>/dev/null)"
}

case "${1:-}" in
up)
	if exists; then
		state=$(gcloud compute instances describe "$VM" --zone "$ZONE" --format='value(status)')
		[ "$state" = RUNNING ] || die "$VM already exists and is $state: use start, or down first"
		echo "$VM already exists, so nothing was created."
	else
		gcloud compute instances create "$VM" --zone "$ZONE" --machine-type "$MACHINE" \
			--enable-nested-virtualization \
			--image-family ubuntu-2404-lts-amd64 --image-project ubuntu-os-cloud \
			--boot-disk-size "${DISK_GB}GB" --boot-disk-type pd-balanced \
			--no-service-account --no-scopes \
			--labels "purpose=$LABEL" \
			--metadata block-project-ssh-keys=TRUE \
			--max-run-duration "${HOURS}h" --instance-termination-action DELETE
	fi
	ok=0
	for _ in $(seq 30); do
		if on_vm true >/dev/null 2>&1; then ok=1; break; fi
		sleep 10
	done
	[ "$ok" = 1 ] || die "$VM doesn't answer on SSH after 5 minutes"
	gcloud compute scp "$HERE/sandbox-check.sh" "$VM:/tmp/sandbox-check.sh" --zone "$ZONE" \
		--quiet --strict-host-key-checking=no
	# shellcheck disable=SC2016 # expands on the VM
	on_vm 'sudo install -m 755 /tmp/sandbox-check.sh /usr/local/sbin/agid-sandbox-check &&
		echo "nested virtualization: $(grep -cw vmx /proc/cpuinfo) vCPUs with vmx, $(ls /dev/kvm 2>/dev/null || echo "no /dev/kvm")"'
	status
	echo
	echo "Ready. Open $(console_link)"
	echo "click SSH, and run: tmux new -s agid, then: sudo agid-sandbox-check"
	;;
status)
	status
	;;
report)
	on_vm 'sudo cat /root/agid-sandbox-report.txt'
	;;
recheck)
	on_vm 'sudo agid-sandbox-check --recheck >/dev/null 2>&1; sudo cat /root/agid-sandbox-recheck.txt'
	;;
stop)
	gcloud compute instances stop "$VM" --zone "$ZONE"
	status
	echo
	echo "A stopped VM doesn't delete itself: run down once the recheck is done."
	;;
start)
	gcloud compute instances start "$VM" --zone "$ZONE"
	status
	;;
down)
	if exists; then
		gcloud compute instances delete "$VM" --zone "$ZONE" --quiet --delete-disks=all
	else
		echo "$VM doesn't exist."
	fi
	status
	;;
*)
	sed -n '2,23p' "$0"
	exit 2
	;;
esac
