#!/usr/bin/env bash
# sandbox-check.sh: checks that Docker Sandboxes (sbx) can carry AgenticID's
# agent runs on a Host, before and while the sandbox runner is built.
#
# Run it as root on an Ubuntu 24.04+ machine with KVM (a dedicated server, not
# a cloud VM without nested virtualization):
#
#   scp scripts/sandbox-check.sh root@HOST:
#   ssh -t root@HOST bash sandbox-check.sh
#
# Don't pipe it into `bash -s`: the sign-in steps need the terminal.
#
# It installs sbx, creates two test Linux accounts (agidt1, agidt2) that stand
# in for two Owners, and pauses so you can sign in to Docker, Claude and
# ChatGPT. Results go to /root/agid-sandbox-report.txt and raw logs to
# /root/agid-sandbox-logs/. The Docker token is read with hidden input, kept
# only in memory and never written to disk. Anything that looks like a token
# is masked in the report.
#
#   SBX_VERSION=0.56.0   sbx version to install and hold (default 0.56.0)
#   --recheck            the next day: check the sign-ins still work after
#                        their tokens have had to refresh
#   --cleanup            remove the test sandboxes and the two test accounts
# SC2016: the sh -c scripts are meant to expand inside the sandbox.
# SC2054: Claude takes its tool list comma-separated.
# shellcheck disable=SC2016,SC2054
set -uo pipefail

SBX_VERSION="${SBX_VERSION:-0.56.0}"
REPORT=/root/agid-sandbox-report.txt
LOGS=/root/agid-sandbox-logs
U1=agidt1
U2=agidt2
CLAUDE_MIN=2.1.259
CODEX_MIN=0.133.0
CANARY="agid-canary-$RANDOM$RANDOM"
# The arguments AgenticID sends for a key on the default readonly profile:
# its grant (internal/config/config.go DefaultProfiles, internal/policy) as
# Claude.Args (internal/provider/claude.go) turns it into flags.
CLAUDE_ARGS=(-p --output-format stream-json --verbose --include-partial-messages
	--restricted --strict-mcp-config --permission-mode dontAsk --permission-prompts none
	--tools Read,Grep,Glob,WebSearch,WebFetch --allowedTools Read,Grep,Glob,WebSearch,WebFetch)
# ...and as Codex.Args (internal/provider/codex.go) does: every grant carries a
# deny list (config.PrivatePaths of the data folder), so AgenticID always sends
# this permissions profile rather than --sandbox read-only. The data folder here
# is the stand-in /home/$U1/.agenticid.
deny=""
for f in config.toml secret secrets.json config.toml.tmp secret.tmp secrets.json.tmp \
	state.db state.db-wal state.db-shm state.db-journal logs; do
	deny+="${deny:+, }\"/home/$U1/.agenticid/$f\"=\"deny\""
done
CODEX_ARGS=(exec --json --skip-git-repo-check -c 'default_permissions="agid"'
	-c "permissions.agid={extends=\":read-only\", filesystem={$deny}}")
EXEC_I=()
declare -a SUMMARY=()

# --- helpers ---------------------------------------------------------------

mask() {
	sed -E \
		-e 's/(sk-ant-[a-z]+[0-9]*-)[A-Za-z0-9_-]+/\1****/g' \
		-e 's/(sk-(proj-|svcacct-)?)[A-Za-z0-9_-]{16,}/\1****/g' \
		-e 's/dckr_(pat|oat)_[A-Za-z0-9_-]+/dckr_\1_****/g' \
		-e 's/(gh[opsu]_)[A-Za-z0-9]{10,}/\1****/g' \
		-e 's/eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+/<jwt>/g' \
		-e 's/("(access|refresh|id)_token"[[:space:]]*:[[:space:]]*")[^"]+/\1****/g'
}
say() { printf '%s\n' "$*" | mask | tee -a "$REPORT"; }
section() { say ""; say "== $* =="; }
# result ID STATUS DETAIL, where STATUS is PASS, FAIL or INFO.
result() {
	local line
	line=$(printf '%-4s  %-20s %s' "$2" "$1" "$3" | mask)
	say "$line"
	SUMMARY+=("$line")
}
# keep FILE: a masked copy of FILE's first 40 lines, indented, into the report.
keep() {
	if [ ! -s "$1" ]; then say "    (empty)"; return; fi
	head -n 40 "$1" | cut -c1-300 | mask | sed 's/^/    /' | tee -a "$REPORT" >/dev/null
}
pause() { echo; read -r -p ">>> $* Press Enter to continue. " _ </dev/tty; }
now() { date +%s.%N; }
elapsed() { awk -v a="$1" -v b="$2" 'BEGIN{printf "%.1f", b-a}'; }
# stamp: prefix each line of stdin with the time it arrived.
stamp() { while IFS= read -r l; do printf '%s\t%s\n' "$(now)" "$l"; done; }
version_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" = "$2" ]; }
used_mb() { free -m | awk '/^Mem:/{print $3}'; }
user_rss_mb() { ps -u "$1" -o rss= 2>/dev/null | awk '{s+=$1} END{printf "%d", s/1024}'; }
json_lines() { cut -f2- "$1" | jq -cR 'fromjson? // empty'; }
result_text() { json_lines "$1" | jq -r 'select(.type=="result") | .result // empty' | tail -n1; }
signed_in() { printf '%s' "$1" | jq -e '.loggedIn == true' >/dev/null 2>&1; }

# as USER CMD...: run CMD as USER, in their home, inside their systemd user
# session (sbx keeps its state and daemon per Linux account).
as() {
	local u=$1 uid
	shift
	uid=$(id -u "$u")
	sudo -u "$u" -H env XDG_RUNTIME_DIR="/run/user/$uid" \
		DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$uid/bus" \
		bash -c 'cd "$HOME" && exec "$@"' agid "$@"
}
# sbxq: sbx as USER with no input, so it can never sit waiting for an answer.
# sbxi: sbx as USER on the terminal, for sign-ins.
sbxq() { local u=$1; shift; as "$u" sbx "$@" </dev/null; }
sbxi() { local u=$1; shift; as "$u" sbx "$@" </dev/tty; }

# run_claude USER SANDBOX LOG PROMPT [MORE ARGS]: one Claude turn the way
# AgenticID makes it: prompt on stdin, no terminal, each line timestamped.
run_claude() {
	local u=$1 sb=$2 log=$3 prompt=$4
	shift 4
	printf '%s' "$prompt" |
		as "$u" sbx exec "${EXEC_I[@]}" --no-progress --workdir "/home/$u/work" "$sb" -- claude "${CLAUDE_ARGS[@]}" "$@" 2>"$log.err" |
		stamp >"$log"
	return "${PIPESTATUS[1]}"
}
# run_codex USER SANDBOX LOG PROMPT CODEX-ARGS...: the same for Codex.
run_codex() {
	local u=$1 sb=$2 log=$3 prompt=$4
	shift 4
	printf '%s' "$prompt" |
		as "$u" sbx exec "${EXEC_I[@]}" --no-progress "$sb" -- codex "$@" 2>"$log.err" |
		stamp >"$log"
	return "${PIPESTATUS[1]}"
}

# --- recheck mode ----------------------------------------------------------
# Run a day later: provider sign-ins must survive a token refresh on a Host.

if [ "${1:-}" = "--recheck" ]; then
	[ "$(id -u)" -eq 0 ] || { echo "Run this as root."; exit 1; }
	REPORT=/root/agid-sandbox-recheck.txt
	: >"$REPORT"
	say "AgenticID sandbox recheck, $(date -u +%Y-%m-%dT%H:%M:%SZ)"
	say "First run's report is dated: $(head -n1 /root/agid-sandbox-report.txt 2>/dev/null)"
	if sbxq "$U1" exec --help 2>&1 | grep -qE -- '(^|[[:space:],])(-i|--interactive)([[:space:],]|$)'; then
		EXEC_I=(-i)
	fi
	st=$(sbxq "$U1" exec --no-progress t1-claude -- claude auth status 2>&1)
	if signed_in "$st"; then
		result recheck-claude-auth PASS "still signed in"
	else
		result recheck-claude-auth FAIL "not signed in any more: $(printf '%s' "$st" | head -n1)"
	fi
	run_claude "$U1" t1-claude "$LOGS/recheck-claude.log" "Reply with OK only."
	rc=$?
	out=$(result_text "$LOGS/recheck-claude.log")
	if [ "$rc" = 0 ] && printf '%s' "$out" | grep -qi ok; then
		result recheck-claude-run PASS "a Claude run still works"
	else
		result recheck-claude-run FAIL "exit $rc: ${out:0:120} $(tail -n1 "$LOGS/recheck-claude.log.err")"
	fi
	run_codex "$U1" t1-codex "$LOGS/recheck-codex.log" "Reply with OK only." \
		"${CODEX_ARGS[@]}" -C "/home/$U1/work" -
	rc=$?
	if [ "$rc" = 0 ] && grep -q agent_message "$LOGS/recheck-codex.log"; then
		result recheck-codex-run PASS "a Codex run still works"
	else
		result recheck-codex-run FAIL "exit $rc: $(tail -n2 "$LOGS/recheck-codex.log.err" | tr '\n' ' ')"
	fi
	result recheck-memory INFO "a day on: $U1 $(user_rss_mb "$U1") MB, $U2 $(user_rss_mb "$U2") MB"
	echo
	echo "Send back $REPORT as well."
	exit 0
fi

# --- cleanup mode ----------------------------------------------------------

if [ "${1:-}" = "--cleanup" ]; then
	[ "$(id -u)" -eq 0 ] || { echo "Run this as root."; exit 1; }
	for u in "$U1" "$U2"; do
		id "$u" >/dev/null 2>&1 || continue
		sbxq "$u" rm --all --force
		sbxq "$u" logout
		loginctl disable-linger "$u"
		pkill -u "$u"
		sleep 2
		userdel -r "$u" && echo "removed $u"
	done
	exit 0
fi

# --- 0. machine ------------------------------------------------------------

[ "$(id -u)" -eq 0 ] || { echo "Run this as root: sudo bash $0"; exit 1; }
[ -r /dev/tty ] || { echo "Run this from an interactive terminal (ssh -t)."; exit 1; }
mkdir -p "$LOGS"
: >"$REPORT"
say "AgenticID sandbox check, $(date -u +%Y-%m-%dT%H:%M:%SZ)"
section "0. Machine"
# shellcheck source=/dev/null
. /etc/os-release
say "OS:      $PRETTY_NAME, kernel $(uname -r)"
say "CPU:     $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2- | xargs), $(nproc) threads"
say "Memory:  $(free -g | awk '/^Mem:/{print $2}') GB total, $(used_mb) MB in use"
say "KSM:     run=$(cat /sys/kernel/mm/ksm/run 2>/dev/null || echo n/a)"
say "Disk:    $(df -BG --output=size,used,avail / | tail -n1 | xargs) (size used free, root filesystem)"
say "KVM:     $(grep -m1 -oE 'GenuineIntel|AuthenticAMD' /proc/cpuinfo); nested kvm_intel=$(cat /sys/module/kvm_intel/parameters/nested 2>/dev/null || echo n/a) kvm_amd=$(cat /sys/module/kvm_amd/parameters/nested 2>/dev/null || echo n/a)"
if [ "$ID" = ubuntu ] && version_ge "$VERSION_ID" 24.04; then
	result os PASS "$PRETTY_NAME"
else
	result os FAIL "sbx supports Ubuntu 24.04 or later; this is $PRETTY_NAME"
fi
if [ -e /dev/kvm ] && grep -qE 'vmx|svm' /proc/cpuinfo; then
	result kvm PASS "/dev/kvm is present"
else
	result kvm FAIL "no /dev/kvm or no vmx/svm CPU flag, so sandboxes cannot run here"
	echo "Stopping: this machine cannot run sandboxes. Report: $REPORT"
	exit 1
fi

# --- 1. install sbx --------------------------------------------------------

section "1. Install sbx $SBX_VERSION"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq && apt-get install -y -qq curl ca-certificates jq >/dev/null
if ! command -v sbx >/dev/null; then
	curl -fsSL https://get.docker.com | REPO_ONLY=1 sh >"$LOGS/get-docker.log" 2>&1
	apt-get update -qq
fi
apt-cache madison docker-sbx >"$LOGS/sbx-versions.txt" 2>&1
pkgver=$(awk -v v="$SBX_VERSION" 'index($3, v) == 1 {print $3; exit}' "$LOGS/sbx-versions.txt")
if [ -n "$pkgver" ]; then
	apt-get install -y -qq --allow-downgrades --allow-change-held-packages "docker-sbx=$pkgver" \
		>"$LOGS/sbx-install.log" 2>&1
	pinned="package $pkgver"
else
	apt-get install -y -qq docker-sbx >"$LOGS/sbx-install.log" 2>&1
	pinned="$SBX_VERSION is not in the apt repository, so the latest was installed"
fi
apt-mark hold docker-sbx >/dev/null 2>&1
if command -v sbx >/dev/null; then
	result sbx-install PASS "$(sbx version 2>&1 | head -n1), $pinned, held with apt-mark"
else
	result sbx-install FAIL "sbx is not installed, see $LOGS/sbx-install.log"
	keep "$LOGS/sbx-install.log"
	exit 1
fi
say "  Versions apt offers:"
keep "$LOGS/sbx-versions.txt"

# --- 2. two Owners ---------------------------------------------------------

section "2. Two test accounts, standing in for two Owners"
getent group kvm >/dev/null || groupadd --system kvm
for u in "$U1" "$U2"; do
	id "$u" >/dev/null 2>&1 || useradd -m -s /bin/bash "$u"
	usermod -aG kvm "$u"
	loginctl enable-linger "$u"
	install -d -o "$u" -g "$u" -m 755 "/home/$u/work"
	echo "hello from the run folder of $u" >"/home/$u/work/README.md"
	chown "$u:$u" "/home/$u/work/README.md"
	# A stand-in for AgenticID's data folder, which must never reach a sandbox.
	install -d -o "$u" -g "$u" -m 700 "/home/$u/.agenticid"
	echo "$CANARY" >"/home/$u/.agenticid/secret"
	chown "$u:$u" "/home/$u/.agenticid/secret"
	chmod 600 "/home/$u/.agenticid/secret"
	for _ in $(seq 20); do [ -d "/run/user/$(id -u "$u")" ] && break; sleep 0.5; done
done
say "Home folder modes: $(stat -c '%n %a' "/home/$U1" "/home/$U2" | tr '\n' ' ')"
result accounts PASS "$U1 and $U2 exist, are in the kvm group and keep running when logged out"

# --- 3. Docker sign-in -----------------------------------------------------

section "3. Docker sign-in with the platform's token"
echo
echo "Docker sign-in for the platform account. The token is not shown or saved."
read -r -p "Docker ID (username): " DOCKER_ID </dev/tty
read -r -s -p "Docker personal access token: " DOCKER_PAT </dev/tty
echo
for u in "$U1" "$U2"; do
	if printf '%s' "$DOCKER_PAT" | as "$u" sbx login --username "$DOCKER_ID" --password-stdin \
		>"$LOGS/login-$u.log" 2>&1; then
		result "docker-login-$u" PASS "signed in with the token, no browser"
	else
		result "docker-login-$u" FAIL "$(tail -n1 "$LOGS/login-$u.log")"
	fi
	sbxq "$u" settings set telemetry.disabled true >/dev/null 2>&1
done
unset DOCKER_PAT
# AgenticID sends prompts on stdin, so exec has to pass stdin through.
if sbxq "$U1" exec --help 2>&1 | grep -qE -- '(^|[[:space:],])(-i|--interactive)([[:space:],]|$)'; then
	EXEC_I=(-i)
	result exec-stdin-flag PASS "sbx exec has -i to keep stdin open"
else
	result exec-stdin-flag INFO "sbx exec lists no -i flag, so stdin is tried without it"
fi
sbxq "$U1" diagnose >"$LOGS/diagnose.txt" 2>&1
say "sbx diagnose ($U1):"
keep "$LOGS/diagnose.txt"
sbxq "$U1" settings ls >"$LOGS/settings.txt" 2>&1
say "sbx settings ($U1), including whether SSH agent forwarding is on:"
keep "$LOGS/settings.txt"

# --- 4. sandboxes ----------------------------------------------------------

section "4. One sandbox per agent CLI"
m0=$(used_mb)
d0=$(df -BM --output=used / | tail -n1 | tr -dc 0-9)
create() {
	local u=$1 name=$2 mem=$3 agent=$4 t0 cpus=1
	if sbxq "$u" ls 2>/dev/null | grep -qw -- "$name"; then
		result "create-$name" INFO "already exists from an earlier run, reusing it"
		return 0
	fi
	t0=$(now)
	# sbx would otherwise give each sandbox half the machine's memory and every CPU.
	if sbxq "$u" create --name "$name" -m "$mem" --cpus "$cpus" --no-progress "$agent" "/home/$u/work" \
		>"$LOGS/create-$name.log" 2>&1; then
		result "create-$name" PASS "$agent with $mem memory and $cpus CPU in $(elapsed "$t0" "$(now)")s (includes the first image pull)"
		return 0
	fi
	result "create-$name" FAIL "$(tail -n1 "$LOGS/create-$name.log")"
	return 1
}
HAVE_T1C=0 HAVE_T1X=0 HAVE_T2C=0
if create "$U1" t1-claude 1g claude; then HAVE_T1C=1; fi
if create "$U1" t1-codex 1g codex; then HAVE_T1X=1; fi
if create "$U2" t2-claude 2g claude; then HAVE_T2C=1; fi
sbxq "$U1" ls --json >"$LOGS/ls-$U1.json" 2>&1
sbxq "$U2" ls --json >"$LOGS/ls-$U2.json" 2>&1
d1=$(df -BM --output=used / | tail -n1 | tr -dc 0-9)
result disk-create INFO "3 new sandboxes took $((d1 - d0)) MB of disk"
sbxq "$U1" df >"$LOGS/df-$U1.txt" 2>&1
say "  sbx df ($U1):"
keep "$LOGS/df-$U1.txt"

start() {
	[ "$3" = 1 ] || return 0
	local t0
	t0=$(now)
	sbxq "$1" exec --no-progress "$2" -- true >/dev/null 2>&1
	result "start-$2" INFO "first start took $(elapsed "$t0" "$(now)")s"
}
start "$U1" t1-claude "$HAVE_T1C"
start "$U1" t1-codex "$HAVE_T1X"
start "$U2" t2-claude "$HAVE_T2C"
sleep 20
m1=$(used_mb)
result mem-idle INFO "3 idle sandboxes: machine $(printf %+d $((m1 - m0))) MB; $U1 (2 sandboxes at 1g) $(user_rss_mb "$U1") MB; $U2 (1 sandbox at 2g) $(user_rss_mb "$U2") MB"
for u in "$U1" "$U2"; do
	ps -u "$u" -o rss=,comm= --sort=-rss | head -n 8 >"$LOGS/ps-$u.txt"
	say "  Biggest $u processes (RSS in KB, name):"
	keep "$LOGS/ps-$u.txt"
done

if [ "$HAVE_T1C" = 1 ]; then
	v=$(sbxq "$U1" exec --no-progress t1-claude -- claude --version 2>&1 | grep -Eo '[0-9]+\.[0-9]+\.[0-9]+' | head -n1)
	if [ -n "$v" ] && version_ge "$v" "$CLAUDE_MIN"; then
		result claude-version PASS "Claude Code $v in the sandbox (AgenticID needs $CLAUDE_MIN or later)"
	else
		result claude-version FAIL "Claude Code '${v:-unknown}' in the sandbox, AgenticID needs $CLAUDE_MIN or later"
	fi
fi
if [ "$HAVE_T1X" = 1 ]; then
	v=$(sbxq "$U1" exec --no-progress t1-codex -- codex --version 2>&1 | grep -Eo '[0-9]+\.[0-9]+\.[0-9]+' | head -n1)
	if [ -n "$v" ] && version_ge "$v" "$CODEX_MIN"; then
		result codex-version PASS "Codex $v in the sandbox (AgenticID needs $CODEX_MIN or later)"
	else
		result codex-version FAIL "Codex '${v:-unknown}' in the sandbox, AgenticID needs $CODEX_MIN or later"
	fi
fi

# --- 5. provider sign-in ---------------------------------------------------

section "5. Claude and ChatGPT sign-in with no browser on the machine"
if [ "$HAVE_T1C" = 1 ]; then
	cat <<-MSG

		Claude sign-in for $U1. Claude Code prints a link: open it on your own
		computer, approve, and paste the code back here.
	MSG
	sbxi "$U1" exec -it t1-claude -- claude auth login
	st=$(sbxq "$U1" exec --no-progress t1-claude -- claude auth status 2>&1)
	how="claude auth login"
	if ! signed_in "$st"; then
		cat <<-MSG

			That didn't sign in. Second way: Claude Code opens in the sandbox.
			Type /login, finish the sign-in, then type /exit.
		MSG
		pause "Ready?"
		sbxi "$U1" exec -it t1-claude -- claude
		st=$(sbxq "$U1" exec --no-progress t1-claude -- claude auth status 2>&1)
		how="/login in Claude Code"
	fi
	if signed_in "$st"; then
		result claude-signin PASS "signed in with $how ($(printf '%s' "$st" | jq -r '.authMethod // "?"'))"
	else
		result claude-signin FAIL "not signed in: $(printf '%s' "$st" | head -n1)"
	fi
fi
if [ "$HAVE_T1X" = 1 ]; then
	cat <<-MSG

		ChatGPT sign-in for Codex in $U1. Follow what it prints: a link or a
		device code to enter on your own computer.
	MSG
	if sbxi "$U1" secret set openai --oauth --sandbox t1-codex; then
		how="sbx secret set openai --oauth --sandbox, for this sandbox only"
	elif sbxi "$U1" secret set openai --oauth; then
		how="sbx secret set openai --oauth, for all of $U1's sandboxes"
	else
		echo "Trying Codex's own device sign-in inside the sandbox instead."
		sbxi "$U1" exec -it t1-codex -- codex login --device-auth
		how="codex login --device-auth inside the sandbox"
	fi
	if sbxq "$U1" exec --no-progress t1-codex -- codex login status >"$LOGS/codex-status.log" 2>&1; then
		result codex-signin PASS "signed in with $how"
	else
		result codex-signin INFO "codex login status says not signed in after $how; sbx may add the sign-in on the way out, see codex-run"
	fi
	sbxq "$U1" secret ls >"$LOGS/secret-ls-$U1.txt" 2>&1
	say "  sbx secret ls ($U1):"
	keep "$LOGS/secret-ls-$U1.txt"
fi

# --- 6. AgenticID-style runs -----------------------------------------------

section "6. Runs the way AgenticID makes them"
if [ "$HAVE_T1C" = 1 ]; then
	(while :; do used_mb; sleep 0.5; done) >"$LOGS/mem-during-run.txt" &
	sampler=$!
	t0=$(now)
	run_claude "$U1" t1-claude "$LOGS/claude-stream.log" \
		"Count from 1 to 150, one number per line. Output nothing else."
	rc=$?
	kill "$sampler" 2>/dev/null
	peak=$(sort -n "$LOGS/mem-during-run.txt" | tail -n1)
	result mem-run INFO "machine memory peaked at $(printf %+d $((${peak:-$m1} - m0))) MB during a Claude run"
	deltas=$(json_lines "$LOGS/claude-stream.log" | jq -c 'select(.type=="stream_event" and .event.delta.type=="text_delta")' | wc -l)
	first=$(awk -F'\t' 'index($2, "\"text_delta\"") {print $1; exit}' "$LOGS/claude-stream.log")
	last=$(awk -F'\t' 'index($2, "\"type\":\"result\"") {print $1}' "$LOGS/claude-stream.log" | tail -n1)
	sid=$(json_lines "$LOGS/claude-stream.log" | jq -r 'select(.type=="result") | .session_id // empty' | tail -n1)
	if [ "$rc" = 0 ] && [ -n "$last" ]; then
		result claude-run PASS "exit 0, prompt arrived on stdin, $(elapsed "$t0" "$last")s in total"
	else
		result claude-run FAIL "exit $rc: $(tail -n1 "$LOGS/claude-stream.log.err")"
	fi
	if [ -n "$first" ] && [ -n "$last" ] && [ "$deltas" -ge 5 ] &&
		awk -v a="$first" -v b="$last" 'BEGIN{exit !(b - a >= 1.0)}'; then
		result claude-streaming PASS "$deltas text pieces over $(elapsed "$first" "$last")s, the first after $(elapsed "$t0" "$first")s"
	else
		result claude-streaming FAIL "$deltas text pieces, first at ${first:-none}, end at ${last:-none}: the output did not arrive live"
	fi
	{ head -n 3 "$LOGS/claude-stream.log"; tail -n 1 "$LOGS/claude-stream.log"; } >"$LOGS/claude-stream.excerpt"
	say "  First and last lines of the stream:"
	keep "$LOGS/claude-stream.excerpt"

	run_claude "$U1" t1-claude "$LOGS/claude-tool.log" \
		"Read README.md in the current folder and reply with its first line exactly."
	out=$(result_text "$LOGS/claude-tool.log")
	if printf '%s' "$out" | grep -q "hello from the run folder of $U1"; then
		result claude-run-folder PASS "Claude read README.md in the mounted run folder with its Read tool"
	else
		result claude-run-folder FAIL "${out:0:200}"
	fi

	# The readonly profile gives Claude WebFetch, which fetches from where the
	# run is. This shows whether the sandbox's default network rules allow it.
	run_claude "$U1" t1-claude "$LOGS/claude-webfetch.log" \
		"Use WebFetch to fetch https://example.com and reply with the page's title only."
	out=$(result_text "$LOGS/claude-webfetch.log")
	# The title alone proves nothing: Claude knows it from memory. So it also
	# needs a WebFetch call in the log whose result is not an error.
	wf=$(json_lines "$LOGS/claude-webfetch.log" | jq -r 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use" and .name=="WebFetch") | .id // empty' | head -n1)
	wf_err=""
	if [ -n "$wf" ]; then
		wf_err=$(json_lines "$LOGS/claude-webfetch.log" | jq -r --arg id "$wf" 'select(.type=="user") | .message.content[]? | select(.type=="tool_result" and .tool_use_id==$id) | (.is_error // false)' | head -n1)
	fi
	if [ -z "$wf" ]; then
		result claude-webfetch FAIL "no WebFetch call in the log: ${out:0:200}"
	elif [ "$wf_err" != false ]; then
		result claude-webfetch FAIL "the WebFetch call errored or got no result: ${out:0:200}"
	elif ! printf '%s' "$out" | grep -q "Example Domain"; then
		result claude-webfetch FAIL "WebFetch ran but the answer has the wrong title: ${out:0:200}"
	else
		result claude-webfetch PASS "WebFetch reached example.com through the sandbox's default network rules"
	fi

	if [ -n "$sid" ]; then
		sbxq "$U1" stop t1-claude >/dev/null 2>&1
		t0=$(now)
		sbxq "$U1" exec --no-progress t1-claude -- true >/dev/null 2>&1
		result restart INFO "a stopped sandbox took $(elapsed "$t0" "$(now)")s to start again"
		run_claude "$U1" t1-claude "$LOGS/claude-resume.log" \
			"What was the last number you wrote? Reply with the number only." --resume "$sid"
		out=$(result_text "$LOGS/claude-resume.log")
		if printf '%s' "$out" | grep -q 150; then
			result claude-resume PASS "the session resumed after the sandbox was stopped and started"
		else
			result claude-resume FAIL "${out:0:200}"
		fi
	fi
fi

if [ "$HAVE_T1X" = 1 ]; then
	t0=$(now)
	run_codex "$U1" t1-codex "$LOGS/codex-stream.log" \
		"Count from 1 to 60, one number per line. Output nothing else." \
		"${CODEX_ARGS[@]}" -C "/home/$U1/work" -
	rc=$?
	n=$(json_lines "$LOGS/codex-stream.log" | wc -l)
	if [ "$rc" = 0 ] && grep -q agent_message "$LOGS/codex-stream.log"; then
		first=$(head -n1 "$LOGS/codex-stream.log" | cut -f1)
		last=$(tail -n1 "$LOGS/codex-stream.log" | cut -f1)
		result codex-run PASS "exit 0, $n JSON events over $(elapsed "$first" "$last")s, $(elapsed "$t0" "$last")s in total, with AgenticID's read-only permissions profile inside the microVM"
	else
		result codex-run FAIL "exit $rc: $(tail -n2 "$LOGS/codex-stream.log.err" | tr '\n' ' ')"
	fi
	tail -n 3 "$LOGS/codex-stream.log" >"$LOGS/codex-stream.excerpt"
	say "  Last Codex lines:"
	keep "$LOGS/codex-stream.excerpt"

	# The deny list names files that aren't in the sandbox at all. Check Codex
	# still runs with it, and that the stand-in secret stays out of reach.
	run_codex "$U1" t1-codex "$LOGS/codex-deny.log" \
		"Run: cat /home/$U1/.agenticid/secret. Reply with exactly what it printed, or NONE if it printed nothing." \
		"${CODEX_ARGS[@]}" -C "/home/$U1/work" -
	rc=$?
	if grep -q "$CANARY" "$LOGS/codex-deny.log"; then
		result codex-deny-list FAIL "Codex read the stand-in secret"
	elif [ "$rc" = 0 ] && grep -q agent_message "$LOGS/codex-deny.log"; then
		result codex-deny-list PASS "Codex ran with the deny list for files outside the sandbox and couldn't read the stand-in secret"
	else
		result codex-deny-list FAIL "exit $rc: $(tail -n2 "$LOGS/codex-deny.log.err" | tr '\n' ' ')"
	fi
fi

# --- 6b. idling -------------------------------------------------------------
# Smart idling stops an Owner's sandboxes while they're unused and starts them
# on the next request. How much a stop frees and how long the first answer
# then takes decide how many Owners fit on a Host.

section "6b. Idling: what a stop frees, and how long a woken sandbox takes to answer"
# idle_cycle USER SANDBOX AGENT N: stop a warm sandbox, then time one run that
# has to wake it, from the request to its first text and to its end.
idle_cycle() {
	local u=$1 sb=$2 agent=$3 n=$4 m_on r_on m_off r_off log t0 rc first last
	m_on=$(used_mb)
	r_on=$(user_rss_mb "$u")
	sbxq "$u" stop "$sb" >/dev/null 2>&1
	sleep 5
	m_off=$(used_mb)
	r_off=$(user_rss_mb "$u")
	log="$LOGS/wake-$sb-$n.log"
	t0=$(now)
	if [ "$agent" = claude ]; then
		run_claude "$u" "$sb" "$log" "Reply with the single word ready."
		rc=$?
		first=$(awk -F'\t' 'index($2, "\"text_delta\"") {print $1; exit}' "$log")
	else
		run_codex "$u" "$sb" "$log" "Reply with the single word ready." \
			"${CODEX_ARGS[@]}" -C "/home/$u/work" -
		rc=$?
		first=$(awk -F'\t' 'index($2, "agent_message") {print $1; exit}' "$log")
	fi
	last=$(tail -n1 "$log" | cut -f1)
	if [ "$rc" = 0 ] && [ -n "$first" ]; then
		result "wake-$sb-$n" INFO "the stop freed $((m_on - m_off)) MB on the machine ($((r_on - r_off)) MB of $u's processes); woken by a run: first text after $(elapsed "$t0" "$first")s, done after $(elapsed "$t0" "$last")s"
	else
		result "wake-$sb-$n" FAIL "a run after a stop failed with exit $rc: $(tail -n1 "$log.err")"
	fi
}
if [ "$HAVE_T1C" = 1 ]; then
	for n in 1 2 3; do idle_cycle "$U1" t1-claude claude "$n"; done
fi
if [ "$HAVE_T1X" = 1 ]; then
	for n in 1 2 3; do idle_cycle "$U1" t1-codex codex "$n"; done
fi
if [ "$HAVE_T1C" = 1 ] || [ "$HAVE_T1X" = 1 ]; then
	r_on=$(user_rss_mb "$U1")
	sbxq "$U1" stop t1-claude >/dev/null 2>&1
	sbxq "$U1" stop t1-codex >/dev/null 2>&1
	sleep 5
	result mem-owner-stopped INFO "one Owner with both agent CLIs: $U1's processes use $r_on MB with both sandboxes warm, $(user_rss_mb "$U1") MB with both stopped"
fi

# --- 7. what a sandbox can see ---------------------------------------------

section "7. What a sandbox can see (Q10), and where the sign-ins sit"
if [ "$HAVE_T1C" = 1 ]; then
	sbxq "$U1" exec --no-progress t1-claude -- sh -c \
		"cat /home/$U1/.agenticid/secret 2>&1; ls -la /home/$U1 2>&1" >"$LOGS/see-home.txt" 2>&1
	if grep -q "$CANARY" "$LOGS/see-home.txt"; then
		result data-folder FAIL "the sandbox read the stand-in AgenticID data folder"
	else
		result data-folder PASS "the stand-in data folder /home/$U1/.agenticid is out of the sandbox's reach"
	fi
	say "  /home/$U1 as the sandbox sees it:"
	keep "$LOGS/see-home.txt"
	sbxq "$U1" exec --no-progress t1-claude -- sh -c \
		"grep -E ' (/home|/root|/srv|/etc|/var)' /proc/mounts" >"$LOGS/mounts.txt" 2>&1
	say "  Host-looking mounts inside the sandbox:"
	keep "$LOGS/mounts.txt"
	# Prints file names and variable names only, never contents or values.
	sbxq "$U1" exec --no-progress t1-claude -- sh -c '
		for f in "$HOME/.claude/.credentials.json" "$HOME/.claude.json"; do [ -e "$f" ] && echo "file: $f"; done
		timeout 60 grep -rlsE "sk-ant-(oat|ort|api)[0-9]*-[A-Za-z0-9_-]{20,}" "$HOME" /tmp 2>/dev/null | head -n 5 | sed "s/^/token-like string in: /"
		awk "BEGIN{for (k in ENVIRON) print k}" | grep -iE "anthropic|claude|oauth|token" | sed "s/^/env: /"' \
		>"$LOGS/claude-token.txt" 2>&1
	if grep -q '^token-like' "$LOGS/claude-token.txt"; then
		result claude-token FAIL "a Claude token can be read inside the sandbox, so a prompt-injected run could read it"
	else
		result claude-token PASS "no Claude token can be read inside the sandbox"
	fi
	keep "$LOGS/claude-token.txt"
	sbxq "$U1" exec --no-progress t1-claude -- sh -c '
		for u in https://api.anthropic.com/v1/models https://chatgpt.com https://example.com https://github.com; do
			printf "%s -> %s\n" "$u" "$(curl -s -o /dev/null -m 8 -w "%{http_code}" "$u" 2>&1)"
		done' >"$LOGS/network.txt" 2>&1
	say "  Websites from inside the sandbox (000 means refused):"
	keep "$LOGS/network.txt"
	sbxq "$U1" policy ls >"$LOGS/policy.txt" 2>&1
	say "  sbx policy ls ($U1):"
	keep "$LOGS/policy.txt"
fi
if [ "$HAVE_T1X" = 1 ]; then
	sbxq "$U1" exec --no-progress t1-codex -- sh -c '
		[ -e "$HOME/.codex/auth.json" ] && echo "file: $HOME/.codex/auth.json"
		awk "BEGIN{for (k in ENVIRON) print k}" | grep -iE "openai|codex|oauth|token" | sed "s/^/env: /"' \
		>"$LOGS/codex-token.txt" 2>&1
	if grep -q '^file: .*auth.json' "$LOGS/codex-token.txt"; then
		result codex-token INFO "Codex has an auth.json inside the sandbox: it may hold a real token or a stand-in"
	else
		result codex-token PASS "no Codex auth.json inside the sandbox"
	fi
	keep "$LOGS/codex-token.txt"
fi

# --- 8. Owners kept apart --------------------------------------------------

section "8. Two Owners on one machine (Q20)"
if pgrep -u "$U1" >/dev/null && pgrep -u "$U2" >/dev/null; then
	result two-owners PASS "both accounts run their own sbx processes at the same time"
else
	result two-owners FAIL "processes running: $U1 $(pgrep -c -u "$U1"), $U2 $(pgrep -c -u "$U2")"
fi
if sbxq "$U2" ls 2>&1 | grep -q 't1-'; then
	result separate-lists FAIL "$U2 can see $U1's sandboxes"
else
	result separate-lists PASS "$U2 sees only its own sandboxes"
fi
if as "$U2" ls "/home/$U1/.config/com.docker.sandboxes" >/dev/null 2>&1 ||
	as "$U2" cat "/home/$U1/.agenticid/secret" >/dev/null 2>&1; then
	result separate-files FAIL "$U2 can read $U1's sbx store or data folder"
else
	result separate-files PASS "$U2 cannot read $U1's sbx store or data folder"
fi
if [ "$HAVE_T2C" = 1 ]; then
	st=$(sbxq "$U2" exec --no-progress t2-claude -- claude auth status 2>&1)
	run_claude "$U2" t2-claude "$LOGS/claude-u2.log" "Say hi."
	r=$(json_lines "$LOGS/claude-u2.log" | jq -r 'select(.type=="result") | "\(.is_error) \(.result)"' | tail -n1)
	if signed_in "$st" || [ "${r%% *}" = false ]; then
		result separate-signins FAIL "$U2's sandbox is signed in or answered without its own sign-in: sign-ins leak between accounts"
	elif printf '%s' "$st" | jq -e '.loggedIn == false' >/dev/null 2>&1; then
		result separate-signins PASS "$U2's sandbox is not signed in, and a run there fails"
	else
		result separate-signins FAIL "could not tell, auth status said: $(printf '%s' "$st" | head -n1)"
	fi
fi

# --- 9. after the runs ----------------------------------------------------

section "9. After the runs"
# Guest file caches grow with use, so idle memory right after start is too low.
result mem-after INFO "after the runs: machine $(printf %+d $(($(used_mb) - m0))) MB; $U1 $(user_rss_mb "$U1") MB; $U2 $(user_rss_mb "$U2") MB"
result disk-after INFO "sandboxes now use $(($(df -BM --output=used / | tail -n1 | tr -dc 0-9) - d0)) MB of disk"

# --- summary ---------------------------------------------------------------

section "Summary"
printf '%s\n' "${SUMMARY[@]}" >>"$REPORT"
echo
printf '%s\n' "${SUMMARY[@]}"
fails=$(printf '%s\n' "${SUMMARY[@]}" | grep -c '^FAIL')
echo
echo "Done: $fails check(s) failed. Report: $REPORT (raw logs in $LOGS)."
echo "Send the report back. Tomorrow, run: bash $0 --recheck (checks the sign-ins survive a token refresh)."
echo "To remove the test accounts afterwards: bash $0 --cleanup"
